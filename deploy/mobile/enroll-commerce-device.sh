#!/usr/bin/env bash
set -euo pipefail

# NU-54V-DK Zero-Secret Commerce Device Enrollment Helper (P02 customer & P04 terminal)
# Generates/signs device client certificates from Android Keystore public keys,
# atomically merges the new client cert SHA-256 grant into grants.json (preserving existing grants),
# and writes enrollment.json + server-pin.txt + proof-pin.txt into --out-dir (0700).

usage() {
  cat <<EOF
Usage: $(basename "$0") --role terminal|customer --endpoint <URL> --tenant <UUID> --branch <UUID> --pubkey <B64_SPKI> --out-dir <DIR> (--local-etc-dir <DIR> | --ssh-cmd <CMD> | --gcloud-vm <VM> --gcloud-zone <ZONE> --gcloud-project <PROJECT>) [options]

Required:
  --role terminal|customer       Device role (terminal = P04 kiosk, customer = P02 phone)
  --endpoint <URL>               HTTPS origin or /v2/commerce endpoint URL
  --tenant <UUID>                Tenant UUID v4
  --branch <UUID>                Branch UUID v4
  --pubkey <B64_SPKI>            Base64 SPKI DER public key from Http.publicIdentity(role)
  --out-dir <DIR>                Local output directory (created 0700; receives enrollment.json + pins)

Target host (choose exactly one):
  --local-etc-dir <DIR>          Local opsd-commerce config dir (for local/offline runs & tests)
  --ssh-cmd <CMD>                Custom SSH command prefix (e.g. "ssh -i ~/.ssh/key user@host")
  --gcloud-vm <VM>               GCE VM name (requires --gcloud-zone and --gcloud-project)
  --gcloud-zone <ZONE>           GCE zone
  --gcloud-project <PROJECT>     GCP project ID
  --remote-etc-dir <DIR>         Remote opsd-commerce config dir (default: /etc/opsd-commerce)
  --sudo                         Run remote worker under sudo on SSH / gcloud host

Optional Identity & Payment:
  --subject <UUID>               Device subject UUID v4 (default: generated random UUID v4)
  --ttl-seconds <SECONDS>        Grant/certificate lifetime in seconds (default: 2592000 = 30d)
  --server-pin <64HEX>           Override server TLS leaf SPKI SHA-256 pin
  --max-base-units <INT>         Payment maxBaseUnits when profiles.json present (default: 30000000)
  --rpc <HTTPS_URL>              Optional chain RPC URL added to payment profile
  --pickup-kitchen               Set pickupKitchen=true (terminal role only)

Optional Nearby / Board Transport (BLE TLS):
  --nearby-pubkey <B64_SPKI>     Base64 SPKI DER from Nearby.publicIdentity()
  --nearby-peer-pin <64HEX>      Expected peer SPKI SHA-256 for nearby TLS
  --nearby-peer-pubkey <B64>     Expected peer Base64 SPKI DER (computes SHA-256 pin)
  --nearby-peer-cert <FILE>      Expected peer X.509 cert file (computes SPKI SHA-256 pin)
  --nearby-peer-subject <UUID>   Expected peer subject UUID v4
  --nearby-peers-json <JSON|FILE>
                                 JSON array of [{"pin":"...","principal":"...","expiresAt":...}]
  --payment-pubkey <B64_SPKI>    Base64 SPKI DER from Nearby.paymentPublicIdentity() (terminal only)
  --board-pin <64HEX>            Expected P01 board SPKI SHA-256 (terminal only)
  --board-pubkey <B64_SPKI>      Expected P01 board Base64 SPKI DER (terminal only)
  --board-cert <FILE>            Expected P01 board X.509 cert file (terminal only)
  --board-subject <UUID>         Expected P01 board UUID v4 (terminal only)

Optional etc-dir file overrides:
  --ca-cert <PATH>               CA certificate path inside etc-dir (default: ca.pem / ca.crt)
  --ca-key <PATH>                CA private key path inside etc-dir (default: ca.key)
  --server-cert <PATH>           Server TLS leaf cert path inside etc-dir (default: server.pem)
  --grants-file <PATH>           Grants JSON path inside etc-dir (default: grants.json)
  --profiles-file <PATH>         Profiles JSON path inside etc-dir (default: profiles.json)
  --presentation-key-file <PATH> Presentation seed hex path inside etc-dir (default: presentation.key)
  -h, --help                     Show this help
EOF
}

ROLE=""
ENDPOINT=""
TENANT=""
BRANCH=""
SUBJECT=""
PUBKEY=""
TTL_SECONDS="2592000"
OUT_DIR=""
LOCAL_ETC_DIR=""
SSH_CMD=""
GCLOUD_VM=""
GCLOUD_ZONE=""
GCLOUD_PROJECT=""
REMOTE_ETC_DIR="/etc/opsd-commerce"
USE_SUDO=0
SERVER_PIN=""
MAX_BASE_UNITS="30000000"
RPC_URL=""
PICKUP_KITCHEN=0

