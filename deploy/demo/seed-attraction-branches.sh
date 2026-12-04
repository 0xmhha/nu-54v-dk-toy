#!/usr/bin/env bash
set -euo pipefail

# Seeds the eight demo tourist-attraction branches into a production-mode opsd commerce server
# (database nu54_commerce, mTLS) so that they can take real bookings.
#
# Per branch it writes, idempotently (ON CONFLICT DO NOTHING):
#   ledger.branch, ledger.operator_branch_label, ledger.branch_store_page (published),
#   ledger.issuance_profile (copied from --template-branch), ledger.travel_slot (N days x 3 slots/day)
# and merges one payment profile per branch into profiles.json (copied from the template branch's entry;
# existing entries are never overwritten; a backup is kept; owner and mode are preserved).
# nu54-opsd-commerce is restarted only when profiles.json changed.
# Order: profiles.json merge (+ restart) first, SQL only after that succeeded. If the restart fails the
# backup is restored and the script exits non-zero before any SQL runs; a rerun converges.
#
# With --merchant-id the attraction branches move to their own OrderEscrow merchant: each profiles.json
# entry (new or already seeded) gets that merchantId with keyVersion and beneficiaryVersion 1, and the
# branch's issuance_profile.authorized_digest is recomputed exactly as Go Profile.Digest() does
# (products/p05-operations-backoffice/internal/commerce/store.go). The digest covers the quote commitment key,
# so it is computed on the host (which holds the key file) and returned to this script; the key never leaves it.
# Every run also upserts ledger.travel_escrow_branch (escrow "pay now" window), which needs migration 135.
#
# IDs, labels and prices match products/p05-operations-backoffice/cmd/opsd/devmode_attractions.go.
# Nothing is applied without a target host; --dry-run prints the SQL and the merge plan only.

usage() {
  cat <<USAGE
Usage: $(basename "$0") --tenant <UUID> --asset <0xADDR> --template-branch <UUID> (--dry-run | --gcloud-vm <VM> --gcloud-zone <ZONE> --gcloud-project <PROJECT>) [options]

Required:
  --tenant <UUID>            Tenant the attraction branches are attached to (existing or new)
  --asset <0xADDR>           Won token address; booking terms are priced in this token
  --template-branch <UUID>   Branch already enrolled on the server (issuance profile + profiles.json entry).
                             Its merchant profile is reused for the new branches; its asset must equal --asset.

Options:
  --chain-id <N>             Chain id (default 8283, the only one the ledger accepts)
  --decimals <N>             Token decimals; one won = 10^N base units (default 2, as in dev mode)
  --days <N>                 Days of slots to create (default 7, 1-60)
  --merchant-id <0x+64 hex>  OrderEscrow merchant shared by all attraction branches (non-zero). Rewrites the
                             profiles.json entries (merchantId, keyVersion=1, beneficiaryVersion=1) and the
                             issuance digests; needs --commitment-key-file when applying
  --commitment-key-file <P>  Path ON THE HOST of the quote commitment key file (the opsd
                             P05_QUOTE_COMMITMENT_KEY_FILE); read there to compute the digests
  --max-lead-days <N>        Escrow max lead time written to ledger.travel_escrow_branch (default 7, 1-60)
  --check-delivery-window    Read-only: refuse unless the merchant is active on the escrow and its deliveryWindow
                             is at least max-lead-days*86400 + 86400. Needs --merchant-id, --rpc-url, --escrow.
                             Runs "cast call" on the host (never sends a transaction, never needs a key)
  --rpc-url <URL>            JSON-RPC endpoint for the check
  --escrow <0xADDR>          OrderEscrow address for the check
  --remote-cast <PATH>       cast executable on the host (default: cast on the host PATH)
  --start-date <YYYY-MM-DD>  First slot day, Asia/Seoul (default: today)
  --dry-run                  Render SQL and the profiles.json merge plan to stdout; make no remote call
  --gcloud-vm <VM>           GCE VM name (requires --gcloud-zone and --gcloud-project)
  --gcloud-zone <ZONE>
  --gcloud-project <PROJECT>
  --remote-etc-dir <DIR>     Remote opsd-commerce config dir (default: /etc/opsd-commerce)
  --sudo                     Run the remote commands under sudo

Order when applying: 1) merge profiles.json and restart nu54-opsd-commerce only if it changed (backup restored
on restart failure), 2) apply the SQL. The SQL never runs after a failed merge or restart; rerun to converge.
  -h, --help
USAGE
}

