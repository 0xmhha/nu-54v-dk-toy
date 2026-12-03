-- NU-54V-DK Supabase Free Tier Preflight, PostgREST Lockdown & Least-Privilege Login Role Bootstrap
-- Safe & idempotent: can be executed BEFORE migrations (for schema public preflight)
-- and AGAIN AFTER migrations (for public.* legacy table RLS lockdown & capability grants).
--
-- SECURITY INVARIANTS:
-- - NEVER embed real passwords in SQL files committed to git.
-- - Login roles are created with LOGIN (no hardcoded password); set strong unique passwords
--   out-of-band via `psql` (`\password nu54_p05_app`) or Supabase SQL Editor before runtime use.

-- ============================================================================
-- 1. Preflight: Revoke PUBLIC CREATE on schema public (required by migrate.py)
-- ============================================================================
REVOKE CREATE ON SCHEMA public FROM PUBLIC;

-- ============================================================================
-- 2. PostgREST Lockdown on the 6 legacy public.* tables created by
--    p05/001_backoffice.sql and p07/001_receipts.sql
-- ============================================================================
DO $lockdown$
DECLARE
    tbl text;
    seq text;
    legacy_tables text[] := ARRAY[
        'merchants',
        'rentals',
        'attestations',
        'audit_log',
        'receipts',
        'cursor'
    ];
    legacy_seqs text[] := ARRAY[
        'attestations_id_seq',
        'audit_log_id_seq'
    ];
BEGIN
    FOREACH tbl IN ARRAY legacy_tables LOOP
        IF to_regclass('public.' || tbl) IS NOT NULL THEN
            EXECUTE format('REVOKE ALL ON TABLE public.%I FROM PUBLIC', tbl);
            IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'anon') THEN
                EXECUTE format('REVOKE ALL ON TABLE public.%I FROM anon', tbl);
            END IF;
            IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'authenticated') THEN
                EXECUTE format('REVOKE ALL ON TABLE public.%I FROM authenticated', tbl);
            END IF;
            -- With RLS enabled and zero permissive policies, PostgREST anon/authenticated see 0 rows
            -- even if future grants are accidentally added.
            EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', tbl);
        END IF;
    END LOOP;

    FOREACH seq IN ARRAY legacy_seqs LOOP
        IF to_regclass('public.' || seq) IS NOT NULL THEN
            EXECUTE format('REVOKE ALL ON SEQUENCE public.%I FROM PUBLIC', seq);
            IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'anon') THEN
                EXECUTE format('REVOKE ALL ON SEQUENCE public.%I FROM anon', seq);
            END IF;
            IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'authenticated') THEN
                EXECUTE format('REVOKE ALL ON SEQUENCE public.%I FROM authenticated', seq);
            END IF;
        END IF;
    END LOOP;
END
$lockdown$;

-- ============================================================================
-- 3. Least-Privilege Login Role Bootstrap (7 isolated service login roles)
--    Capability NOLOGIN roles are created by owner migrations; we grant strictly
--    disjoint capability sets matching each Go service's startup assertions.
-- ============================================================================
DO $login_roles$
DECLARE
    r text;
    login_roles text[] := ARRAY[
        'nu54_p05_app',
        'nu54_p07_ingest_app',
        'nu54_p07_public_app',
        'nu54_p09_app',
        'nu54_p03_app',
        'nu54_p08_keeper_app',
        'nu54_p08_inspector_app'
    ];