NEARBY_PUBKEY=""
NEARBY_PEER_PIN=""
NEARBY_PEER_PUBKEY=""
NEARBY_PEER_CERT=""
NEARBY_PEER_SUBJECT=""
NEARBY_PEERS_JSON=""

PAYMENT_PUBKEY=""
BOARD_PIN=""
BOARD_PUBKEY=""
BOARD_CERT=""
BOARD_SUBJECT=""

CA_CERT_OVERRIDE=""
CA_KEY_OVERRIDE=""
SERVER_CERT_OVERRIDE=""
GRANTS_FILE_OVERRIDE=""
PROFILES_FILE_OVERRIDE=""
PRESENTATION_KEY_OVERRIDE=""

require_value() {
  if [[ $# -lt 2 || -z "${2:-}" ]]; then
    echo "ERROR: $1 requires a value" >&2
    usage >&2
    exit 1
  fi
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --role) require_value "$1" "${2:-}"; ROLE="$2"; shift 2 ;;
    --endpoint) require_value "$1" "${2:-}"; ENDPOINT="$2"; shift 2 ;;
    --tenant) require_value "$1" "${2:-}"; TENANT="$2"; shift 2 ;;
    --branch) require_value "$1" "${2:-}"; BRANCH="$2"; shift 2 ;;
    --subject) require_value "$1" "${2:-}"; SUBJECT="$2"; shift 2 ;;
    --pubkey) require_value "$1" "${2:-}"; PUBKEY="$2"; shift 2 ;;
    --ttl-seconds) require_value "$1" "${2:-}"; TTL_SECONDS="$2"; shift 2 ;;
    --out-dir) require_value "$1" "${2:-}"; OUT_DIR="$2"; shift 2 ;;
    --local-etc-dir) require_value "$1" "${2:-}"; LOCAL_ETC_DIR="$2"; shift 2 ;;
    --ssh-cmd) require_value "$1" "${2:-}"; SSH_CMD="$2"; shift 2 ;;
    --gcloud-vm) require_value "$1" "${2:-}"; GCLOUD_VM="$2"; shift 2 ;;
    --gcloud-zone) require_value "$1" "${2:-}"; GCLOUD_ZONE="$2"; shift 2 ;;
    --gcloud-project) require_value "$1" "${2:-}"; GCLOUD_PROJECT="$2"; shift 2 ;;
    --remote-etc-dir) require_value "$1" "${2:-}"; REMOTE_ETC_DIR="$2"; shift 2 ;;
    --sudo) USE_SUDO=1; shift ;;
    --server-pin) require_value "$1" "${2:-}"; SERVER_PIN="$2"; shift 2 ;;
    --max-base-units) require_value "$1" "${2:-}"; MAX_BASE_UNITS="$2"; shift 2 ;;
    --rpc) require_value "$1" "${2:-}"; RPC_URL="$2"; shift 2 ;;
    --pickup-kitchen) PICKUP_KITCHEN=1; shift ;;
    --nearby-pubkey) require_value "$1" "${2:-}"; NEARBY_PUBKEY="$2"; shift 2 ;;
    --nearby-peer-pin) require_value "$1" "${2:-}"; NEARBY_PEER_PIN="$2"; shift 2 ;;
    --nearby-peer-pubkey) require_value "$1" "${2:-}"; NEARBY_PEER_PUBKEY="$2"; shift 2 ;;
    --nearby-peer-cert) require_value "$1" "${2:-}"; NEARBY_PEER_CERT="$2"; shift 2 ;;
    --nearby-peer-subject) require_value "$1" "${2:-}"; NEARBY_PEER_SUBJECT="$2"; shift 2 ;;
    --nearby-peers-json) require_value "$1" "${2:-}"; NEARBY_PEERS_JSON="$2"; shift 2 ;;
    --payment-pubkey) require_value "$1" "${2:-}"; PAYMENT_PUBKEY="$2"; shift 2 ;;
    --board-pin) require_value "$1" "${2:-}"; BOARD_PIN="$2"; shift 2 ;;
    --board-pubkey) require_value "$1" "${2:-}"; BOARD_PUBKEY="$2"; shift 2 ;;
    --board-cert) require_value "$1" "${2:-}"; BOARD_CERT="$2"; shift 2 ;;
    --board-subject) require_value "$1" "${2:-}"; BOARD_SUBJECT="$2"; shift 2 ;;
    --ca-cert) require_value "$1" "${2:-}"; CA_CERT_OVERRIDE="$2"; shift 2 ;;
    --ca-key) require_value "$1" "${2:-}"; CA_KEY_OVERRIDE="$2"; shift 2 ;;
    --server-cert) require_value "$1" "${2:-}"; SERVER_CERT_OVERRIDE="$2"; shift 2 ;;
    --grants-file) require_value "$1" "${2:-}"; GRANTS_FILE_OVERRIDE="$2"; shift 2 ;;
    --profiles-file) require_value "$1" "${2:-}"; PROFILES_FILE_OVERRIDE="$2"; shift 2 ;;
    --presentation-key-file) require_value "$1" "${2:-}"; PRESENTATION_KEY_OVERRIDE="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "ERROR: unknown argument: $1" >&2; usage >&2; exit 1 ;;
  esac