TENANT=""; ASSET=""; TEMPLATE=""; CHAIN_ID="8283"; DECIMALS="2"; DAYS="7"; START_DATE=""
MERCHANT_ID=""; COMMITMENT_KEY_FILE=""; MAX_LEAD_DAYS="7"; CHECK_WINDOW=0; RPC_URL=""; ESCROW=""; REMOTE_CAST="cast"
DRY_RUN=0; GCLOUD_VM=""; GCLOUD_ZONE=""; GCLOUD_PROJECT=""; REMOTE_ETC_DIR="/etc/opsd-commerce"; USE_SUDO=0

require_value() {
  if [[ $# -lt 2 || -z "${2:-}" ]]; then
    echo "ERROR: $1 requires a value" >&2; usage >&2; exit 1
  fi
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --tenant) require_value "$1" "${2:-}"; TENANT="$2"; shift 2 ;;
    --asset) require_value "$1" "${2:-}"; ASSET="$2"; shift 2 ;;
    --template-branch) require_value "$1" "${2:-}"; TEMPLATE="$2"; shift 2 ;;
    --chain-id) require_value "$1" "${2:-}"; CHAIN_ID="$2"; shift 2 ;;
    --decimals) require_value "$1" "${2:-}"; DECIMALS="$2"; shift 2 ;;
    --days) require_value "$1" "${2:-}"; DAYS="$2"; shift 2 ;;
    --start-date) require_value "$1" "${2:-}"; START_DATE="$2"; shift 2 ;;
    --merchant-id) require_value "$1" "${2:-}"; MERCHANT_ID="$2"; shift 2 ;;
    --commitment-key-file) require_value "$1" "${2:-}"; COMMITMENT_KEY_FILE="$2"; shift 2 ;;
    --max-lead-days) require_value "$1" "${2:-}"; MAX_LEAD_DAYS="$2"; shift 2 ;;
    --check-delivery-window) CHECK_WINDOW=1; shift ;;
    --rpc-url) require_value "$1" "${2:-}"; RPC_URL="$2"; shift 2 ;;
    --escrow) require_value "$1" "${2:-}"; ESCROW="$2"; shift 2 ;;
    --remote-cast) require_value "$1" "${2:-}"; REMOTE_CAST="$2"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    --gcloud-vm) require_value "$1" "${2:-}"; GCLOUD_VM="$2"; shift 2 ;;
    --gcloud-zone) require_value "$1" "${2:-}"; GCLOUD_ZONE="$2"; shift 2 ;;
    --gcloud-project) require_value "$1" "${2:-}"; GCLOUD_PROJECT="$2"; shift 2 ;;
    --remote-etc-dir) require_value "$1" "${2:-}"; REMOTE_ETC_DIR="$2"; shift 2 ;;
    --sudo) USE_SUDO=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "ERROR: unknown argument: $1" >&2; usage >&2; exit 1 ;;
  esac
done

command -v python3 >/dev/null 2>&1 || { echo "ERROR: python3 is required" >&2; exit 1; }

for pair in "tenant:$TENANT" "asset:$ASSET" "template-branch:$TEMPLATE"; do
  [[ -n "${pair#*:}" ]] || { echo "ERROR: --${pair%%:*} is required" >&2; exit 1; }
done

if [[ -n "$GCLOUD_VM" || -n "$GCLOUD_ZONE" || -n "$GCLOUD_PROJECT" ]]; then
  [[ "$GCLOUD_VM" =~ ^[a-z]([a-z0-9-]{0,61}[a-z0-9])?$ ]] || { echo "ERROR: invalid --gcloud-vm" >&2; exit 1; }
  [[ "$GCLOUD_ZONE" =~ ^[a-z]([a-z0-9-]{0,61}[a-z0-9])?$ ]] || { echo "ERROR: invalid --gcloud-zone" >&2; exit 1; }
  [[ "$GCLOUD_PROJECT" =~ ^[a-z][a-z0-9-]{4,28}[a-z0-9]$ ]] || { echo "ERROR: invalid --gcloud-project" >&2; exit 1; }
fi
if [[ ! "$REMOTE_ETC_DIR" =~ ^/[A-Za-z0-9._/-]*$ ]]; then
  echo "ERROR: --remote-etc-dir must be an absolute path of safe characters" >&2; exit 1
fi

if [[ -n "$COMMITMENT_KEY_FILE" && ! "$COMMITMENT_KEY_FILE" =~ ^/[A-Za-z0-9._/-]*$ ]]; then
  echo "ERROR: --commitment-key-file must be an absolute path of safe characters" >&2; exit 1