BEGIN
    FOREACH r IN ARRAY login_roles LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = r) THEN
            EXECUTE format(
                'CREATE ROLE %I LOGIN INHERIT NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION',
                r
            );
        END IF;
    END LOOP;

    -- P05 opsd (commerce + exchange + support; MUST NOT have payout_worker, staff, or rental_authority_read)
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'nu54_p05_commerce') THEN
        GRANT nu54_p05_commerce TO nu54_p05_app;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'nu54_p05_exchange') THEN
        GRANT nu54_p05_exchange TO nu54_p05_app;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'nu54_p05_support') THEN
        GRANT nu54_p05_support TO nu54_p05_app;
    END IF;

    -- P07 indexer ingest (MUST NOT have nu54_p07_switch or nu54_p07_legacy)
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'nu54_p07_ingest') THEN
        GRANT nu54_p07_ingest TO nu54_p07_ingest_app;
    END IF;

    -- P07 public explorer (MUST ONLY have nu54_p07_public; public.go forbids all 7 other p07 roles)
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'nu54_p07_public') THEN
        GRANT nu54_p07_public TO nu54_p07_public_app;
    END IF;

    -- P09 recordsd private travel (MUST NOT have nu54_p09_public or nu54_p09_publisher)
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'nu54_p09_private_user') THEN
        GRANT nu54_p09_private_user TO nu54_p09_app;
    END IF;

    -- P03 Cloud MPC Wallet
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'nu54_p03_service') THEN
        GRANT nu54_p03_service TO nu54_p03_app;
    END IF;

    -- P08 Market Services (strictly separate keeper vs inspector; inspection.go forbids keeper on inspector)
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'nu54_p08_keeper') THEN
        GRANT nu54_p08_keeper TO nu54_p08_keeper_app;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'nu54_p08_inspector') THEN
        GRANT nu54_p08_inspector TO nu54_p08_inspector_app;
    END IF;
END
$login_roles$;

-- ============================================================================
-- 4. Password Assignment Template (RUN MANUALLY — NEVER COMMIT REAL PASSWORDS)
-- ============================================================================
-- Option A (Interactive in psql — recommended, never leaves shell history):
--   \password nu54_p05_app
--   \password nu54_p07_ingest_app
--   \password nu54_p07_public_app
--   \password nu54_p09_app
--   \password nu54_p03_app
--   \password nu54_p08_keeper_app
--   \password nu54_p08_inspector_app
--
-- Option B (In Supabase Dashboard -> SQL Editor, replace placeholders before running):
--   ALTER ROLE nu54_p05_app           WITH PASSWORD 'REPLACE_WITH_STRONG_P05_PASSWORD';
--   ALTER ROLE nu54_p07_ingest_app    WITH PASSWORD 'REPLACE_WITH_STRONG_P07_INGEST_PASSWORD';
--   ALTER ROLE nu54_p07_public_app    WITH PASSWORD 'REPLACE_WITH_STRONG_P07_PUBLIC_PASSWORD';
--   ALTER ROLE nu54_p09_app           WITH PASSWORD 'REPLACE_WITH_STRONG_P09_PASSWORD';
--   ALTER ROLE nu54_p03_app           WITH PASSWORD 'REPLACE_WITH_STRONG_P03_PASSWORD';
--   ALTER ROLE nu54_p08_keeper_app    WITH PASSWORD 'REPLACE_WITH_STRONG_P08_KEEPER_PASSWORD';
--   ALTER ROLE nu54_p08_inspector_app WITH PASSWORD 'REPLACE_WITH_STRONG_P08_INSPECTOR_PASSWORD';

-- ============================================================================
-- 5. Fail-Closed Schema Boundary Lockdown for PostgREST Roles (anon, authenticated)
-- ============================================================================
DO $public_default_lockdown$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'anon')
       AND EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'authenticated') THEN
        EXECUTE 'REVOKE ALL ON ALL TABLES IN SCHEMA public FROM anon, authenticated';
        IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'postgres') THEN
            EXECUTE 'ALTER DEFAULT PRIVILEGES FOR ROLE postgres IN SCHEMA public REVOKE ALL ON TABLES FROM anon, authenticated';
        END IF;
        EXECUTE 'ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM anon, authenticated';
    ELSE
        IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'anon') THEN
            EXECUTE 'REVOKE ALL ON ALL TABLES IN SCHEMA public FROM anon';
            IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'postgres') THEN
                EXECUTE 'ALTER DEFAULT PRIVILEGES FOR ROLE postgres IN SCHEMA public REVOKE ALL ON TABLES FROM anon';
            END IF;
            EXECUTE 'ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM anon';
        END IF;
        IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'authenticated') THEN
            EXECUTE 'REVOKE ALL ON ALL TABLES IN SCHEMA public FROM authenticated';
            IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'postgres') THEN
                EXECUTE 'ALTER DEFAULT PRIVILEGES FOR ROLE postgres IN SCHEMA public REVOKE ALL ON TABLES FROM authenticated';
            END IF;
            EXECUTE 'ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM authenticated';
        END IF;
    END IF;
END
$public_default_lockdown$;