done

if ! command -v python3 >/dev/null 2>&1; then
  echo "ERROR: python3 is required" >&2
  exit 1
fi

TARGET_MODES=0
[[ -n "$LOCAL_ETC_DIR" ]] && TARGET_MODES=$((TARGET_MODES + 1))
[[ -n "$SSH_CMD" ]] && TARGET_MODES=$((TARGET_MODES + 1))
[[ -n "$GCLOUD_VM" ]] && TARGET_MODES=$((TARGET_MODES + 1))

if [[ "$TARGET_MODES" -ne 1 ]]; then
  echo "ERROR: specify exactly one target mode: --local-etc-dir, --ssh-cmd, or --gcloud-vm" >&2
  exit 1
fi

if [[ -n "$GCLOUD_VM" && ( -z "$GCLOUD_ZONE" || -z "$GCLOUD_PROJECT" ) ]]; then
  echo "ERROR: --gcloud-vm requires both --gcloud-zone and --gcloud-project" >&2
  exit 1
fi

for req_pair in "role:$ROLE" "endpoint:$ENDPOINT" "tenant:$TENANT" "branch:$BRANCH" "pubkey:$PUBKEY" "out-dir:$OUT_DIR"; do
  name="${req_pair%%:*}"
  val="${req_pair#*:}"
  if [[ -z "$val" ]]; then
    echo "ERROR: --${name} is required" >&2
    exit 1
  fi
done

