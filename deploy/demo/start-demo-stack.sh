#!/usr/bin/env bash
set -euo pipefail

# NU-54V-DK Live Demo Orchestrator (Zero-Cold-Start Mac Loopback + Optional Gateway/Cloudflared)
# Launches:
#   1. p01-device-simulator (:8092) [unless --no-sim]
#   2. opsd --dev           (:8090)
#   3. recordsd --dev       (:8091) [with optional OPENAI_API_KEY / OPENAI_MODEL]
#   4. placesd --dev        (:8098) [external tile proxy/cache + dev catalog, unless --no-places]
#   5. p07-indexer charge-exchange (:8081) -> Supabase PG + StableNet 8283 / Sepolia 11155111
#   6. demo-gateway.mjs     (:8080) [when --with-gateway or --quick-tunnel]

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

ENV_FILE="${SCRIPT_DIR}/demo.env"
START_SIM=1
START_PLACES=1
START_GATEWAY=0
PREWARM_MAPS=0
START_CLOUDFLARED=0
QUICK_TUNNEL=0
BUILD_GO=1
LOG_DIR="${REPO_ROOT}/.tmp-demo-logs"
BIN_DIR="${REPO_ROOT}/.tmp-demo-bin"

PIDS=()
PID_NAMES=()

usage() {
  cat <<EOF
Usage: $(basename "$0") [options]

Options:
  --env-file <path>   Path to demo env file (default: deploy/demo/demo.env)
  --no-sim            Skip p01-device-simulator (:8092) (use after physical board swap-in)
  --no-places         Skip placesd --dev (:8098)
  --no-build          Reuse already built binaries in .tmp-demo-bin/
  --with-gateway      Start unified single-origin demo-gateway.mjs (:8080)
  --prewarm-maps      Pre-warm Seoul/Busan/Jeju/Gyeongju PNG map tiles via placesd
  --cloudflared       Start named cloudflared tunnel using CLOUDFLARED_CONFIG
  --quick-tunnel      Start demo-gateway (:8080) + quick trycloudflare.com tunnel
  -h, --help          Show this help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --env-file)
      shift
      ENV_FILE="${1:-}"
      ;;
    --no-sim)
      START_SIM=0
      ;;
    --no-places)
      START_PLACES=0
      ;;
    --no-build)
      BUILD_GO=0
      ;;
    --with-gateway)
      START_GATEWAY=1
      ;;
    --prewarm-maps)
      PREWARM_MAPS=1
      ;;
    --cloudflared)
      START_CLOUDFLARED=1
      ;;
    --quick-tunnel)
      START_GATEWAY=1
      START_CLOUDFLARED=1
      QUICK_TUNNEL=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "ERROR: unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
  shift
done

