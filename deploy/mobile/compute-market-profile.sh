#!/usr/bin/env bash
set -euo pipefail

# NU-54V-DK P08 Market Lab Mobile Profile Calculator
# Produces `<origin>|<keccak256_digest>|<base64_ca_der>[|<operator_origin>]`
# matching products/p08-market-services/cmd/marketd/mobile_profile.go and
# products/p02-user-app/android/app/src/main/java/com/nu54renter/ble/MarketLabModule.kt.
# Zero external dependencies (pure-Python Keccak-256 + openssl + python3 stdlib).

usage() {
  cat <<EOF
Usage: $(basename "$0") --origin <https://host[:port]> [options]

Options:
  --origin <URL>           REQUIRED exact HTTPS DNS origin of P08 marketd gateway
  --profile-json <FILE>    Optional path to /v1/profile JSON (otherwise fetches <origin>/v1/profile)
  --ca-pem <FILE>          Optional path to deployment CA PEM (otherwise extracts CA from TLS chain)
  --operator-origin <URL>  Optional separate HTTPS origin for operator console
  --self-test-keccak       Print Keccak-256 test vectors as JSON and exit
  -h, --help               Show this help
EOF
}

ORIGIN=""
PROFILE_JSON=""
CA_PEM=""
OPERATOR_ORIGIN=""
SELF_TEST=0

require_value() {
  if [[ $# -lt 2 || -z "${2:-}" ]]; then
    echo "ERROR: $1 requires a value" >&2
    usage >&2
    exit 1
  fi
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --origin)
      require_value "$1" "${2:-}"
      ORIGIN="$2"
      shift 2
      ;;
    --profile-json)
      require_value "$1" "${2:-}"
      PROFILE_JSON="$2"
      shift 2
      ;;
    --ca-pem)
      require_value "$1" "${2:-}"
      CA_PEM="$2"
      shift 2
      ;;
    --operator-origin)
      require_value "$1" "${2:-}"
      OPERATOR_ORIGIN="$2"
      shift 2
      ;;
    --self-test-keccak)
      SELF_TEST=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "ERROR: unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if [[ "$SELF_TEST" -eq 0 && -z "$ORIGIN" ]]; then
  echo "ERROR: --origin <https://host[:port]> is required" >&2
  usage >&2
  exit 1
fi

if ! command -v python3 >/dev/null 2>&1; then
  echo "ERROR: python3 is required" >&2
  exit 1
fi

find_openssl() {
  if [[ -n "${OPENSSL_BIN:-}" ]]; then
    echo "$OPENSSL_BIN"
    return
  fi
  for candidate in \
    "$(command -v openssl 2>/dev/null || true)" \
    "/opt/homebrew/opt/openssl@3/bin/openssl" \
    "/usr/local/opt/openssl@3/bin/openssl"; do
    if [[ -n "$candidate" && -x "$candidate" ]]; then
      if ! "$candidate" version 2>/dev/null | grep -qi "LibreSSL"; then
        echo "$candidate"
        return
      fi
    fi
  done
  command -v openssl
}

OPENSSL_CMD="$(find_openssl)"
if [[ -z "$OPENSSL_CMD" || ! -x "$OPENSSL_CMD" ]]; then
  echo "ERROR: openssl not found in PATH" >&2
  exit 1
fi

python3 -B - "$SELF_TEST" "$ORIGIN" "$PROFILE_JSON" "$CA_PEM" "$OPERATOR_ORIGIN" "$OPENSSL_CMD" <<'PY'
from __future__ import annotations

import base64
import json
import re
import ssl
import subprocess
import sys
import tempfile
import urllib.request
from pathlib import Path