find_local_openssl() {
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

LOCAL_OPENSSL="$(find_local_openssl)"

# Build validated request JSON locally (and compute peer pins from local cert/pubkey files if supplied).
# Pass inputs via environment into single-quoted heredoc for Bash 3.2 portability and newline safety.
REQUEST_JSON="$(
  ENROLL_ROLE="$ROLE" \
  ENROLL_ENDPOINT="$ENDPOINT" \
  ENROLL_TENANT="$TENANT" \
  ENROLL_BRANCH="$BRANCH" \
  ENROLL_SUBJECT="$SUBJECT" \
  ENROLL_PUBKEY="$PUBKEY" \
  ENROLL_TTL_SECONDS="$TTL_SECONDS" \
  ENROLL_MAX_BASE_UNITS="$MAX_BASE_UNITS" \
  ENROLL_RPC_URL="$RPC_URL" \
  ENROLL_SERVER_PIN="$SERVER_PIN" \
  ENROLL_PICKUP_KITCHEN="$PICKUP_KITCHEN" \
  ENROLL_NEARBY_PUBKEY="$NEARBY_PUBKEY" \
  ENROLL_NEARBY_PEERS_JSON="$NEARBY_PEERS_JSON" \
  ENROLL_NEARBY_PEER_PIN="$NEARBY_PEER_PIN" \
  ENROLL_NEARBY_PEER_PUBKEY="$NEARBY_PEER_PUBKEY" \
  ENROLL_NEARBY_PEER_CERT="$NEARBY_PEER_CERT" \
  ENROLL_NEARBY_PEER_SUBJECT="$NEARBY_PEER_SUBJECT" \
  ENROLL_PAYMENT_PUBKEY="$PAYMENT_PUBKEY" \
  ENROLL_BOARD_PIN="$BOARD_PIN" \
  ENROLL_BOARD_PUBKEY="$BOARD_PUBKEY" \
  ENROLL_BOARD_CERT="$BOARD_CERT" \
  ENROLL_BOARD_SUBJECT="$BOARD_SUBJECT" \
  ENROLL_LOCAL_OPENSSL="$LOCAL_OPENSSL" \
  ENROLL_LOCAL_ETC_DIR="$LOCAL_ETC_DIR" \
  ENROLL_REMOTE_ETC_DIR="$REMOTE_ETC_DIR" \
  ENROLL_CA_CERT_OVERRIDE="$CA_CERT_OVERRIDE" \
  ENROLL_CA_KEY_OVERRIDE="$CA_KEY_OVERRIDE" \
  ENROLL_SERVER_CERT_OVERRIDE="$SERVER_CERT_OVERRIDE" \
  ENROLL_GRANTS_FILE_OVERRIDE="$GRANTS_FILE_OVERRIDE" \
  ENROLL_PROFILES_FILE_OVERRIDE="$PROFILES_FILE_OVERRIDE" \
  ENROLL_PRESENTATION_KEY_OVERRIDE="$PRESENTATION_KEY_OVERRIDE" \
  python3 -B - <<'PY'
from __future__ import annotations

import base64
import hashlib
import json
import os
import re
import subprocess
import sys
import urllib.parse
import uuid
from pathlib import Path

UUID_RE = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
HEX64_RE = re.compile(r"^[0-9a-f]{64}$")


def norm_uuid(raw: str, label: str) -> str:
    val = raw.strip().lower()
    if not UUID_RE.fullmatch(val):
        raise ValueError(f"{label} must be a valid UUID v4: {raw!r}")
    return val


def norm_endpoint(raw: str) -> str:
    parsed = urllib.parse.urlsplit(raw.strip())
    if parsed.scheme != "https" or not parsed.hostname or parsed.username or parsed.password or parsed.query or parsed.fragment:
        raise ValueError(f"--endpoint must be an HTTPS URL without credentials, query, or fragment: {raw!r}")
    if parsed.path in ("", "/"):
        path = "/v2/commerce"
    elif parsed.path == "/v2/commerce":
        path = "/v2/commerce"
    else:
        raise ValueError(f"--endpoint path must be empty or /v2/commerce (got {parsed.path!r})")
    return f"https://{parsed.netloc}{path}"


def spki_pin_from_inputs(pin_raw: str, pubkey_raw: str, cert_path: str, label: str, openssl_cmd: str) -> str:
    provided = [bool(pin_raw), bool(pubkey_raw), bool(cert_path)]
    if sum(provided) != 1:
        raise ValueError(f"{label}: provide exactly one of pin, pubkey, or cert")
    if pin_raw:
        pin = pin_raw.strip().lower()
        if not HEX64_RE.fullmatch(pin):
            raise ValueError(f"{label} pin must be 64 hex chars")
        return pin
    if pubkey_raw:
        der = base64.b64decode(pubkey_raw.strip(), validate=True)
        return hashlib.sha256(der).hexdigest()
    cert_bytes = Path(cert_path).read_bytes()
    inform = "PEM" if b"-----BEGIN CERTIFICATE-----" in cert_bytes else "DER"
    pub_pem = subprocess.check_output(
        [openssl_cmd, "x509", "-inform", inform, "-pubkey", "-noout"],
        input=cert_bytes,
    )
    spki_der = subprocess.check_output(
        [openssl_cmd, "pkey", "-pubin", "-outform", "DER"],
        input=pub_pem,
    )
    return hashlib.sha256(spki_der).hexdigest()


def check_pubkey_b64(raw: str, label: str) -> str:
    cleaned = raw.strip()
    der = base64.b64decode(cleaned, validate=True)
    if len(der) < 32 or len(der) > 512:
        raise ValueError(f"{label} SPKI DER length out of bounds")
    return cleaned


role = os.environ["ENROLL_ROLE"]
if role not in ("terminal", "customer"):
    raise ValueError(f"--role must be 'terminal' or 'customer' (got: {role!r})")

endpoint = norm_endpoint(os.environ["ENROLL_ENDPOINT"])
tenant = norm_uuid(os.environ["ENROLL_TENANT"], "--tenant")
branch = norm_uuid(os.environ["ENROLL_BRANCH"], "--branch")
subject_raw = os.environ["ENROLL_SUBJECT"]
subject = norm_uuid(subject_raw, "--subject") if subject_raw else str(uuid.uuid4())
pubkey = check_pubkey_b64(os.environ["ENROLL_PUBKEY"], "--pubkey")

ttl_seconds = int(os.environ["ENROLL_TTL_SECONDS"])
if ttl_seconds < 60 or ttl_seconds > 3650 * 86400:
    raise ValueError("--ttl-seconds must be between 60 and 315360000")

max_base_units = os.environ["ENROLL_MAX_BASE_UNITS"].strip()
if not re.fullmatch(r"[1-9][0-9]{0,31}", max_base_units):
    raise ValueError("--max-base-units must be a positive integer string")

rpc_url = os.environ["ENROLL_RPC_URL"].strip()
if rpc_url:
    parsed_rpc = urllib.parse.urlsplit(rpc_url)
    if parsed_rpc.scheme != "https" or not parsed_rpc.hostname or parsed_rpc.username or parsed_rpc.password:
        raise ValueError("--rpc must be an HTTPS URL")

server_pin = os.environ["ENROLL_SERVER_PIN"].strip().lower()
if server_pin and not HEX64_RE.fullmatch(server_pin):
    raise ValueError("--server-pin must be 64 hex chars")

pickup_kitchen = os.environ["ENROLL_PICKUP_KITCHEN"] == "1"
if pickup_kitchen and role != "terminal":
    raise ValueError("--pickup-kitchen is only valid for --role terminal")

nearby_cfg = None
nearby_pubkey_raw = os.environ["ENROLL_NEARBY_PUBKEY"].strip()
if nearby_pubkey_raw:
    nearby_pubkey = check_pubkey_b64(nearby_pubkey_raw, "--nearby-pubkey")
    peers_arg = os.environ["ENROLL_NEARBY_PEERS_JSON"].strip()
    if peers_arg:
        raw_peers = Path(peers_arg).read_text(encoding="utf-8") if Path(peers_arg).is_file() else peers_arg
        parsed_peers = json.loads(raw_peers)
        if not isinstance(parsed_peers, list) or not (1 <= len(parsed_peers) <= 64):
            raise ValueError("--nearby-peers-json must be a non-empty JSON array (1..64)")
        peers = []
        for entry in parsed_peers:
            pin = str(entry["pin"]).strip().lower()
            if not HEX64_RE.fullmatch(pin):
                raise ValueError(f"Invalid nearby peer pin: {pin!r}")
            peer_entry = {
                "pin": pin,
                "principal": norm_uuid(str(entry["principal"]), "nearby peer principal"),
            }
            if "expiresAt" in entry:
                peer_entry["expiresAt"] = int(entry["expiresAt"])
            peers.append(peer_entry)
    else:
        peer_pin = spki_pin_from_inputs(
            os.environ["ENROLL_NEARBY_PEER_PIN"],
            os.environ["ENROLL_NEARBY_PEER_PUBKEY"],
            os.environ["ENROLL_NEARBY_PEER_CERT"],
            "nearby peer",
            os.environ["ENROLL_LOCAL_OPENSSL"],
        )
        peer_subject = norm_uuid(os.environ["ENROLL_NEARBY_PEER_SUBJECT"], "--nearby-peer-subject")
        peers = [{"pin": peer_pin, "principal": peer_subject}]
    nearby_cfg = {"pubkey": nearby_pubkey, "peers": peers}

board_cfg = None
payment_pubkey_raw = os.environ["ENROLL_PAYMENT_PUBKEY"].strip()
if payment_pubkey_raw:
    if role != "terminal":
        raise ValueError("--payment-pubkey is only valid for --role terminal")
    payment_pubkey = check_pubkey_b64(payment_pubkey_raw, "--payment-pubkey")
    board_pin = spki_pin_from_inputs(
        os.environ["ENROLL_BOARD_PIN"],
        os.environ["ENROLL_BOARD_PUBKEY"],
        os.environ["ENROLL_BOARD_CERT"],
        "board",
        os.environ["ENROLL_LOCAL_OPENSSL"],
    )
    board_subject = norm_uuid(os.environ["ENROLL_BOARD_SUBJECT"], "--board-subject")
    board_cfg = {"pubkey": payment_pubkey, "peers": [{"pin": board_pin, "principal": board_subject}]}

etc_dir = os.environ["ENROLL_LOCAL_ETC_DIR"] or os.environ["ENROLL_REMOTE_ETC_DIR"]

payload = {
    "etcDir": etc_dir,
    "role": role,
    "endpoint": endpoint,
    "tenant": tenant,
    "branch": branch,
    "subject": subject,
    "pubkey": pubkey,
    "ttlSeconds": ttl_seconds,
    "serverPin": server_pin,
    "maxBaseUnits": max_base_units,
    "rpc": rpc_url,
    "pickupKitchen": pickup_kitchen,
    "nearby": nearby_cfg,
    "boardTransport": board_cfg,
    "overrides": {
        "caCert": os.environ["ENROLL_CA_CERT_OVERRIDE"],
        "caKey": os.environ["ENROLL_CA_KEY_OVERRIDE"],
        "serverCert": os.environ["ENROLL_SERVER_CERT_OVERRIDE"],
        "grantsFile": os.environ["ENROLL_GRANTS_FILE_OVERRIDE"],
        "profilesFile": os.environ["ENROLL_PROFILES_FILE_OVERRIDE"],
        "presentationKeyFile": os.environ["ENROLL_PRESENTATION_KEY_OVERRIDE"],
    },
}
print(json.dumps(payload, separators=(",", ":")))
PY
)"

