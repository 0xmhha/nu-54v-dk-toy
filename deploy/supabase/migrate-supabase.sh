#!/usr/bin/env bash
set -euo pipefail

# NU-54V-DK Supabase Free Tier Safe Migration Runner
# - Uses Supavisor Session Mode Pooler (:5432) via PGSERVICEFILE + PGPASSFILE (0600)
# - NEVER accepts or embeds DB passwords in URLs or command-line args (compliant with migrate.py)
# - Applies preflight (REVOKE CREATE ON SCHEMA public), runs p03/p05/p07/p08/p09/p10 migrations,
#   then locks down legacy public.* tables against PostgREST anon/authenticated & grants login roles.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
PREFLIGHT_SQL="${SCRIPT_DIR}/00-preflight-and-lockdown.sql"
MIGRATE_PY="${REPO_ROOT}/products/p10-platform/database/migrate.py"

export PGSERVICEFILE="${PGSERVICEFILE:-$HOME/.pg_service.conf}"
export PGPASSFILE="${PGPASSFILE:-$HOME/.pgpass}"
NU54_PG_SERVICE="${NU54_PG_SERVICE:-nu54-supabase-migrator}"
SERVICE_DSN="service=${NU54_PG_SERVICE}"

OWNERS=(p03 p05 p07 p08 p09 p10)

usage() {
  cat <<EOF
Usage: $(basename "$0") [--owners "p03 p05 p07 p08 p09 p10"] [--service nu54-supabase-migrator]

Environment:
  PGSERVICEFILE   Path to pg_service.conf (default: \$HOME/.pg_service.conf)
  PGPASSFILE      Path to .pgpass with chmod 0600 (default: \$HOME/.pgpass)
  NU54_PG_SERVICE Service stanza name in PGSERVICEFILE (default: nu54-supabase-migrator)
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --owners)
      shift
      IFS=' ' read -r -a OWNERS <<< "${1:-}"
      ;;
    --service)
      shift
      NU54_PG_SERVICE="${1:-}"
      SERVICE_DSN="service=${NU54_PG_SERVICE}"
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
  shift
done

for cmd in psql python3; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "ERROR: required command not found: $cmd" >&2
    exit 1
  fi
done

if [[ ! -f "$PGSERVICEFILE" || ! -r "$PGSERVICEFILE" ]]; then
  echo "ERROR: PGSERVICEFILE missing or unreadable: $PGSERVICEFILE" >&2
  echo "Hint: cp deploy/supabase/pg_service.conf.example \"$PGSERVICEFILE\" and fill <REGION>/<PROJECT_REF>" >&2
  exit 1
fi

if ! grep -q "^\[${NU54_PG_SERVICE}\]" "$PGSERVICEFILE"; then
  echo "ERROR: service stanza [${NU54_PG_SERVICE}] not found in $PGSERVICEFILE" >&2
  exit 1
fi

if [[ ! -f "$PGPASSFILE" || ! -r "$PGPASSFILE" ]]; then
  echo "ERROR: PGPASSFILE missing or unreadable: $PGPASSFILE" >&2
  echo "Hint: cp deploy/supabase/pgpass.example \"$PGPASSFILE\" && chmod 0600 \"$PGPASSFILE\"" >&2
  exit 1
fi

# Verify PGPASSFILE permissions are strictly 0600 (libpq ignores world/group-readable passfiles)
if stat -f '%Lp' "$PGPASSFILE" >/dev/null 2>&1; then
  PGPASS_PERM="$(stat -f '%Lp' "$PGPASSFILE")"
else
  PGPASS_PERM="$(stat -c '%a' "$PGPASSFILE")"
fi
if [[ "$PGPASS_PERM" != "600" ]]; then
  echo "ERROR: PGPASSFILE ($PGPASSFILE) permissions are $PGPASS_PERM; MUST be 600 (run: chmod 0600 \"$PGPASSFILE\")" >&2
  exit 1
fi

if [[ ! -f "$PREFLIGHT_SQL" ]]; then
  echo "ERROR: missing SQL file: $PREFLIGHT_SQL" >&2
  exit 1
fi

if [[ ! -f "$MIGRATE_PY" ]]; then
  echo "ERROR: missing migration runner: $MIGRATE_PY" >&2
  exit 1
fi

echo "==> [1/4] Verifying Supabase Session Pooler connectivity (${SERVICE_DSN})..."
psql -X -q -w --dbname "$SERVICE_DSN" -v ON_ERROR_STOP=1 -c "SELECT current_user, version();" >/dev/null

echo "==> [2/4] Applying preflight (REVOKE CREATE ON SCHEMA public FROM PUBLIC)..."
psql -X -q -w --dbname "$SERVICE_DSN" -v ON_ERROR_STOP=1 -f "$PREFLIGHT_SQL"

echo "==> [3/4] Running migrations via migrate.py for: ${OWNERS[*]}..."
for owner in "${OWNERS[@]}"; do
  case "$owner" in
    p03) env_var="P03_MIGRATION_DATABASE_URL" ;;
    p05) env_var="P05_MIGRATION_DATABASE_URL" ;;
    p07) env_var="P07_MIGRATION_DATABASE_URL" ;;
    p08) env_var="P08_MIGRATION_DATABASE_URL" ;;
    p09) env_var="P09_MIGRATION_DATABASE_URL" ;;
    p10) env_var="P10_MIGRATION_DATABASE_URL" ;;
    *)
      echo "ERROR: unsupported migration owner: $owner" >&2
      exit 1
      ;;
  esac
  echo "  -> migrating ${owner} (${env_var}=${SERVICE_DSN})"
  env "${env_var}=${SERVICE_DSN}" python3 "$MIGRATE_PY" "$owner"
done

echo "==> [4/4] Applying PostgREST RLS lockdown on legacy public.* tables & capability grants..."
psql -X -q -w --dbname "$SERVICE_DSN" -v ON_ERROR_STOP=1 -f "$PREFLIGHT_SQL"

echo "==> Verifying public schema ACL and PostgREST anon/authenticated exposure..."
psql -X -t -A -w --dbname "$SERVICE_DSN" -v ON_ERROR_STOP=1 <<'SQL'
SELECT format(
  'public_create_revoked=%s | legacy_rls_enabled=%s/6 | anon_privs=%s',
  NOT EXISTS (
    SELECT 1 FROM pg_namespace n
    CROSS JOIN LATERAL aclexplode(n.nspacl) p
    WHERE n.nspname = 'public' AND p.grantee = 0 AND p.privilege_type = 'CREATE'
  ),
  (
    SELECT count(*) FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'public'
      AND c.relname IN ('merchants','rentals','attestations','audit_log','receipts','cursor')
      AND c.relrowsecurity
  ),
  (
    SELECT count(*) FROM information_schema.role_table_grants
    WHERE grantee IN ('anon', 'authenticated')
      AND table_schema = 'public'
      AND table_name IN ('merchants','rentals','attestations','audit_log','receipts','cursor')
  )
);
SQL

echo "DONE: Supabase preflight, migrations (${OWNERS[*]}), and PostgREST lockdown complete."