# Standard Ethereum Keccak-256 (0x01 padding, NOT NIST SHA3-256 0x06)
_RC = (
    0x0000000000000001, 0x0000000000008082, 0x800000000000808A, 0x8000000080008000,
    0x000000000000808B, 0x0000000080000001, 0x8000000080008081, 0x8000000000008009,
    0x000000000000008A, 0x0000000000000088, 0x0000000080008009, 0x000000008000000A,
    0x000000008000808B, 0x800000000000008B, 0x8000000000008089, 0x8000000000008003,
    0x8000000000008002, 0x8000000000000080, 0x000000000000800A, 0x800000008000000A,
    0x8000000080008081, 0x8000000000008080, 0x0000000080000001, 0x8000000080008008,
)
_ROT = (
    (0, 36, 3, 41, 18),
    (1, 44, 10, 45, 2),
    (62, 6, 43, 15, 61),
    (28, 55, 25, 21, 56),
    (27, 20, 39, 8, 14),
)
_MASK64 = 0xFFFFFFFFFFFFFFFF


def _rotl64(val: int, shift: int) -> int:
    if shift == 0:
        return val
    return ((val << shift) | (val >> (64 - shift))) & _MASK64


def _keccak_f1600(state: list[int]) -> None:
    for rc in _RC:
        c = [state[x] ^ state[x + 5] ^ state[x + 10] ^ state[x + 15] ^ state[x + 20] for x in range(5)]
        d = [c[(x - 1) % 5] ^ _rotl64(c[(x + 1) % 5], 1) for x in range(5)]
        for x in range(5):
            for y in range(5):
                state[x + 5 * y] ^= d[x]
        b = [0] * 25
        for x in range(5):
            for y in range(5):
                nx = y
                ny = (2 * x + 3 * y) % 5
                b[nx + 5 * ny] = _rotl64(state[x + 5 * y], _ROT[x][y])
        for x in range(5):
            for y in range(5):
                state[x + 5 * y] = b[x + 5 * y] ^ ((~b[((x + 1) % 5) + 5 * y]) & b[((x + 2) % 5) + 5 * y])
        state[0] ^= rc