# Worker script executed either locally (in --local-etc-dir) or remotely via stdin over SSH.
read -r -d '' REMOTE_WORKER <<'PY_WORKER' || true
from __future__ import annotations

import base64
import hashlib
import json
import math
import os
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path


def find_openssl() -> str:
    env_bin = os.environ.get("OPENSSL_BIN")
    if env_bin:
        return env_bin
    for candidate in (
        shutil.which("openssl") or "",
        "/opt/homebrew/opt/openssl@3/bin/openssl",
        "/usr/local/opt/openssl@3/bin/openssl",
    ):
        if candidate and Path(candidate).is_file():
            res = subprocess.run([candidate, "version"], capture_output=True, text=True, check=False)
            if res.returncode == 0 and "LibreSSL" not in res.stdout:
                return candidate
    cmd = shutil.which("openssl")
    if not cmd:
        raise RuntimeError("openssl not found on target host")
    return cmd


def resolve_path(etc_dir: Path, override: str, candidates: tuple[str, ...], required: bool) -> Path | None:
    if override:
        p = Path(override) if Path(override).is_absolute() else (etc_dir / override)
        if required and not p.is_file():
            raise FileNotFoundError(f"Required file not found: {p}")
        return p if p.is_file() else None
    for name in candidates:
        p = etc_dir / name
        if p.is_file():
            return p
    if required:
        raise FileNotFoundError(f"None of {candidates} found in {etc_dir}")
    return None