cleanup() {
  local exit_code=$?
  trap - EXIT INT TERM
  if [[ ${#PIDS[@]} -gt 0 ]]; then
    echo ""
    echo "==> Shutting down demo stack (${#PIDS[@]} processes)..."
    for ((i=${#PIDS[@]}-1; i>=0; i--)); do
      local pid="${PIDS[$i]}"
      local name="${PID_NAMES[$i]}"
      if kill -0 "$pid" 2>/dev/null; then
        echo "  -> stopping ${name} (pid=${pid})"
        kill "$pid" 2>/dev/null || true
      fi
    done
    sleep 1
    for ((i=${#PIDS[@]}-1; i>=0; i--)); do
      local pid="${PIDS[$i]}"
      if kill -0 "$pid" 2>/dev/null; then
        kill -9 "$pid" 2>/dev/null || true
      fi
      wait "$pid" 2>/dev/null || true
    done
  fi
  exit "$exit_code"
}
trap cleanup EXIT INT TERM

for cmd in go curl; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "ERROR: required command not found: $cmd" >&2
    exit 1
  fi
done

if [[ "$START_SIM" -eq 1 || "$START_GATEWAY" -eq 1 || "$PREWARM_MAPS" -eq 1 ]]; then
  if ! command -v node >/dev/null 2>&1; then
    echo "ERROR: required command not found: node" >&2
    exit 1
  fi
fi

# Preserve shell-exported OpenAI runtime settings so empty placeholders in demo.env never clobber them.
SHELL_OPENAI_API_KEY="${OPENAI_API_KEY:-}"
SHELL_OPENAI_MODEL="${OPENAI_MODEL:-}"
SHELL_OPENAI_BASE_URL="${OPENAI_BASE_URL:-}"
SHELL_OPENAI_TIMEOUT_MS="${OPENAI_TIMEOUT_MS:-}"

if [[ -f "$ENV_FILE" ]]; then
  echo "==> Loading env from ${ENV_FILE}"
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
else
  echo "WARN: ${ENV_FILE} not found; using defaults from demo.env.example values where applicable."
fi

if [[ -n "$SHELL_OPENAI_API_KEY" ]]; then
  export OPENAI_API_KEY="$SHELL_OPENAI_API_KEY"
fi
if [[ -n "$SHELL_OPENAI_MODEL" ]]; then
  export OPENAI_MODEL="$SHELL_OPENAI_MODEL"
fi
if [[ -n "$SHELL_OPENAI_BASE_URL" ]]; then
  export OPENAI_BASE_URL="$SHELL_OPENAI_BASE_URL"
fi
if [[ -n "$SHELL_OPENAI_TIMEOUT_MS" ]]; then
  export OPENAI_TIMEOUT_MS="$SHELL_OPENAI_TIMEOUT_MS"
fi
unset SHELL_OPENAI_API_KEY SHELL_OPENAI_MODEL SHELL_OPENAI_BASE_URL SHELL_OPENAI_TIMEOUT_MS

export PGSERVICEFILE="${PGSERVICEFILE:-$HOME/.pg_service.conf}"
export PGPASSFILE="${PGPASSFILE:-$HOME/.pgpass}"

P05_HTTP_ADDR="${P05_HTTP_ADDR:-127.0.0.1:8090}"
P09_LISTEN_ADDR="${P09_LISTEN_ADDR:-127.0.0.1:8091}"
P09_PLACES_ADDR="${P09_PLACES_ADDR:-127.0.0.1:8098}"
P07_PUBLIC_HTTP_ADDR="${P07_PUBLIC_HTTP_ADDR:-127.0.0.1:8081}"
P01_SIM_PORT="${P01_SIM_PORT:-8092}"
DEMO_GATEWAY_HOST="${DEMO_GATEWAY_HOST:-127.0.0.1}"
DEMO_GATEWAY_PORT="${DEMO_GATEWAY_PORT:-8080}"

P09_MAP_CACHE_DIR="${P09_MAP_CACHE_DIR:-${REPO_ROOT}/.tmp-demo-map-cache}"
if [[ -z "${P09_MAP_PROXY_UPSTREAM:-}" ]]; then
  P09_MAP_PROXY_UPSTREAM='https://tile.openstreetmap.org/{z}/{x}/{y}.png'
fi
if [[ -z "${P09_MAP_FALLBACK_UPSTREAM:-}" ]]; then
  P09_MAP_FALLBACK_UPSTREAM='https://tile.openstreetmap.fr/hot/{z}/{x}/{y}.png'
fi

OPENAI_MODEL="${OPENAI_MODEL:-gpt-4o-mini}"
OPENAI_BASE_URL="${OPENAI_BASE_URL:-https://api.openai.com/v1}"
OPENAI_TIMEOUT_MS="${OPENAI_TIMEOUT_MS:-10000}"

mkdir -p "$LOG_DIR" "$BIN_DIR" "$P09_MAP_CACHE_DIR"

if [[ "$BUILD_GO" -eq 1 ]]; then
  echo "==> Building Go binaries (opsd, recordsd, placesd, indexer)..."
  (
    cd "$REPO_ROOT"
    go build -o "${BIN_DIR}/opsd" ./products/p05-operations-backoffice/cmd/opsd
    go build -o "${BIN_DIR}/recordsd" ./products/p09-travel-ai/cmd/recordsd
    if [[ "$START_PLACES" -eq 1 ]]; then
      go build -o "${BIN_DIR}/placesd" ./products/p09-travel-ai/cmd/placesd
    fi
    go build -o "${BIN_DIR}/indexer" ./products/p07-indexer/cmd/indexer
  )
fi

wait_http() {
  local name="$1"
  local url="$2"
  local retries="${3:-30}"
  local i=0
  while (( i < retries )); do
    if curl -fsS --max-time 2 "$url" >/dev/null 2>&1; then
      echo "  [OK] ${name} healthy (${url})"
      return 0
    fi
    sleep 0.5
    i=$((i + 1))
  done
  echo "ERROR: ${name} failed healthcheck at ${url}" >&2
  return 1
}

SIM_STARTED=0
PLACES_STARTED=0
INDEXER_STARTED=0

# 1. P01 Device Simulator (:8092)
if [[ "$START_SIM" -eq 1 ]]; then
  SIM_C_DIR="${REPO_ROOT}/products/p01-device-simulator"
  if [[ -f "${SIM_C_DIR}/bridge/server.ts" ]]; then
    if [[ ! -x "${SIM_C_DIR}/build/nu54_fw_sim" ]] && [[ -f "${SIM_C_DIR}/Makefile" ]]; then
      echo "==> Building C-HAL simulator (p01-device-simulator)..."
      make -C "$SIM_C_DIR" build
    fi
    echo "==> Starting p01-device-simulator on 127.0.0.1:${P01_SIM_PORT}..."
    env -u OPENAI_API_KEY \
      node --experimental-strip-types "${SIM_C_DIR}/bridge/server.ts" --port "${P01_SIM_PORT}" \
      >"${LOG_DIR}/sim.log" 2>&1 &
    PIDS+=("$!")
    PID_NAMES+=("p01-device-simulator")
    wait_http "p01-device-simulator" "http://127.0.0.1:${P01_SIM_PORT}/healthz" 30
    SIM_STARTED=1
  elif [[ -f "${REPO_ROOT}/packages/device-sim/scripts/serve-v2.ts" ]]; then
    echo "WARN: products/p01-device-simulator not found; falling back to packages/device-sim/scripts/serve-v2.ts"
    env -u OPENAI_API_KEY \
      node --experimental-strip-types "${REPO_ROOT}/packages/device-sim/scripts/serve-v2.ts" --port "${P01_SIM_PORT}" \
      >"${LOG_DIR}/sim.log" 2>&1 &
    PIDS+=("$!")
    PID_NAMES+=("device-sim-v2")
    wait_http "device-sim-v2" "http://127.0.0.1:${P01_SIM_PORT}/healthz" 30
    SIM_STARTED=1
  else
    echo "WARN: no device simulator entrypoint found; continuing without simulator."
  fi
fi

gen_random_hex_32() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 32
  elif command -v node >/dev/null 2>&1; then
    node -e "process.stdout.write(require('node:crypto').randomBytes(32).toString('hex'))"
  else
    head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'
  fi
}

# 2. P05 opsd --dev (:8090) — strip DB & OpenAI env vars so fail-closed guard never trips
# Ensure opsd --dev and recordsd --dev share the exact same ephemeral CSPRNG HMAC secret for P09<->P05 escalation/reply sync.
SUPPORT_HMAC_KEY="${DEMO_SUPPORT_HMAC_KEY:-${P05_SUPPORT_HMAC_SECRET:-${P05_SUPPORT_ESCALATION_HMAC_KEY:-}}}"
if [[ -z "${SUPPORT_HMAC_KEY}" ]]; then
  SUPPORT_HMAC_KEY="$(gen_random_hex_32)"
fi
echo "==> Starting opsd --dev on ${P05_HTTP_ADDR}..."
env \
  -u P05_COMMERCE_DATABASE_URL \
  -u P05_EXCHANGE_DATABASE_URL \
  -u P05_SUPPORT_DATABASE_URL \
  -u P05_RENTAL_REDEEM_DATABASE_URL \
  -u DATABASE_URL \
  -u P05_DATABASE_URL \
  -u PGHOST \
  -u PGDSN \
  -u OPENAI_API_KEY \
  P05_DEV_MODE=1 \
  P05_HTTP_ADDR="${P05_HTTP_ADDR}" \
  P05_OPERATOR_ORIGIN="${P05_OPERATOR_ORIGIN:-}" \
  P05_SUPPORT_HMAC_SECRET="${SUPPORT_HMAC_KEY}" \
  P05_SUPPORT_ESCALATION_HMAC_KEY="${SUPPORT_HMAC_KEY}" \
  "${BIN_DIR}/opsd" --dev >"${LOG_DIR}/opsd.log" 2>&1 &
PIDS+=("$!")
PID_NAMES+=("opsd")
wait_http "opsd" "http://${P05_HTTP_ADDR}/healthz" 30

# 3. P09 recordsd --dev (:8091) — strip DB env vars; inject OpenAI runtime vars exclusively here
echo "==> Starting recordsd --dev on ${P09_LISTEN_ADDR}..."
if [[ -n "${OPENAI_API_KEY:-}" ]]; then
  echo "  [AI] OpenAI GPT enabled for recordsd (model=${OPENAI_MODEL}, timeout=${OPENAI_TIMEOUT_MS}ms)"
else
  echo "  [AI] OPENAI_API_KEY unset; recordsd using deterministic/local fallback"
fi
env \
  -u P09_DATABASE_URL \
  -u P09_PRIVATE_DATABASE_URL \
  -u P09_APPROVED_CATALOG_DATABASE_URL \
  -u P09_PUBLIC_REVIEW_DATABASE_URL \
  -u DATABASE_URL \
  -u P09_VISIT_DATABASE_URL \
  -u P09_BENEFIT_DATABASE_URL \
  -u P09_RESTORE_DATABASE_URL \
  -u P09_RECOVERY_DATABASE_URL \
  -u P09_LIVE_ERASURE_GUARD_DATABASE_URL \
  -u PGHOST \
  -u PGDSN \
  P09_DEV_MODE=1 \
  OPENAI_API_KEY="${OPENAI_API_KEY:-}" \
  OPENAI_MODEL="${OPENAI_MODEL}" \
  OPENAI_BASE_URL="${OPENAI_BASE_URL}" \
  OPENAI_TIMEOUT_MS="${OPENAI_TIMEOUT_MS}" \
  "${BIN_DIR}/recordsd" --dev --listen "${P09_LISTEN_ADDR}" --p05-url "http://${P05_HTTP_ADDR}" --hmac-key "${SUPPORT_HMAC_KEY}" \
  >"${LOG_DIR}/recordsd.log" 2>&1 &
PIDS+=("$!")
PID_NAMES+=("recordsd")
wait_http "recordsd" "http://${P09_LISTEN_ADDR}/healthz" 30

# 4. P09 placesd --dev (:8098) — strip DB & OpenAI env vars; enable external tile proxy + disk cache
if [[ "$START_PLACES" -eq 1 ]]; then
  echo "==> Starting placesd --dev on ${P09_PLACES_ADDR} (cache=${P09_MAP_CACHE_DIR})..."
  PLACESD_ARGS=(
    --dev
    --listen "${P09_PLACES_ADDR}"
    --map-cache-dir "${P09_MAP_CACHE_DIR}"
    --map-upstream "${P09_MAP_PROXY_UPSTREAM}"
  )
  if [[ -n "${P09_MAP_FALLBACK_UPSTREAM:-}" ]]; then
    PLACESD_ARGS+=(--map-fallback-upstream "${P09_MAP_FALLBACK_UPSTREAM}")
  fi
  env \
    -u P09_DATABASE_URL \
    -u P09_PRIVATE_DATABASE_URL \
    -u P09_APPROVED_CATALOG_DATABASE_URL \
    -u P09_PUBLIC_REVIEW_DATABASE_URL \
    -u DATABASE_URL \
    -u P09_RECOVERY_DATABASE_URL \
    -u P09_LIVE_ERASURE_GUARD_DATABASE_URL \
    -u PGHOST \
    -u PGDSN \
    -u OPENAI_API_KEY \
    P09_DEV_MODE=1 \
    "${BIN_DIR}/placesd" "${PLACESD_ARGS[@]}" >"${LOG_DIR}/placesd.log" 2>&1 &
  PIDS+=("$!")
  PID_NAMES+=("placesd")
  wait_http "placesd" "http://${P09_PLACES_ADDR}/healthz" 30
  PLACES_STARTED=1

  if [[ "$PREWARM_MAPS" -eq 1 ]]; then
    echo "==> Pre-warming Korea map tiles via placesd..."
    env -u OPENAI_API_KEY \
      node "${SCRIPT_DIR}/prewarm-map-tiles.mjs" --places "http://${P09_PLACES_ADDR}" \
      || echo "WARN: map tile prewarm encountered partial errors; offline fallback remains active."
  fi
fi

# 5. P07 indexer charge-exchange (:8081) -> Supabase PG + StableNet 8283 / Sepolia 11155111
if [[ -n "${P07_CHAINVIEW_DATABASE_URL:-}" ]]; then
  echo "==> Starting p07-indexer charge-exchange on ${P07_PUBLIC_HTTP_ADDR}..."
  env -u OPENAI_API_KEY \
    "${BIN_DIR}/indexer" charge-exchange >"${LOG_DIR}/indexer.log" 2>&1 &
  PIDS+=("$!")
  PID_NAMES+=("p07-indexer")
  wait_http "p07-indexer" "http://${P07_PUBLIC_HTTP_ADDR}/v2/explorer/exchange" 40
  INDEXER_STARTED=1
else
  echo "WARN: P07_CHAINVIEW_DATABASE_URL is not set; skipping p07-indexer charge-exchange."
  echo "      Copy deploy/demo/demo.env.example -> deploy/demo/demo.env to enable live Supabase + RPC indexing."
fi

# 6. Unified Single-Origin Demo Gateway (:8080)
if [[ "$START_GATEWAY" -eq 1 ]]; then
  REQUIRED_SERVICES=("opsd" "recordsd")
  if [[ "$SIM_STARTED" -eq 1 ]]; then
    REQUIRED_SERVICES+=("p01-sim")
  fi
  if [[ "$PLACES_STARTED" -eq 1 ]]; then
    REQUIRED_SERVICES+=("placesd")
  fi
  if [[ "$INDEXER_STARTED" -eq 1 ]]; then
    REQUIRED_SERVICES+=("indexer")
  fi
  COMPUTED_REQUIRED_SERVICES="$(IFS=,; echo "${REQUIRED_SERVICES[*]}")"
  GATEWAY_REQUIRED_SERVICES="${DEMO_REQUIRED_SERVICES:-$COMPUTED_REQUIRED_SERVICES}"

  if [[ "$INDEXER_STARTED" -eq 1 ]]; then
    GATEWAY_EXPLORER_URL="http://${P07_PUBLIC_HTTP_ADDR}"
  else
    GATEWAY_EXPLORER_URL="${DEMO_EXPLORER_URL:-}"
  fi

  if [[ "$PLACES_STARTED" -eq 1 ]]; then
    GATEWAY_PLACES_URL="http://${P09_PLACES_ADDR}"
  else
    GATEWAY_PLACES_URL="${PLACESD_URL:-${DEMO_PLACES_URL:-}}"
  fi

  if [[ "$SIM_STARTED" -eq 1 ]]; then
    GATEWAY_SIM_URL="http://127.0.0.1:${P01_SIM_PORT}"
  else
    GATEWAY_SIM_URL="${DEMO_SIM_URL:-}"
  fi

  GATEWAY_PROBE_HOST="127.0.0.1"
  if [[ "${DEMO_GATEWAY_HOST}" != "0.0.0.0" && "${DEMO_GATEWAY_HOST}" != "::" && "${DEMO_GATEWAY_HOST}" != "127.0.0.1" ]]; then
    GATEWAY_PROBE_HOST="${DEMO_GATEWAY_HOST}"
  fi

  GATEWAY_PUBLIC_INGRESS="${DEMO_GATEWAY_PUBLIC_INGRESS:-0}"
  if [[ "$START_CLOUDFLARED" -eq 1 || "${DEMO_GATEWAY_ALLOW_NON_LOOPBACK:-0}" == "1" || ( "${DEMO_GATEWAY_HOST}" != "127.0.0.1" && "${DEMO_GATEWAY_HOST}" != "::1" && "${DEMO_GATEWAY_HOST}" != "localhost" ) ]]; then
    GATEWAY_PUBLIC_INGRESS=1
  fi

  GATEWAY_AUTH_TOKEN="${DEMO_GATEWAY_AUTH_TOKEN:-}"
  if [[ "$GATEWAY_PUBLIC_INGRESS" -eq 1 || "$QUICK_TUNNEL" -eq 1 ]]; then
    if [[ -n "$GATEWAY_AUTH_TOKEN" ]]; then
      if [[ "${#GATEWAY_AUTH_TOKEN}" -lt 24 ]]; then
        echo "ERROR: DEMO_GATEWAY_AUTH_TOKEN must be at least 24 characters when public ingress or --quick-tunnel is enabled." >&2
        exit 1
      fi
    else
      GATEWAY_AUTH_TOKEN="$(gen_random_hex_32)"
      GATEWAY_TOKEN_FILE="${LOG_DIR}/demo-gateway.token"
      (umask 077 && printf '%s\n' "${GATEWAY_AUTH_TOKEN}" >"${GATEWAY_TOKEN_FILE}")
      chmod 600 "${GATEWAY_TOKEN_FILE}"
      echo "  [AUTH] Generated ephemeral gateway bearer token (${GATEWAY_AUTH_TOKEN:0:4}...${GATEWAY_AUTH_TOKEN: -4})"
      echo "         Stored (0600) at ${GATEWAY_TOKEN_FILE}; send header: Authorization: Bearer \$(cat ${GATEWAY_TOKEN_FILE})"
    fi
  fi

  echo "==> Starting demo-gateway.mjs on ${DEMO_GATEWAY_HOST}:${DEMO_GATEWAY_PORT} (required: ${GATEWAY_REQUIRED_SERVICES}, publicIngress=${GATEWAY_PUBLIC_INGRESS})..."
  env -u OPENAI_API_KEY \
    DEMO_GATEWAY_HOST="${DEMO_GATEWAY_HOST}" \
    DEMO_GATEWAY_PORT="${DEMO_GATEWAY_PORT}" \
    DEMO_GATEWAY_ALLOW_NON_LOOPBACK="${DEMO_GATEWAY_ALLOW_NON_LOOPBACK:-0}" \
    DEMO_GATEWAY_PUBLIC_INGRESS="${GATEWAY_PUBLIC_INGRESS}" \
    DEMO_GATEWAY_AUTH_TOKEN="${GATEWAY_AUTH_TOKEN}" \
    DEMO_PUBLIC_ADMIN_ROUTES="${DEMO_PUBLIC_ADMIN_ROUTES:-0}" \
    DEMO_GATEWAY_CORS_ORIGINS="${DEMO_GATEWAY_CORS_ORIGINS:-}" \
    DEMO_OPS_URL="http://${P05_HTTP_ADDR}" \
    DEMO_TRAVEL_URL="http://${P09_LISTEN_ADDR}" \
    PLACESD_URL="${GATEWAY_PLACES_URL}" \
    DEMO_EXPLORER_URL="${GATEWAY_EXPLORER_URL}" \
    DEMO_SIM_URL="${GATEWAY_SIM_URL}" \
    DEMO_REQUIRED_SERVICES="${GATEWAY_REQUIRED_SERVICES}" \
    node "${SCRIPT_DIR}/demo-gateway.mjs" >"${LOG_DIR}/gateway.log" 2>&1 &
  PIDS+=("$!")
  PID_NAMES+=("demo-gateway")
  wait_http "demo-gateway" "http://${GATEWAY_PROBE_HOST}:${DEMO_GATEWAY_PORT}/demo/healthz" 30
fi

# 7. Optional Cloudflare Tunnel
if [[ "$START_CLOUDFLARED" -eq 1 ]]; then
  if ! command -v cloudflared >/dev/null 2>&1; then
    echo "ERROR: cloudflared not found in PATH" >&2
    exit 1
  fi
  if [[ "$QUICK_TUNNEL" -eq 1 ]]; then
    TUNNEL_TARGET="http://${DEMO_GATEWAY_HOST}:${DEMO_GATEWAY_PORT}"
    echo "==> Starting cloudflared quick tunnel for ${TUNNEL_TARGET}..."
    env -u OPENAI_API_KEY \
      cloudflared tunnel --url "${TUNNEL_TARGET}" >"${LOG_DIR}/cloudflared.log" 2>&1 &
    PIDS+=("$!")
    PID_NAMES+=("cloudflared-quick")
    sleep 3
    grep -oE 'https://[a-z0-9-]+\.trycloudflare\.com' "${LOG_DIR}/cloudflared.log" | head -n 1 || true
  else
    CF_CFG="${CLOUDFLARED_CONFIG:-$HOME/.cloudflared/nu54-demo.yml}"
    CF_NAME="${CLOUDFLARED_TUNNEL_NAME:-nu54-demo}"
    if [[ ! -f "$CF_CFG" ]]; then
      echo "ERROR: CLOUDFLARED_CONFIG not found: $CF_CFG" >&2
      exit 1
    fi
    echo "==> Starting named cloudflared tunnel (${CF_NAME}) with ${CF_CFG}..."
    env -u OPENAI_API_KEY \
      cloudflared tunnel --config "$CF_CFG" run "$CF_NAME" >"${LOG_DIR}/cloudflared.log" 2>&1 &
    PIDS+=("$!")
    PID_NAMES+=("cloudflared")
  fi
fi

echo ""
echo "================================================================="
echo " NU-54V-DK Demo Stack Running (Ctrl+C to stop cleanly)"
echo "-----------------------------------------------------------------"
if [[ "$START_SIM" -eq 1 ]]; then
  echo " - P01 Simulator UI : http://127.0.0.1:${P01_SIM_PORT}/"
fi
echo " - P05 opsd         : http://${P05_HTTP_ADDR}/healthz"
echo " - P09 recordsd     : http://${P09_LISTEN_ADDR}/healthz"
if [[ "$START_PLACES" -eq 1 ]]; then
  echo " - P09 placesd      : http://${P09_PLACES_ADDR}/healthz"
fi
if [[ "$INDEXER_STARTED" -eq 1 ]]; then
  echo " - P07 explorer     : http://${P07_PUBLIC_HTTP_ADDR}/"
fi
if [[ "$START_GATEWAY" -eq 1 ]]; then
  echo " - Demo Gateway     : http://${DEMO_GATEWAY_HOST}:${DEMO_GATEWAY_PORT}/demo/healthz"
fi
echo " - Logs             : ${LOG_DIR}/"
echo "================================================================="

wait
