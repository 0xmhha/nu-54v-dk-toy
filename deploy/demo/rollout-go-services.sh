#!/usr/bin/env bash
set -euo pipefail

# Roll out locally built Go service binaries to a demo VM over IAP SSH.
# All targets come from flags or environment variables; nothing is hardcoded.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

# Single source of truth: binary|go package|unit=health-url ... (empty url = is-active only).
SERVICE_TABLE='
opsd|./products/p05-operations-backoffice/cmd/opsd|nu54-opsd-dev=http://127.0.0.1:8090/healthz nu54-opsd-commerce=
recordsd|./products/p09-travel-ai/cmd/recordsd|nu54-recordsd-dev=http://127.0.0.1:8091/healthz
placesd|./products/p09-travel-ai/cmd/placesd|nu54-placesd-dev=http://127.0.0.1:8098/v1/regions
'
DEFAULT_SERVICES="opsd,recordsd,placesd"
DEFAULT_REMOTE_BIN_DIR="/opt/nu54/bin"
DEFAULT_WAIT_SECONDS=60
REMOTE_TMP_ROOT="${NU54_ROLLOUT_REMOTE_TMP_ROOT:-/tmp}"
NAME_RE='^[a-z]([a-z0-9-]{0,61}[a-z0-9])?$'
PROJECT_RE='^[a-z][a-z0-9-]{4,28}[a-z0-9]$'

VM="${NU54_ROLLOUT_VM:-}"
ZONE="${NU54_ROLLOUT_ZONE:-}"
PROJECT="${NU54_ROLLOUT_PROJECT:-}"
SERVICES="${DEFAULT_SERVICES}"
REMOTE_BIN_DIR="${DEFAULT_REMOTE_BIN_DIR}"
WAIT_SECONDS="${DEFAULT_WAIT_SECONDS}"
ARCH_OVERRIDE=""
DRY_RUN=0

LOCAL_TMP=""
REMOTE_TMP=""

usage() {
  cat <<USAGE
Usage: $(basename "$0") --vm NAME --zone ZONE --project PROJECT [options]

Builds Go services locally (CGO_ENABLED=0 GOOS=linux, GOARCH from the VM's
uname -m), uploads them over IAP, backs up the installed binary, installs the
new one, restarts only the units that use it, and waits for health. Any
failure after install restores the backup, restarts, and exits non-zero.

Required (or env NU54_ROLLOUT_VM / NU54_ROLLOUT_ZONE / NU54_ROLLOUT_PROJECT):
  --vm NAME           Compute Engine instance name
  --zone ZONE         instance zone
  --project PROJECT   cloud project id

Options:
  --services LIST     comma list from: opsd,recordsd,placesd (default: all)
  --remote-bin-dir D  install dir on the VM (default: ${DEFAULT_REMOTE_BIN_DIR})
  --wait SECONDS      per-unit health timeout (default: ${DEFAULT_WAIT_SECONDS})
  --arch GOARCH       skip remote uname -m detection (amd64|arm64); also used
                      by --dry-run, which defaults to amd64
  --dry-run           print every command; run no gcloud call (local build only)
  -h, --help          show this help

Binary to units:
USAGE
  printf '%s\n' "${SERVICE_TABLE}" | while IFS='|' read -r name _ units; do
    if [[ -n "${name}" ]]; then printf '  %-9s %s\n' "${name}" "${units}"; fi
  done
}

die() { printf 'error: %s\n' "$*" >&2; exit 2; }
log() { printf '%s\n' "$*" >&2; }

# table_field NAME INDEX(2=package,3=units)
table_field() {
  printf '%s\n' "${SERVICE_TABLE}" | awk -F'|' -v n="$1" -v i="$2" '$1 == n { print $i }'
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | awk '{print $1}'
  else shasum -a 256 "$1" | awk '{print $1}'; fi
}

gc() {
  # Every gcloud call goes through here so the IAP flag is never forgotten.
  local sub="$1"; shift
  if [[ "${DRY_RUN}" -eq 1 ]]; then
    printf 'DRY-RUN: gcloud compute %s' "${sub}" >&2
    printf ' %q' "$@" >&2; printf ' --tunnel-through-iap\n' >&2
    return 0
  fi
  gcloud compute "${sub}" "$@" --tunnel-through-iap
}

remote() { gc ssh "${VM}" --zone "${ZONE}" --project "${PROJECT}" --command "$1"; }

remote_capture() {
  # $1 command, $2 dry-run placeholder printed in place of remote output
  remote "$1"
  if [[ "${DRY_RUN}" -eq 1 ]]; then printf '%s\n' "$2"; fi
}