def sign_client_cert(
    openssl_cmd: str,
    ca_cert: Path,
    ca_key: Path,
    pubkey_b64: str,
    role: str,
    cn_label: str,
    days: int,
) -> tuple[bytes, str]:
    pub_der = base64.b64decode(pubkey_b64)
    with tempfile.TemporaryDirectory(prefix="nu54-enroll-") as tmp:
        tmp_dir = Path(tmp)
        pub_der_path = tmp_dir / "pub.der"
        pub_pem_path = tmp_dir / "pub.pem"
        dummy_key = tmp_dir / "dummy.key"
        dummy_csr = tmp_dir / "dummy.csr"
        ext_path = tmp_dir / "leaf.ext"
        leaf_pem = tmp_dir / "leaf.pem"
        leaf_der_path = tmp_dir / "leaf.der"

        pub_der_path.write_bytes(pub_der)
        subprocess.run(
            [openssl_cmd, "pkey", "-pubin", "-inform", "DER", "-in", str(pub_der_path), "-out", str(pub_pem_path)],
            check=True,
            capture_output=True,
        )
        subprocess.run(
            [
                openssl_cmd,
                "req",
                "-new",
                "-newkey",
                "ec",
                "-pkeyopt",
                "ec_paramgen_curve:P-256",
                "-nodes",
                "-subj",
                f"/CN={cn_label}",
                "-keyout",
                str(dummy_key),
                "-out",
                str(dummy_csr),
            ],
            check=True,
            capture_output=True,
        )
        dummy_key.unlink()
        ext_path.write_text(
            "basicConstraints=critical,CA:FALSE\n"
            "keyUsage=critical,digitalSignature\n"
            "extendedKeyUsage=clientAuth,serverAuth\n"
            f"subjectAltName=URI:urn:nu54:role:{role}\n",
            encoding="utf-8",
        )
        # 127-bit positive random serial so we never mutate ca.srl
        serial_bytes = bytearray(secrets.token_bytes(16))
        serial_bytes[0] &= 0x7F
        if serial_bytes[0] == 0:
            serial_bytes[0] = 0x01
        serial_hex = "0x" + bytes(serial_bytes).hex()
        subprocess.run(
            [
                openssl_cmd,
                "x509",
                "-req",
                "-in",
                str(dummy_csr),
                "-force_pubkey",
                str(pub_pem_path),
                "-CA",
                str(ca_cert),
                "-CAkey",
                str(ca_key),
                "-set_serial",
                serial_hex,
                "-days",
                str(days),
                "-extfile",
                str(ext_path),
                "-out",
                str(leaf_pem),
            ],
            check=True,
            capture_output=True,
        )
        subprocess.run(
            [openssl_cmd, "x509", "-in", str(leaf_pem), "-outform", "DER", "-out", str(leaf_der_path)],
            check=True,
            capture_output=True,
        )
        der = leaf_der_path.read_bytes()
        return der, hashlib.sha256(der).hexdigest()


def cert_to_der_b64(openssl_cmd: str, cert_path: Path) -> str:
    raw = cert_path.read_bytes()
    if b"-----BEGIN CERTIFICATE-----" in raw:
        der = subprocess.check_output([openssl_cmd, "x509", "-in", str(cert_path), "-outform", "DER"])
    else:
        der = raw
    return base64.b64encode(der).decode("ascii")


def server_spki_pin(openssl_cmd: str, server_cert: Path) -> str:
    raw = server_cert.read_bytes()
    inform = "PEM" if b"-----BEGIN CERTIFICATE-----" in raw else "DER"
    pub_pem = subprocess.check_output([openssl_cmd, "x509", "-inform", inform, "-in", str(server_cert), "-pubkey", "-noout"])
    spki_der = subprocess.check_output([openssl_cmd, "pkey", "-pubin", "-outform", "DER"], input=pub_pem)
    return hashlib.sha256(spki_der).hexdigest()


def ed25519_pubkey_from_seed_file(openssl_cmd: str, key_file: Path) -> str:
    seed_hex = key_file.read_text(encoding="utf-8").strip()
    if not re.fullmatch(r"[0-9a-fA-F]{64}", seed_hex):
        raise ValueError(f"Invalid presentation seed hex in {key_file}")
    seed = bytes.fromhex(seed_hex)
    if seed == b"\x00" * 32:
        raise ValueError("Presentation seed must not be all zeros")
    pkcs8_der = bytes.fromhex("302e020100300506032b657004220420") + seed
    pub_der = subprocess.check_output(
        [openssl_cmd, "pkey", "-inform", "DER", "-pubout", "-outform", "DER"],
        input=pkcs8_der,
    )
    if len(pub_der) != 44:
        raise ValueError("Unexpected Ed25519 SPKI DER length")
    return pub_der[-32:].hex()


def atomic_merge_grants(grants_path: Path, cert_fp: str, principal: dict) -> None:
    if grants_path.exists():
        existing_raw = grants_path.read_text(encoding="utf-8").strip()
        grants = json.loads(existing_raw) if existing_raw else {}
        if not isinstance(grants, dict):
            raise ValueError(f"{grants_path} must contain a JSON object")
        st = grants_path.stat()
        mode = st.st_mode & 0o777
        owner_uid, owner_gid = st.st_uid, st.st_gid
    else:
        grants = {}
        mode = 0o600
        parent_st = grants_path.parent.stat()
        owner_uid, owner_gid = parent_st.st_uid, parent_st.st_gid
    grants[cert_fp] = principal
    fd, tmp_name = tempfile.mkstemp(dir=str(grants_path.parent), prefix=".grants.json.")
    try:
        os.chmod(tmp_name, mode)
        if os.geteuid() == 0:
            os.chown(tmp_name, owner_uid, owner_gid)
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            json.dump(grants, fh, indent=2, sort_keys=True)
            fh.write("\n")
            fh.flush()
            os.fsync(fh.fileno())
        os.replace(tmp_name, grants_path)
    except Exception:
        if os.path.exists(tmp_name):
            os.unlink(tmp_name)
        raise