fi
if [[ "$CHECK_WINDOW" -eq 1 ]]; then
  [[ -n "$MERCHANT_ID" ]] || { echo "ERROR: --check-delivery-window needs --merchant-id" >&2; exit 1; }
  [[ "$RPC_URL" =~ ^https?://[A-Za-z0-9._~:/?\&=%@+-]+$ ]] || { echo "ERROR: --check-delivery-window needs a valid --rpc-url" >&2; exit 1; }
  [[ "$ESCROW" =~ ^0x[0-9a-fA-F]{40}$ ]] || { echo "ERROR: --check-delivery-window needs a valid --escrow address" >&2; exit 1; }
  [[ "$REMOTE_CAST" == "cast" || "$REMOTE_CAST" =~ ^/[A-Za-z0-9._/-]+$ ]] || { echo "ERROR: --remote-cast must be cast or an absolute path" >&2; exit 1; }
fi

if [[ "$DRY_RUN" -eq 0 ]]; then
  if [[ -n "$MERCHANT_ID" && -z "$COMMITMENT_KEY_FILE" ]]; then
    echo "ERROR: applying --merchant-id needs --commitment-key-file (the digest covers the commitment key)" >&2
    exit 1
  fi
  if [[ -z "$GCLOUD_VM" || -z "$GCLOUD_ZONE" || -z "$GCLOUD_PROJECT" ]]; then
    echo "ERROR: applying needs --gcloud-vm, --gcloud-zone and --gcloud-project (or use --dry-run)" >&2
    exit 1
  fi
fi

read -r -d '' PLAN_SCRIPT <<'PY_PLAN' || true
from __future__ import annotations

import datetime as dt
import hashlib
import json
import re
import sys

UUID_RE = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
ADDR_RE = re.compile(r"^0x[0-9a-fA-F]{40}$")
MERCHANT_RE = re.compile(r"0x[0-9a-fA-F]{64}")
DIGEST_RE = re.compile(r"[0-9a-f]{64}")
PROFILE_VERSION = 1                        # keyVersion and beneficiaryVersion of a freshly configured merchant
SECONDS_PER_DAY = 86400
MIN_LEAD_SECONDS, MAX_LEAD_SECONDS = 3600, 5184000  # CHECK on ledger.travel_escrow_branch (migration 135)
MERCHANT_FIELDS = 7                        # merchants(bytes32) return values, in order: signer, beneficiary,
                                           # keyVersion, beneficiaryVersion, confirmWindow, deliveryWindow, active
KST = dt.timezone(dt.timedelta(hours=9))  # Asia/Seoul has no DST
SLOT_HOURS = (10, 12, 14)                  # three slots a day, two hours apart, as in dev mode
CAPACITY = 20
CUTOFF_SECONDS = 2 * 60 * 60
GUIDED_TOUR_WON = 10000                    # devGuidedTourKRW: price at free-entry sites
DEPOSIT_REFUND_BPS = 10000                 # escrow cancellation refunds the whole deposit
BALANCE_REFUND_BPS = 10000
CANCELLATION_TERMS = "free_until_2h_before"
NO_SHOW_TERMS = "full_deposit_forfeit"
STORE_KIND = "attraction"
SEED_ACTOR = "a7000000-0000-4000-8000-0000000000ff"  # changed_by of the store pages written here
BRANCH_PREFIX = "a7000000-0000-4000-8000-00000000000"

# (label, ticket won); 0 means free entry. Same rows, order and numbering as devAttractions.
ATTRACTIONS = [
    ("Gyeongbokgung Palace", 3000),
    ("N Seoul Tower Observatory", 21000),
    ("Seongsu Craft Atelier", 12000),
    ("Haeundae Beach & Coastal Walk", 0),
    ("Gamcheon Culture Village", 3000),
    ("Seongsan Ilchulbong Sunrise Peak", 5000),
    ("Bulguksa Temple Heritage Site", 0),
    ("Donggung Palace & Wolji Pond", 3000),
]


def fail(message: str) -> None:
    print(f"ERROR: {message}", file=sys.stderr)
    raise SystemExit(1)


def q(text: str) -> str:
    return "'" + text.replace("'", "''") + "'"


def slot_id(branch: str, day: str, index: int) -> str:
    raw = bytearray(hashlib.sha256(f"nu54-demo-attraction-slot:{branch}:{day}:{index}".encode()).digest())
    raw[6] = raw[6] & 0x0F | 0x40
    raw[8] = raw[8] & 0x3F | 0x80
    h = raw[:16].hex()
    return f"{h[0:8]}-{h[8:12]}-{h[12:16]}-{h[16:20]}-{h[20:32]}"


def terms(won: int, unit: int) -> tuple[int, int]:
    deposit = max(won // 2, 1)
    return deposit * unit, (won - deposit) * unit


def escrow_sql(count: int, with_merchant: bool) -> list[str]:
    """SQL for the escrow merchant and the pay-now window. Values arrive as psql variables (-v), never inline."""
    out = [
        "DO $escrow$ BEGIN",
        "  IF to_regclass('ledger.travel_escrow_branch') IS NULL THEN",
        "    RAISE EXCEPTION 'apply migration 135 first';",
        "  END IF;",
        "END $escrow$;",
    ]
    if with_merchant:
        # authorized_digest covers the merchant id and both versions, so a changed digest bumps the version.
        for n in range(1, count + 1):
            out.append(
                "UPDATE ledger.issuance_profile SET authorized_digest = decode(:'d%d','hex'), version = version + 1 "
                "WHERE branch_id = :'b%d'::uuid AND authorized_digest IS DISTINCT FROM decode(:'d%d','hex');" % (n, n, n)
            )
    rows = ",\n  ".join(f"(:'b{n}'::uuid,:lead)" for n in range(1, count + 1))
    out.append(
        "INSERT INTO ledger.travel_escrow_branch(branch_id,max_lead_seconds) VALUES\n  " + rows +
        "\nON CONFLICT (branch_id) DO UPDATE SET max_lead_seconds = EXCLUDED.max_lead_seconds "
        "WHERE ledger.travel_escrow_branch.max_lead_seconds IS DISTINCT FROM EXCLUDED.max_lead_seconds;"
    )
    return out


def psql_vars(branches: list[str], lead_seconds: int, merchant: str, digests_json: str) -> list[str]:
    """name=value lines for psql -v. Digests are placeholders until the host has computed them."""
    lines = [f"lead={lead_seconds}"] + [f"b{n}={b}" for n, b in enumerate(branches, 1)]
    if not merchant:
        return lines
    digests = json.loads(digests_json) if digests_json else None
    for n, branch in enumerate(branches, 1):
        if digests is None:
            lines.append(f"d{n}=<digest computed on the host>")
            continue
        digest = digests.get(branch, "") if isinstance(digests, dict) else ""
        if not isinstance(digest, str) or not DIGEST_RE.fullmatch(digest):
            fail(f"the host returned no valid digest for {branch}; SQL not applied")
        lines.append(f"d{n}={digest}")
    return lines


def merchant_plan(branches: list[str], merchant: str, lead_seconds: int) -> list[str]:
    lines = []
    for branch in branches:
        if merchant:
            lines.append(f"{branch}: merchantId 0x{merchant}, keyVersion {PROFILE_VERSION}, beneficiaryVersion {PROFILE_VERSION}, "
                         "issuance digest = <computed on the host: sha256 over the enrolled profile and the commitment key>")
        lines.append(f"{branch}: travel_escrow_branch max_lead_seconds {lead_seconds}")
    return lines


def parse_merchant(raw: str) -> str:
    """Return the bare lowercase hex merchant id (profiles.json form), or "" when none was given."""
    if not raw:
        return ""
    if not MERCHANT_RE.fullmatch(raw) or int(raw[2:], 16) == 0:
        fail("--merchant-id must be 0x followed by 64 hex digits and must not be zero")
    return raw[2:].lower()


def parse_lead_days(raw: str) -> int:
    if not re.fullmatch(r"[0-9]{1,2}", raw) or not 1 <= int(raw) <= 60:
        fail("--max-lead-days must be 1..60")
    lead = int(raw) * SECONDS_PER_DAY
    if not MIN_LEAD_SECONDS <= lead <= MAX_LEAD_SECONDS:
        fail("--max-lead-days is outside the range the ledger accepts")
    return lead


def check_delivery_window(cast_output: str, lead_seconds: int) -> str:
    """Judge `cast call merchants(bytes32)(...)` output; return an ok message or exit with a refusal."""
    rows = [line.split()[0] for line in cast_output.splitlines() if line.strip()]
    if len(rows) != MERCHANT_FIELDS:
        fail(f"unexpected cast output: expected {MERCHANT_FIELDS} values, got {len(rows)}")
    if rows[6] not in ("true", "false") or not rows[5].isdigit():
        fail("unexpected cast output: cannot read deliveryWindow and active")
    window, need = int(rows[5]), lead_seconds + SECONDS_PER_DAY
    if rows[6] != "true":
        fail("merchant is not active on the escrow; refusing")
    if window < need:
        fail(f"merchant deliveryWindow {window}s is below the required {need}s (max lead + 1 day); refusing")
    return f"delivery window ok: {window}s >= {need}s, merchant active"


def main() -> None:
    tenant, asset, template, chain, decimals, days, start, merchant_raw, lead_days, mode = sys.argv[1:11]
    extra = sys.argv[11] if len(sys.argv) > 11 else ""
    if mode == "window":
        print(check_delivery_window(sys.stdin.read(), parse_lead_days(lead_days)))
        return
    merchant = parse_merchant(merchant_raw)
    lead_seconds = parse_lead_days(lead_days)
    if DEPOSIT_REFUND_BPS != 10000:
        fail("slot deposit_refund_bps must stay 10000")
    tenant, template = tenant.lower(), template.lower()
    if not UUID_RE.fullmatch(tenant) or not UUID_RE.fullmatch(template):
        fail("--tenant and --template-branch must be lowercase UUIDs")
    if not ADDR_RE.fullmatch(asset):
        fail("--asset must be a 0x-prefixed 20-byte address")
    asset = asset.lower()
    if chain != "8283":
        fail("--chain-id must be 8283 (the only chain the ledger accepts)")
    if not re.fullmatch(r"[0-9]{1,2}", decimals) or not 1 <= int(decimals) <= 18:
        fail("--decimals must be 1..18")
    if not re.fullmatch(r"[0-9]{1,2}", days) or not 1 <= int(days) <= 60:
        fail("--days must be 1..60")
    unit = 10 ** int(decimals)
    try:
        first = dt.date.fromisoformat(start) if start else dt.datetime.now(KST).date()
    except ValueError:
        fail("--start-date must be YYYY-MM-DD")

    branches = [(f"{BRANCH_PREFIX}{n}", label, won) for n, (label, won) in enumerate(ATTRACTIONS, 1)]
    out = [
        "-- Demo attraction branches. Idempotent: re-running adds only what is missing.",
        "BEGIN;",
        "DO $guard$ BEGIN",
        f"  IF NOT EXISTS (SELECT FROM ledger.issuance_profile WHERE branch_id = {q(template)}) THEN",
        "    RAISE EXCEPTION 'template branch has no issuance profile';",
        "  END IF;",
        "END $guard$;",
    ]
    for branch, label, _ in branches:
        out.append(f"INSERT INTO ledger.branch(id,tenant_ref,timezone,close_local) VALUES ({q(branch)},{q(tenant)},'Asia/Seoul','04:00') ON CONFLICT DO NOTHING;")
        out.append(f"INSERT INTO ledger.operator_branch_label(branch_id,label) VALUES ({q(branch)},{q(label)}) ON CONFLICT DO NOTHING;")
        out.append(
            "INSERT INTO ledger.branch_store_page(branch_id,published,listed,kind,intro,address,directions,phone,amenities,parking,closed_note,hours,changed_by,changed_at) "
            f"VALUES ({q(branch)},true,true,{q(STORE_KIND)},'','','','','','','',NULL,{q(SEED_ACTOR)},clock_timestamp()) ON CONFLICT DO NOTHING;"
        )
        out.append(
            "INSERT INTO ledger.issuance_profile(branch_id,version,authorized_digest,quote_lifetime_seconds,enabled) "
            f"SELECT {q(branch)},version,authorized_digest,quote_lifetime_seconds,enabled FROM ledger.issuance_profile WHERE branch_id = {q(template)} ON CONFLICT DO NOTHING;"
        )
    slots = 0
    for branch, _, won in branches:
        payable = won if won > 0 else GUIDED_TOUR_WON
        deposit, balance = terms(payable, unit)
        rows = []
        for offset in range(int(days)):
            day = (first + dt.timedelta(days=offset)).isoformat()
            for index, hour in enumerate(SLOT_HOURS):
                starts = f"{day}T{hour:02d}:00:00+09:00"
                rows.append(
                    f"({q(branch)},{q(slot_id(branch, day, index))},{q(starts)}::timestamptz,{CAPACITY},1,{q(CANCELLATION_TERMS)},{q(asset)},"
                    f"{deposit},{balance},true,{CUTOFF_SECONDS},{DEPOSIT_REFUND_BPS},{BALANCE_REFUND_BPS},1,{q(NO_SHOW_TERMS)},{chain})"
                )
                slots += 1
        out.append(
            "INSERT INTO ledger.travel_slot(branch_id,id,starts_at,capacity,terms_version,cancellation_terms,asset_ref,deposit,balance,enabled,"
            "cancellation_cutoff_seconds,deposit_refund_bps,balance_refund_bps,price_version,no_show_terms,chain_id) VALUES\n  "
            + ",\n  ".join(rows) + "\nON CONFLICT DO NOTHING;"
        )
    out.extend(escrow_sql(len(branches), bool(merchant)))
    out.append("COMMIT;")
    plan: dict[str, object] = {
        "templateBranch": template,
        "asset": asset,
        "chainId": int(chain),
        "branches": [b for b, _, _ in branches],
    }
    if merchant:
        plan.update(merchantId=merchant, keyVersion=PROFILE_VERSION, beneficiaryVersion=PROFILE_VERSION)
    if mode == "sql":
        print("\n".join(out))
    elif mode == "plan":
        print(json.dumps(plan, sort_keys=True))
    elif mode == "vars":
        print("\n".join(psql_vars([b for b, _, _ in branches], lead_seconds, merchant, extra)))
    elif mode == "merchant-plan":
        print("\n".join(merchant_plan([b for b, _, _ in branches], merchant, lead_seconds)))
    else:
        fail("unknown mode")


main()
PY_PLAN

# plan MODE [EXTRA]: every call re-validates all inputs, so a bad value stops the script before any remote call.
plan() { python3 -B -c "$PLAN_SCRIPT" "$TENANT" "$ASSET" "$TEMPLATE" "$CHAIN_ID" "$DECIMALS" "$DAYS" "$START_DATE" "$MERCHANT_ID" "$MAX_LEAD_DAYS" "$1" "${2:-}"; }

SQL_TEXT="$(plan sql)"
PLAN_JSON="$(plan plan)"
CAST_SIG='merchants(bytes32)(address,address,uint64,uint64,uint32,uint32,bool)'

if [[ "$DRY_RUN" -eq 1 ]]; then
  echo "-- === SQL (psql, database nu54_commerce) ==="
  printf '%s\n' "$SQL_TEXT"
  echo "-- === profiles.json merge plan (entries copied from templateBranch; existing entries kept, merchantId/versions updated when given) ==="
  printf '%s\n' "$PLAN_JSON"
  echo "-- === planned merchant and escrow changes per branch ==="
  plan merchant-plan
  echo "-- === psql variables (-v) the SQL above reads ==="
  plan vars
  if [[ "$CHECK_WINDOW" -eq 1 ]]; then
    echo "-- === delivery window check (read-only; run on the host) ==="
    echo "cast call --rpc-url <rpc-url> $ESCROW '$CAST_SIG' 0x<merchant-id>"
  fi
  echo "-- dry-run: nothing applied, no remote call made"
  exit 0
fi

read -r -d '' PROFILE_WORKER <<'PY_WORKER' || true
from __future__ import annotations

import copy
import hashlib
import json
import os
import shutil
import struct
import sys
import tempfile
import time
from pathlib import Path

# Mirrors Go Profile.Digest() (products/p05-operations-backoffice/internal/commerce/store.go).
PROFILE_DOMAIN = b"nu54-p05-profile-v2"
# Must equal EscrowABIHash in products/p05-operations-backoffice/internal/settlement/quote.go: opsd selects
# OrderEscrow for a profile only when its abiSha256 equals it.
ESCROW_ABI_HASH = "59373002ebf06dcdaa3ab586f32b818d6025cd9d026871ec476824769b2f144b"
ADDRESS_FIELDS = ("contract", "asset", "beneficiary", "signer")  # hashing order in Profile.Digest()


def address_bytes(value: object, name: str) -> bytes:
    text = str(value)
    if len(text) != 42 or not text.startswith("0x"):
        raise SystemExit(f"ERROR: profile field {name} is not a 20-byte address")
    try:
        raw = bytes.fromhex(text[2:])
    except ValueError:
        raise SystemExit(f"ERROR: profile field {name} is not a 20-byte address") from None
    if raw == bytes(20):
        raise SystemExit(f"ERROR: profile field {name} is the zero address")
    return raw


def read_commitment_key(path: Path) -> bytes:
    """Read the 32-byte hex quote commitment key the way opsd's keyFile does. The value is never printed."""
    try:
        raw = bytes.fromhex(path.read_text(encoding="utf-8").strip())
    except (OSError, ValueError):
        raise SystemExit(f"ERROR: cannot read a valid commitment key from {path}") from None
    if len(raw) != 32 or raw == bytes(32):
        raise SystemExit(f"ERROR: invalid commitment key in {path}")
    return raw


def profile_digest(entry: dict, commitment_key: bytes) -> str:
    """sha256(domain || chain u64be || contract || asset || beneficiary || signer || merchantId ||
    keyVersion u64be || beneficiaryVersion u64be || sha256(commitmentKey)), as Go Profile.Digest()."""
    merchant = bytes.fromhex(str(entry.get("merchantId", "")))
    if len(merchant) != 32:
        raise SystemExit("ERROR: profile merchantId must be 32 bytes of hex without 0x")
    h = hashlib.sha256()
    h.update(PROFILE_DOMAIN)
    h.update(struct.pack(">Q", int(entry.get("chainId", entry.get("chain", 0)))))
    for name in ADDRESS_FIELDS:
        h.update(address_bytes(entry.get(name), name))
    h.update(merchant)
    h.update(struct.pack(">Q", int(entry.get("keyVersion", 0))))
    h.update(struct.pack(">Q", int(entry.get("beneficiaryVersion", 0))))
    h.update(hashlib.sha256(commitment_key).digest())
    return h.hexdigest()


def main() -> None:
    req = json.loads(sys.stdin.read())
    path = Path(req["etcDir"]) / "profiles.json"
    if not path.is_file():
        raise SystemExit(f"ERROR: {path} not found")
    st = path.stat()
    doc = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(doc, dict):
        raise SystemExit("ERROR: profiles.json must contain a JSON object")
    template = doc.get(req["templateBranch"])
    if template is None:
        raise SystemExit("ERROR: template branch has no profiles.json entry")
    if str(template.get("asset", "")).lower() != req["asset"]:
        raise SystemExit("ERROR: template profile asset differs from --asset; the copied issuance digest would not match")
    chain = int(template.get("chainId", template.get("chain", 0)))
    if chain != req["chainId"]:
        raise SystemExit("ERROR: template profile chain differs from --chain-id")
    merchant = req.get("merchantId", "")
    if merchant:
        if template.get("abiSha256") != ESCROW_ABI_HASH:
            raise SystemExit("ERROR: template profile is not an escrow profile (abiSha256 differs from the OrderEscrow ABI hash); nothing changed")
        for branch in req["branches"]:
            if branch in doc and doc[branch].get("abiSha256") != ESCROW_ABI_HASH:
                raise SystemExit(f"ERROR: existing profile {branch} is not an escrow profile; nothing changed")
    commitment = read_commitment_key(Path(req["commitmentKeyFile"])) if merchant else b""
    added, updated = [], []
    backup = ""
    for branch in req["branches"]:
        if branch not in doc:
            doc[branch] = copy.deepcopy(template)
            added.append(branch)
        if merchant:
            # Only these three fields move; signer, beneficiary, contract and asset stay as enrolled.
            wanted = {"merchantId": merchant, "keyVersion": req["keyVersion"], "beneficiaryVersion": req["beneficiaryVersion"]}
            if any(doc[branch].get(k) != v for k, v in wanted.items()):
                doc[branch].update(wanted)
                if branch not in added:
                    updated.append(branch)
    digests = {b: profile_digest(doc[b], commitment) for b in req["branches"]} if merchant else {}
    if added or updated:
        stamp = time.strftime("%Y%m%d%H%M%S", time.gmtime()) + f"-{time.time_ns() % 1_000_000_000:09d}-{os.getpid()}"
        backup = f"{path.name}.bak-{stamp}"
        shutil.copy2(path, path.with_name(backup))
        fd, tmp = tempfile.mkstemp(dir=str(path.parent), prefix=".profiles.json.")
        try:
            os.chmod(tmp, st.st_mode & 0o777)
            if os.geteuid() == 0:
                os.chown(tmp, st.st_uid, st.st_gid)
            with os.fdopen(fd, "w", encoding="utf-8") as fh:
                json.dump(doc, fh, indent=2)
                fh.write("\n")
                fh.flush()
                os.fsync(fh.fileno())
            os.replace(tmp, path)
        except Exception:
            if os.path.exists(tmp):
                os.unlink(tmp)
            raise
    result = {"changed": bool(added or updated), "added": len(added), "updated": len(updated), "backup": backup, "digests": digests}
    print("NU54_SEED_RESULT " + json.dumps(result))


if __name__ == "__main__":
    main()
PY_WORKER

SUDO_PREFIX=""
[[ "$USE_SUDO" -eq 1 ]] && SUDO_PREFIX="sudo "

remote() {
  gcloud compute ssh "$GCLOUD_VM" --zone "$GCLOUD_ZONE" --project "$GCLOUD_PROJECT" --tunnel-through-iap --quiet -- "$1"
}

fail() { echo "ERROR: $*" >&2; exit 1; }

run_cast() {
  # Read-only call to OrderEscrow.merchants(bytes32) on the host. No transaction, no key.
  remote "timeout 30 ${REMOTE_CAST} call --rpc-url '${RPC_URL}' '${ESCROW}' '${CAST_SIG}' '${MERCHANT_ID}'"
}

# Preflight, read-only, before anything is changed.
if [[ "$CHECK_WINDOW" -eq 1 ]]; then
  echo "Checking the escrow delivery window (read-only) ..." >&2
  CAST_OUT="$(run_cast)" || fail "could not read merchants() from the escrow; nothing was changed"
  printf '%s\n' "$CAST_OUT" | plan window >&2 || fail "delivery window check refused; nothing was changed"
fi

echo "Checking migration 135 ..." >&2
TABLE_RAW="$(remote "sudo -u postgres psql -d nu54_commerce -v ON_ERROR_STOP=1 -tA -c \"SELECT to_regclass('ledger.travel_escrow_branch') IS NOT NULL\"")" \
  || fail "could not query the database; nothing was changed"
printf '%s\n' "$TABLE_RAW" | grep -qx 't' || fail "ledger.travel_escrow_branch is missing: apply migration 135 first; nothing was changed"

echo "Merging profiles.json ..." >&2
WORKER_B64="$(printf '%s' "$PROFILE_WORKER" | python3 -B -c 'import base64,sys; print(base64.b64encode(sys.stdin.buffer.read()).decode("ascii"))')"
REQUEST_JSON="$(python3 -B -c 'import json,sys; p=json.loads(sys.argv[1]); p["etcDir"]=sys.argv[2]; p["commitmentKeyFile"]=sys.argv[3]; print(json.dumps(p))' "$PLAN_JSON" "$REMOTE_ETC_DIR" "$COMMITMENT_KEY_FILE")"
RAW="$(printf '%s' "$REQUEST_JSON" | remote "${SUDO_PREFIX}python3 -B -c \"import base64; exec(base64.b64decode('${WORKER_B64}').decode('utf-8'))\"")" \
  || fail "profiles.json merge failed; nothing else was changed"

# Only the marker line is trusted; ssh banners and other output are ignored, anything unparsable aborts.
CHANGED="$(printf '%s\n' "$RAW" | python3 -B -c '
import json, sys
lines = [l[len("NU54_SEED_RESULT "):] for l in sys.stdin.read().splitlines() if l.startswith("NU54_SEED_RESULT ")]
if len(lines) != 1:
    raise SystemExit(1)
r = json.loads(lines[0])
if not isinstance(r.get("changed"), bool) or not isinstance(r.get("backup"), str):
    raise SystemExit(1)
print(("1 " if r["changed"] else "0 ") + r["backup"])
')" || fail "could not parse the profiles.json merge result; SQL not applied"
FLAG="${CHANGED%% *}"
BACKUP="${CHANGED#* }"
DIGESTS_JSON="$(printf '%s\n' "$RAW" | python3 -B -c '
import json, sys
line = [l[len("NU54_SEED_RESULT "):] for l in sys.stdin.read().splitlines() if l.startswith("NU54_SEED_RESULT ")][0]
print(json.dumps(json.loads(line).get("digests", {})))
')" || fail "could not parse the digests from the host; SQL not applied"

if [[ "$FLAG" == "1" ]]; then
  [[ "$BACKUP" =~ ^profiles\.json\.bak-[0-9A-Za-z_-]+$ ]] || fail "unexpected backup name; SQL not applied"
  echo "profiles.json changed; restarting nu54-opsd-commerce ..." >&2
  if ! remote "${SUDO_PREFIX}systemctl restart nu54-opsd-commerce"; then
    echo "Restart failed; restoring $BACKUP and restarting again ..." >&2
    remote "${SUDO_PREFIX}cp -p -- '${REMOTE_ETC_DIR}/${BACKUP}' '${REMOTE_ETC_DIR}/profiles.json' && ${SUDO_PREFIX}systemctl restart nu54-opsd-commerce && systemctl is-active --quiet nu54-opsd-commerce" \
      || fail "restart failed and the rollback did not bring nu54-opsd-commerce back; check the service by hand. SQL not applied"
    fail "restart failed; profiles.json restored from $BACKUP and the service is active again. SQL not applied"
  fi
  remote "systemctl is-active --quiet nu54-opsd-commerce" || fail "nu54-opsd-commerce is not active after restart; SQL not applied"
else
  echo "profiles.json unchanged; no restart" >&2
fi

echo "Applying SQL ..." >&2
# Values reach psql as -v variables; plan vars emits only validated uuids, hex digests and integers.
PSQL_VARS=""
while IFS= read -r var_line; do
  [[ "$var_line" =~ ^[a-z][a-z0-9]*=[0-9A-Za-z-]+$ ]] || fail "unexpected psql variable; SQL not applied"
  PSQL_VARS+=" -v '${var_line}'"
done <<<"$(plan vars "$DIGESTS_JSON")"
printf '%s\n' "$SQL_TEXT" | remote "sudo -u postgres psql -d nu54_commerce -v ON_ERROR_STOP=1 -q${PSQL_VARS}" >/dev/null \
  || fail "SQL failed (transaction rolled back); rerun to converge"
echo "done" >&2