def keccak256(data: bytes) -> bytes:
    rate = 136  # (1600 - 512) // 8
    padded = bytearray(data)
    padded.append(0x01)
    while len(padded) % rate != 0:
        padded.append(0x00)
    padded[-1] ^= 0x80

    state = [0] * 25
    for off in range(0, len(padded), rate):
        block = padded[off : off + rate]
        for i in range(rate // 8):
            state[i] ^= int.from_bytes(block[i * 8 : (i + 1) * 8], "little")
        _keccak_f1600(state)

    out = bytearray()
    for i in range(4):
        out.extend(state[i].to_bytes(8, "little"))
    return bytes(out)


ORIGIN_RE = re.compile(r"^https://([a-z0-9][a-z0-9.-]*[.][a-z][a-z0-9-]*)(?::([1-9][0-9]{0,4}))?$")
PEM_CERT_RE = re.compile(r"-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----", re.DOTALL)


def validate_origin(origin: str) -> tuple[str, int]:
    m = ORIGIN_RE.fullmatch(origin)
    if not m or len(origin) > 260:
        raise ValueError(f"Origin must be an exact HTTPS DNS origin (<= 260 chars): {origin!r}")
    host = m.group(1)
    port = int(m.group(2)) if m.group(2) else 443
    if port < 1 or port > 65535:
        raise ValueError(f"Invalid port in origin: {origin!r}")
    return host, port


def extract_ca_der(pem_text: str, openssl_cmd: str) -> tuple[str, bytes]:
    blocks = PEM_CERT_RE.findall(pem_text)
    if not blocks:
        raise ValueError("No PEM certificates found")
    # Inspect root-most certificates first
    for cert_pem in reversed(blocks):
        txt_proc = subprocess.run(
            [openssl_cmd, "x509", "-noout", "-text"],
            input=cert_pem.encode("utf-8"),
            capture_output=True,
            check=False,
        )
        if txt_proc.returncode != 0:
            continue
        cert_text = txt_proc.stdout.decode("utf-8", errors="replace")
        if re.search(r"Basic Constraints:[^\n]*\n\s*CA:TRUE\b", cert_text):
            der_proc = subprocess.run(
                [openssl_cmd, "x509", "-outform", "DER"],
                input=cert_pem.encode("utf-8"),
                capture_output=True,
                check=False,
            )
            if der_proc.returncode != 0:
                raise ValueError("Failed to convert CA certificate to DER")
            der = der_proc.stdout
            if len(der) > 4096:
                raise ValueError(f"CA DER exceeds 4096 bytes ({len(der)} bytes)")
            return cert_pem, der
    raise ValueError("No CA:TRUE certificate found; pass --ca-pem <ca.pem> explicitly")


def fetch_tls_chain_pem(host: str, port: int, openssl_cmd: str) -> str:
    proc = subprocess.run(
        [
            openssl_cmd,
            "s_client",
            "-showcerts",
            "-connect",
            f"{host}:{port}",
            "-servername",
            host,
        ],
        input=b"",
        capture_output=True,
        timeout=15,
        check=False,
    )
    output = proc.stdout.decode("utf-8", errors="replace")
    if not PEM_CERT_RE.search(output):
        err_msg = proc.stderr.decode("utf-8", errors="replace").strip()
        raise ValueError(f"Failed to retrieve TLS certificate chain from {host}:{port}: {err_msg}")
    return output


def compute_digest(profile_payload: dict) -> str:
    p = profile_payload.get("profile") if isinstance(profile_payload.get("profile"), dict) else profile_payload
    required = ("environment", "chainId", "genesis", "deploymentHeight", "deploymentHash", "quoteSigner", "venue", "base", "quote")
    for key in required:
        if key not in p:
            raise ValueError(f"Profile JSON missing required field: {key}")
    fields = [
        str(p["environment"]),
        str(int(p["chainId"])),
        str(p["genesis"]),
        str(int(p["deploymentHeight"])),
        str(p["deploymentHash"]),
        str(p["quoteSigner"]),
    ]
    for name in ("venue", "base", "quote"):
        contract = p[name]
        if not isinstance(contract, dict) or "address" not in contract or "codeHash" not in contract:
            raise ValueError(f"Profile contract {name} missing address/codeHash")
        fields.append(str(contract["address"]))
        fields.append(str(contract["codeHash"]))
    canonical = "|".join(fields).lower().encode("utf-8")
    return "0x" + keccak256(canonical).hex()


def main() -> int:
    self_test = sys.argv[1] == "1"
    origin = sys.argv[2]
    profile_json_path = sys.argv[3]
    ca_pem_path = sys.argv[4]
    operator_origin = sys.argv[5]
    openssl_cmd = sys.argv[6]

    if self_test:
        print(
            json.dumps(
                {
                    "empty": "0x" + keccak256(b"").hex(),
                    "abc": "0x" + keccak256(b"abc").hex(),
                }
            )
        )
        return 0

    host, port = validate_origin(origin)
    if operator_origin:
        validate_origin(operator_origin)
        if operator_origin.removesuffix(":443") == origin.removesuffix(":443"):
            raise ValueError("--operator-origin must differ from --origin")

    if ca_pem_path:
        pem_source = Path(ca_pem_path).read_text(encoding="utf-8")
    else:
        pem_source = fetch_tls_chain_pem(host, port, openssl_cmd)

    chosen_ca_pem, ca_der = extract_ca_der(pem_source, openssl_cmd)
    ca_b64 = base64.b64encode(ca_der).decode("ascii")
    if len(ca_b64) > 6000 or not re.fullmatch(r"[A-Za-z0-9+/]+={0,2}", ca_b64):
        raise ValueError("Encoded CA certificate exceeds MarketLabModule constraints")

    if profile_json_path:
        payload = json.loads(Path(profile_json_path).read_text(encoding="utf-8"))
    else:
        ctx = ssl.create_default_context()
        with tempfile.NamedTemporaryFile("w", suffix=".pem", encoding="utf-8") as tmp_ca:
            tmp_ca.write(chosen_ca_pem)
            tmp_ca.flush()
            ctx.load_verify_locations(cafile=tmp_ca.name)
            req = urllib.request.Request(f"{origin}/v1/profile", headers={"Accept": "application/json"})
            with urllib.request.urlopen(req, context=ctx, timeout=15) as resp:
                payload = json.loads(resp.read().decode("utf-8"))

    digest = compute_digest(payload)
    out_fields = [origin, digest, ca_b64]
    if operator_origin:
        out_fields.append(operator_origin)
    print("|".join(out_fields))
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        raise SystemExit(1)
PY