def main() -> int:
    req = json.loads(sys.stdin.read())
    openssl_cmd = find_openssl()
    etc_dir = Path(req["etcDir"])
    if not etc_dir.is_dir():
        raise FileNotFoundError(f"etc-dir does not exist: {etc_dir}")

    overrides = req["overrides"]
    ca_cert = resolve_path(etc_dir, overrides["caCert"], ("ca.pem", "ca.crt"), required=True)
    ca_key = resolve_path(etc_dir, overrides["caKey"], ("ca.key",), required=True)
    grants_path = resolve_path(etc_dir, overrides["grantsFile"], ("grants.json",), required=False) or (
        etc_dir / (overrides["grantsFile"] or "grants.json")
    )

    server_pin = req["serverPin"]
    if not server_pin:
        server_cert = resolve_path(
            etc_dir,
            overrides["serverCert"],
            ("server.pem", "server.crt", "commerce.pem", "tls.crt"),
            required=True,
        )
        server_pin = server_spki_pin(openssl_cmd, server_cert)

    ttl_seconds = int(req["ttlSeconds"])
    days = max(1, math.ceil(ttl_seconds / 86400))
    expires_at = int(time.time()) + ttl_seconds
    role = req["role"]
    tenant = req["tenant"]
    branch = req["branch"]
    subject = req["subject"]

    leaf_der, leaf_fp = sign_client_cert(
        openssl_cmd,
        ca_cert,
        ca_key,
        req["pubkey"],
        role,
        f"nu54-{role}-{subject}",
        days,
    )
    ca_b64 = cert_to_der_b64(openssl_cmd, ca_cert)
    leaf_b64 = base64.b64encode(leaf_der).decode("ascii")

    atomic_merge_grants(
        grants_path,
        leaf_fp,
        {
            "tenantRef": tenant,
            "subjectRef": subject,
            "role": role,
            "expiresAt": expires_at,
        },
    )

    enrollment: dict = {
        "endpoint": req["endpoint"],
        "pin": server_pin,
        "ca": ca_b64,
        "certificates": [leaf_b64],
        "scope": {
            "role": role,
            "tenantRef": tenant,
            "branchRef": branch,
            "subjectRef": subject,
            "expiresAt": expires_at,
        },
    }

    proof_pin = ""
    profiles_path = resolve_path(etc_dir, overrides["profilesFile"], ("profiles.json",), required=False)
    pres_key_path = resolve_path(
        etc_dir,
        overrides["presentationKeyFile"],
        ("presentation.key", "presentation-key"),
        required=False,
    )
    if profiles_path is not None:
        profiles_doc = json.loads(profiles_path.read_text(encoding="utf-8"))
        branch_profile = profiles_doc.get(branch)
        if branch_profile is not None:
            chain_val = int(branch_profile.get("chain", branch_profile.get("chainId")))
            merchant_id = str(branch_profile["merchantId"]).lower()
            if merchant_id.startswith("0x"):
                merchant_id = merchant_id[2:]
            payment_obj: dict = {
                "chain": chain_val,
                "contract": str(branch_profile["contract"]).lower(),
                "asset": str(branch_profile["asset"]).lower(),
                "beneficiary": str(branch_profile["beneficiary"]).lower(),
                "signer": str(branch_profile["signer"]).lower(),
                "merchantId": merchant_id,
                "keyVersion": int(branch_profile["keyVersion"]),
                "beneficiaryVersion": int(branch_profile["beneficiaryVersion"]),
                "maxBaseUnits": req["maxBaseUnits"],
            }
            if "abiSha256" in branch_profile and branch_profile["abiSha256"]:
                payment_obj["abiSha256"] = str(branch_profile["abiSha256"]).lower()
            if "token" in branch_profile and branch_profile["token"]:
                payment_obj["token"] = branch_profile["token"]
            if req["rpc"]:
                payment_obj["rpc"] = req["rpc"]
            if pres_key_path is not None:
                pres_pub_hex = ed25519_pubkey_from_seed_file(openssl_cmd, pres_key_path)
                payment_obj["presentationKey"] = pres_pub_hex
                proof_pin = hashlib.sha256(bytes.fromhex(pres_pub_hex)).hexdigest()
            enrollment["payment"] = payment_obj
    elif pres_key_path is not None:
        pres_pub_hex = ed25519_pubkey_from_seed_file(openssl_cmd, pres_key_path)
        proof_pin = hashlib.sha256(bytes.fromhex(pres_pub_hex)).hexdigest()

    if req["pickupKitchen"]:
        enrollment["pickupKitchen"] = True

    if req["nearby"] is not None:
        nearby_der, _ = sign_client_cert(
            openssl_cmd,
            ca_cert,
            ca_key,
            req["nearby"]["pubkey"],
            role,
            f"nu54-nearby-{role}-{subject}",
            days,
        )
        peers = []
        for entry in req["nearby"]["peers"]:
            peers.append(
                {
                    "pin": entry["pin"],
                    "principal": entry["principal"],
                    "branch": branch,
                    "expiresAt": int(entry.get("expiresAt", expires_at)),
                }
            )
        enrollment["nearby"] = {
            "ca": ca_b64,
            "branch": branch,
            "expiresAt": expires_at,
            "certificates": [base64.b64encode(nearby_der).decode("ascii")],
            "peers": peers,
        }

    if req["boardTransport"] is not None:
        board_der, _ = sign_client_cert(
            openssl_cmd,
            ca_cert,
            ca_key,
            req["boardTransport"]["pubkey"],
            "terminal",
            f"nu54-payment-terminal-{subject}",
            days,
        )
        peers = []
        for entry in req["boardTransport"]["peers"]:
            peers.append(
                {
                    "pin": entry["pin"],
                    "principal": entry["principal"],
                    "branch": branch,
                    "expiresAt": int(entry.get("expiresAt", expires_at)),
                }
            )
        enrollment["boardTransport"] = {
            "ca": ca_b64,
            "branch": branch,
            "expiresAt": expires_at,
            "certificates": [base64.b64encode(board_der).decode("ascii")],
            "peers": peers,
        }

    encoded = json.dumps(enrollment, separators=(",", ":"))
    if len(encoded.encode("utf-8")) > 16384:
        raise ValueError(f"Generated enrollment JSON exceeds 16384 bytes ({len(encoded.encode('utf-8'))})")

    print(
        json.dumps(
            {
                "enrollment": enrollment,
                "enrollmentJson": encoded,
                "serverPin": server_pin,
                "proofPin": proof_pin,
                "certFingerprint": leaf_fp,
                "subjectRef": subject,
                "expiresAt": expires_at,
            },
            separators=(",", ":"),
        )
    )
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        raise SystemExit(1)
PY_WORKER