cleanup() {
  local rc=$?
  trap - EXIT
  [[ -n "${LOCAL_TMP}" && -d "${LOCAL_TMP}" ]] && rm -rf "${LOCAL_TMP}"
  if [[ -n "${REMOTE_TMP}" && "${REMOTE_TMP}" == "${REMOTE_TMP_ROOT}"/* && "${DRY_RUN}" -eq 0 ]]; then
    remote "rm -rf -- $(printf '%q' "${REMOTE_TMP}")" >/dev/null 2>&1 || log "warn: remote temp dir cleanup failed"
  fi
  exit "${rc}"
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP

# Runs on the VM as root: bash -c SCRIPT _ MODE BINDIR NAME STAGED TS WAIT SHA UNIT=URL...
read -r -d '' REMOTE_SCRIPT <<'REMOTE' || true
set -u
mode=$1; bindir=$2; name=$3; staged=$4; ts=$5; wait=$6; sha=$7; shift 7
units=("$@")
dst="$bindir/$name"; bak="$dst.bak-$ts"; absent="$bak.absent"
healthy() { # UNIT URL, polls until healthy or timeout
  local deadline=$(( $(date +%s) + wait ))
  while :; do
    if systemctl is-active --quiet "$1" && { [ -z "$2" ] || curl -fsS --max-time 3 -o /dev/null "$2"; }; then
      return 0
    fi
    [ "$(date +%s)" -lt "$deadline" ] || return 1
    sleep 2
  done
}
restore() {
  if [ -e "$bak" ]; then
    own=$(stat -c '%U' "$bak"); grp=$(stat -c '%G' "$bak")
    install -m 0755 -o "$own" -g "$grp" "$bak" "$dst" || return 1
  elif [ -e "$absent" ]; then
    rm -f -- "$dst" "$absent" || return 1
  else
    echo "nothing to restore for $name" >&2
    return 0
  fi
  local bad=0
  for spec in "${units[@]}"; do systemctl restart "${spec%%=*}" || bad=1; done
  for spec in "${units[@]}"; do
    healthy "${spec%%=*}" "${spec#*=}" || { echo "rollback: ${spec%%=*} unhealthy" >&2; bad=1; }
  done
  return $bad
}
if [ "$mode" = rollback ]; then
  restore || { echo "rollback failed" >&2; exit 3; }
  echo "rollback ok"; exit 0
fi
fail() {
  echo "FAIL: $*" >&2
  restore || { echo "rollback failed" >&2; exit 3; }
  echo "rolled back" >&2; exit 1
}
actual=$(sha256sum "$staged" | awk '{print $1}')
[ "$actual" = "$sha" ] || { echo "checksum mismatch for $name" >&2; exit 1; }
owner=root; group=root
if [ -e "$dst" ]; then
  owner=$(stat -c '%U' "$dst"); group=$(stat -c '%G' "$dst")
  cp -p -- "$dst" "$bak" || exit 1
else
  : > "$absent" || exit 1
fi
install -m 0755 -o "$owner" -g "$group" "$staged" "$dst" || fail "install $name"
for spec in "${units[@]}"; do systemctl restart "${spec%%=*}" || fail "restart ${spec%%=*}"; done
for spec in "${units[@]}"; do
  healthy "${spec%%=*}" "${spec#*=}" || fail "${spec%%=*} not healthy within ${wait}s"
  echo "ok: ${spec%%=*}"
done
rm -f -- "$absent"
REMOTE

remote_apply() { # MODE NAME STAGED TS SHA UNITSPEC...
  local mode="$1" name="$2" staged="$3" ts="$4" sha="$5"; shift 5
  local cmd
  cmd="sudo bash -c $(printf '%q' "${REMOTE_SCRIPT}") _ ${mode}"
  cmd+=" $(printf '%q ' "${REMOTE_BIN_DIR}" "${name}" "${staged}" "${ts}" "${WAIT_SECONDS}" "${sha}" "$@")"
  remote "${cmd}"
}

# val FLAG VALUE: reject missing values and anything that looks like a flag.
val() { [[ $# -ge 2 && "$2" != -* ]] || die "$1 needs a value that does not start with '-'"; }

parse_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --vm) val "$@"; VM="$2"; shift 2 ;;
      --zone) val "$@"; ZONE="$2"; shift 2 ;;
      --project) val "$@"; PROJECT="$2"; shift 2 ;;
      --services) val "$@"; SERVICES="$2"; shift 2 ;;
      --remote-bin-dir) val "$@"; REMOTE_BIN_DIR="$2"; shift 2 ;;
      --wait) val "$@"; WAIT_SECONDS="$2"; shift 2 ;;
      --arch) val "$@"; ARCH_OVERRIDE="$2"; shift 2 ;;
      --dry-run) DRY_RUN=1; shift ;;
      -h|--help) usage; exit 0 ;;
      *) die "unknown argument: $1 (see --help)" ;;
    esac
  done
  [[ -n "${VM}" ]] || die "--vm is required"
  [[ -n "${ZONE}" ]] || die "--zone is required"
  [[ -n "${PROJECT}" ]] || die "--project is required"
  [[ "${VM}" =~ ${NAME_RE} ]] || die "--vm is not a valid instance name"
  [[ "${ZONE}" =~ ${NAME_RE} ]] || die "--zone is not a valid zone name"
  [[ "${PROJECT}" =~ ${PROJECT_RE} ]] || die "--project is not a valid project id"
  [[ "${WAIT_SECONDS}" =~ ^[0-9]+$ ]] || die "--wait must be an integer"
  [[ "${REMOTE_BIN_DIR}" == /* ]] || die "--remote-bin-dir must be absolute"
}

main() {
  parse_args "$@"

  local selected=() svc
  IFS=',' read -r -a selected <<<"${SERVICES}"
  [[ ${#selected[@]} -gt 0 ]] || die "--services is empty"
  for svc in "${selected[@]}"; do
    [[ -n "$(table_field "${svc}" 2)" ]] || die "unknown service: ${svc}"
  done

  command -v go >/dev/null 2>&1 || die "go not found on PATH"
  [[ "${DRY_RUN}" -eq 1 ]] || command -v gcloud >/dev/null 2>&1 || die "gcloud not found on PATH"

  local arch
  if [[ -n "${ARCH_OVERRIDE}" ]]; then
    arch="${ARCH_OVERRIDE}"
  elif [[ "${DRY_RUN}" -eq 1 ]]; then
    arch="amd64"
  else
    local machine
    machine="$(remote_capture 'uname -m' x86_64 | tr -d '[:space:]')"
    case "${machine}" in
      x86_64) arch=amd64 ;;
      aarch64|arm64) arch=arm64 ;;
      *) die "unsupported remote architecture: ${machine}" ;;
    esac
  fi
  case "${arch}" in amd64|arm64) ;; *) die "unsupported GOARCH: ${arch}" ;; esac
  log "target GOARCH=${arch}"

  LOCAL_TMP="$(mktemp -d "${TMPDIR:-/tmp}/nu54-rollout.XXXXXX")"
  declare -a names=() shas=()
  for svc in "${selected[@]}"; do
    local pkg; pkg="$(table_field "${svc}" 2)"
    log "build ${svc} (${pkg})"
    (cd "${REPO_ROOT}" && CGO_ENABLED=0 GOOS=linux GOARCH="${arch}" \
      go build -trimpath -o "${LOCAL_TMP}/${svc}" "${pkg}")
    names+=("${svc}"); shas+=("$(sha256_of "${LOCAL_TMP}/${svc}")")
    log "sha256 ${svc} ${shas[${#shas[@]}-1]}"
  done

  REMOTE_TMP="$(remote_capture "mktemp -d $(printf '%q' "${REMOTE_TMP_ROOT}")/nu54-rollout.XXXXXX" "${REMOTE_TMP_ROOT}/nu54-rollout.DRYRUN" | tr -d '[:space:]')"
  [[ "${REMOTE_TMP}" == "${REMOTE_TMP_ROOT}"/* ]] || die "unexpected remote temp dir"
  local i
  for i in "${!names[@]}"; do
    gc scp "${LOCAL_TMP}/${names[$i]}" "${VM}:${REMOTE_TMP}/${names[$i]}" \
      --zone "${ZONE}" --project "${PROJECT}"
  done

  local ts; ts="$(date -u +%Y%m%dT%H%M%SZ)"
  for i in "${!names[@]}"; do
    local name="${names[$i]}" unitspecs=()
    read -r -a unitspecs <<<"$(table_field "${name}" 3)"
    log "rollout ${name} -> ${unitspecs[*]}"
    local rc=0
    remote_apply apply "${name}" "${REMOTE_TMP}/${name}" "${ts}" "${shas[$i]}" "${unitspecs[@]}" || rc=$?
    if [[ "${rc}" -ne 0 ]]; then
      if [[ "${rc}" -eq 3 ]]; then
        log "ROLLBACK FAILED for ${name}; inspect the VM"
      else
        log "FAILED ${name} (status ${rc}): restoring backup"
        remote_apply rollback "${name}" "${REMOTE_TMP}/${name}" "${ts}" "${shas[$i]}" "${unitspecs[@]}" \
          || log "ROLLBACK FAILED for ${name}; inspect the VM"
      fi
      log "services already rolled out before ${name} remain installed"
      exit 1
    fi
  done
  log "rollout complete: ${names[*]}"
}

main "$@"