if [[ -n "$LOCAL_ETC_DIR" ]]; then
  RESULT_JSON="$(printf '%s' "$REQUEST_JSON" | python3 -B -c "$REMOTE_WORKER")"
else
  WORKER_B64="$(printf '%s' "$REMOTE_WORKER" | python3 -B -c 'import base64,sys; print(base64.b64encode(sys.stdin.buffer.read()).decode("ascii"))')"
  SUDO_PREFIX=""
  if [[ "$USE_SUDO" -eq 1 ]]; then
    SUDO_PREFIX="sudo "
  fi
  REMOTE_CMD="${SUDO_PREFIX}python3 -B -c \"import base64; exec(base64.b64decode('${WORKER_B64}').decode('utf-8'))\""
  if [[ -n "$GCLOUD_VM" ]]; then
    RESULT_JSON="$(printf '%s' "$REQUEST_JSON" | gcloud compute ssh "$GCLOUD_VM" --zone "$GCLOUD_ZONE" --project "$GCLOUD_PROJECT" --quiet -- "$REMOTE_CMD")"
  else
    read -r -a SSH_PARTS <<< "$SSH_CMD"
    RESULT_JSON="$(printf '%s' "$REQUEST_JSON" | "${SSH_PARTS[@]}" "$REMOTE_CMD")"
  fi
fi

read -r -d '' OUT_SCRIPT <<'PY_OUT' || true
from __future__ import annotations

import json
import os
import sys
from pathlib import Path

out_dir = Path(sys.argv[1])
result = json.load(sys.stdin)

out_dir.mkdir(parents=True, exist_ok=True)
os.chmod(out_dir, 0o700)


def write_secret_file(path: Path, content: str) -> None:
    fd = os.open(str(path), os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as fh:
        fh.write(content)


write_secret_file(out_dir / "enrollment.json", result["enrollmentJson"] + "\n")
write_secret_file(out_dir / "server-pin.txt", result["serverPin"] + "\n")
if result.get("proofPin"):
    write_secret_file(out_dir / "proof-pin.txt", result["proofPin"] + "\n")

summary = {
    "role": result["enrollment"]["scope"]["role"],
    "endpoint": result["enrollment"]["endpoint"],
    "tenantRef": result["enrollment"]["scope"]["tenantRef"],
    "branchRef": result["enrollment"]["scope"]["branchRef"],
    "subjectRef": result["subjectRef"],
    "expiresAt": result["expiresAt"],
    "certFingerprint": result["certFingerprint"],
    "serverPin": result["serverPin"],
    "proofPin": result.get("proofPin", ""),
}
write_secret_file(out_dir / "summary.json", json.dumps(summary, indent=2) + "\n")
print(json.dumps(summary, indent=2))
PY_OUT

printf '%s' "$RESULT_JSON" | python3 -B -c "$OUT_SCRIPT" "$OUT_DIR"
