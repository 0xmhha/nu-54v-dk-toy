-- 133_rental_redeem_wipe_hardening.sql
-- Phase 1 security & protocol hardening (Contract E: P05-01 + H-05 + H-03):
--   1. Persists single-use 32-byte non-zero wipe_nonce on ledger.rental_return_settlement
--      with partial unique indexes on wipe_nonce and lower(wipe_proof_digest).
--   2. Hardens ledger.upsert_rental_return_settlement (16-arg + 15-arg delegation) with a
--      state-regression lock refusing overwrites of closed or wiped_factory rows.
--   3. Adds O(1) indexed SECURITY DEFINER anti-replay lookups:
--      ledger.has_consumed_rental_wipe and ledger.has_rental_assignment_conflict.
--   4. Updates ledger.exchange_daily_usage to count committed states only
--      ('deposited', 'witnessed', 'won_paid', 'completed') and adds ledger.exchange_active_quotes.
--   5. Adds public read-only travel booking option lookups:
--      ledger.public_travel_options and ledger.public_travel_pickup_options.

-- ============================================================================
-- 1. Persistent Wipe Nonce & Partial Unique Anti-Replay Indexes (P05-01)
-- ============================================================================

ALTER TABLE ledger.rental_return_settlement
    ADD COLUMN wipe_nonce bytea CHECK (
        wipe_nonce IS NULL OR (octet_length(wipe_nonce) = 32 AND wipe_nonce <> decode(repeat('00', 32), 'hex'))
    );

CREATE UNIQUE INDEX rental_return_settlement_wipe_nonce_uidx
    ON ledger.rental_return_settlement (wipe_nonce)
    WHERE wipe_nonce IS NOT NULL;

CREATE UNIQUE INDEX rental_return_settlement_wipe_proof_digest_uidx
    ON ledger.rental_return_settlement (lower(wipe_proof_digest))
    WHERE wipe_proof_digest IS NOT NULL AND wipe_proof_digest <> '';

-- ============================================================================
-- 2. State-Regression Lock & 16-Arg Rental Return Settlement Upsert (P05-01)
-- ============================================================================

CREATE FUNCTION ledger.upsert_rental_return_settlement(
    assignment_id_ uuid,
    branch_ uuid,
    device_ text,
    generation_ bigint,
    board_addr_ text,
    return_evm_addr_ text,
    remaining_krwc_ numeric,
    usdc_redeemed_ numeric,
    redeem_id_ text,
    wipe_attestation_hex_ text,
    wipe_proof_digest_ text,
    state_ text,
    tx_hash_8283_ text,
    tx_hash_11155111_ text,
    open_orders_ integer,
    wipe_nonce_ bytea
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    rec ledger.rental_return_settlement;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended(branch_::text || ':' || device_ || ':' || generation_::text, 132));

    SELECT * INTO rec
      FROM ledger.rental_return_settlement r
     WHERE r.assignment_id = assignment_id_
        OR (r.branch_id = branch_ AND r.device_id = device_ AND r.generation = generation_)
     ORDER BY (r.assignment_id = assignment_id_) DESC
     LIMIT 1
       FOR UPDATE;

    IF FOUND THEN
        IF rec.state IN ('closed', 'wiped_factory') THEN
            RAISE EXCEPTION USING ERRCODE = '42501',
                MESSAGE = 'closed or wiped_factory rental settlement cannot be overwritten';
        END IF;

        UPDATE ledger.rental_return_settlement r
           SET board_addr = coalesce(lower(board_addr_), r.board_addr),
               return_evm_addr = coalesce(lower(return_evm_addr_), r.return_evm_addr),
               remaining_krwc = coalesce(remaining_krwc_, r.remaining_krwc),
               usdc_redeemed = coalesce(usdc_redeemed_, r.usdc_redeemed),
               redeem_id = coalesce(lower(redeem_id_), r.redeem_id),
               tx_hash_8283 = coalesce(lower(tx_hash_8283_), r.tx_hash_8283),
               tx_hash_11155111 = coalesce(lower(tx_hash_11155111_), r.tx_hash_11155111),
               open_orders = coalesce(open_orders_, r.open_orders),
               wipe_nonce = coalesce(wipe_nonce_, r.wipe_nonce),
               wipe_attestation_hex = coalesce(lower(wipe_attestation_hex_), r.wipe_attestation_hex),
               wipe_proof_digest = coalesce(lower(wipe_proof_digest_), r.wipe_proof_digest),
               state = state_,
               updated_at = clock_timestamp()
         WHERE r.assignment_id = rec.assignment_id
        RETURNING * INTO rec;
        RETURN to_jsonb(rec);
    END IF;

    INSERT INTO ledger.rental_return_settlement(
        assignment_id, branch_id, device_id, generation, board_addr, return_evm_addr,
        remaining_krwc, usdc_redeemed, redeem_id, tx_hash_8283, tx_hash_11155111, open_orders,
        wipe_nonce, wipe_attestation_hex, wipe_proof_digest, state, updated_at
    ) VALUES (
        assignment_id_, branch_, device_, generation_, lower(board_addr_), lower(return_evm_addr_),
        coalesce(remaining_krwc_, 0), coalesce(usdc_redeemed_, 0), lower(redeem_id_),
        lower(tx_hash_8283_), lower(tx_hash_11155111_), coalesce(open_orders_, 0),
        wipe_nonce_, lower(wipe_attestation_hex_), lower(wipe_proof_digest_), state_, clock_timestamp()
    )
    ON CONFLICT (branch_id, device_id, generation) DO UPDATE
        SET board_addr = coalesce(EXCLUDED.board_addr, ledger.rental_return_settlement.board_addr),
            return_evm_addr = coalesce(EXCLUDED.return_evm_addr, ledger.rental_return_settlement.return_evm_addr),
            remaining_krwc = EXCLUDED.remaining_krwc,
            usdc_redeemed = EXCLUDED.usdc_redeemed,
            redeem_id = coalesce(EXCLUDED.redeem_id, ledger.rental_return_settlement.redeem_id),
            tx_hash_8283 = coalesce(EXCLUDED.tx_hash_8283, ledger.rental_return_settlement.tx_hash_8283),
            tx_hash_11155111 = coalesce(EXCLUDED.tx_hash_11155111, ledger.rental_return_settlement.tx_hash_11155111),
            open_orders = EXCLUDED.open_orders,
            wipe_nonce = coalesce(EXCLUDED.wipe_nonce, ledger.rental_return_settlement.wipe_nonce),
            wipe_attestation_hex = coalesce(EXCLUDED.wipe_attestation_hex, ledger.rental_return_settlement.wipe_attestation_hex),
            wipe_proof_digest = coalesce(EXCLUDED.wipe_proof_digest, ledger.rental_return_settlement.wipe_proof_digest),
            state = EXCLUDED.state,
            updated_at = clock_timestamp()
    RETURNING * INTO rec;
    RETURN to_jsonb(rec);
END $$;

-- Preserve 15-argument caller compatibility (and migration 132's 12-argument wrapper)
-- while inheriting the state-regression lock from the 16-argument implementation.
CREATE OR REPLACE FUNCTION ledger.upsert_rental_return_settlement(
    assignment_id_ uuid,
    branch_ uuid,
    device_ text,
    generation_ bigint,
    board_addr_ text,
    return_evm_addr_ text,
    remaining_krwc_ numeric,
    usdc_redeemed_ numeric,
    redeem_id_ text,
    wipe_attestation_hex_ text,
    wipe_proof_digest_ text,
    state_ text,
    tx_hash_8283_ text,
    tx_hash_11155111_ text,
    open_orders_ integer
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    RETURN ledger.upsert_rental_return_settlement(
        assignment_id_, branch_, device_, generation_, board_addr_, return_evm_addr_,
        remaining_krwc_, usdc_redeemed_, redeem_id_, wipe_attestation_hex_,
        wipe_proof_digest_, state_, tx_hash_8283_, tx_hash_11155111_, open_orders_,
        NULL::bytea
    );
END $$;

-- ============================================================================
-- 3. O(1) Indexed Anti-Replay & Assignment Conflict Lookups (P05-01)
-- ============================================================================

CREATE FUNCTION ledger.has_consumed_rental_wipe(wipe_nonce_ bytea, wipe_proof_digest_ text)
RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT EXISTS (
        SELECT 1
          FROM ledger.rental_return_settlement r
         WHERE (wipe_nonce_ IS NOT NULL AND r.wipe_nonce = wipe_nonce_)
            OR (
                wipe_proof_digest_ IS NOT NULL
                AND btrim(wipe_proof_digest_) <> ''
                AND r.wipe_proof_digest IS NOT NULL
                AND r.wipe_proof_digest <> ''
                AND lower(r.wipe_proof_digest) = lower(btrim(wipe_proof_digest_))
            )
    )
$$;

CREATE FUNCTION ledger.has_rental_assignment_conflict(
    assignment_id_ uuid,
    branch_ uuid,
    device_ text,
    generation_ bigint
)
RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT EXISTS (
        SELECT 1
          FROM ledger.rental_return_settlement r
         WHERE r.assignment_id = assignment_id_
           AND (
               r.state IN ('closed', 'wiped_factory')
               OR (r.wipe_proof_digest IS NOT NULL AND r.wipe_proof_digest <> '')
               OR r.wipe_nonce IS NOT NULL
               OR r.branch_id IS DISTINCT FROM branch_
               OR r.device_id IS DISTINCT FROM device_
               OR r.generation IS DISTINCT FROM generation_
           )
    )
$$;

-- ============================================================================
-- 4. Exchange Daily Usage (Committed States Only) & Active Quote Count (H-05)
-- ============================================================================

CREATE OR REPLACE FUNCTION ledger.exchange_daily_usage(board_addr_ text, payer_addr_ text)
RETURNS TABLE(board_won numeric, payer_won numeric, total_won numeric)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT
        coalesce(sum(CASE WHEN c.board_addr = lower(board_addr_) THEN c.won_amount ELSE 0 END), 0),
        coalesce(sum(CASE WHEN c.payer_addr = lower(payer_addr_) THEN c.won_amount ELSE 0 END), 0),
        coalesce(sum(c.won_amount), 0)
    FROM ledger.charge_swap_order c
    WHERE c.created_at >= clock_timestamp() - interval '24 hours'
      AND c.state IN ('deposited', 'witnessed', 'won_paid', 'completed')
$$;

CREATE FUNCTION ledger.exchange_active_quotes(board_addr_ text)
RETURNS integer
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT (
        (SELECT count(*)
           FROM ledger.charge_swap_order c
          WHERE c.board_addr = lower(board_addr_)
            AND c.state = 'quoted'
            AND c.quote_expiry > clock_timestamp())
        +
        (SELECT count(*)
           FROM ledger.redeem_swap_order r
          WHERE r.board_addr = lower(board_addr_)
            AND r.state = 'quoted'
            AND r.quote_expiry > clock_timestamp())
    )::integer
$$;

-- ============================================================================
-- 5. Public Read-Only Travel Booking Options (H-03 / Contract D)
-- ============================================================================

CREATE FUNCTION ledger.public_travel_options(branch_ uuid)
RETURNS TABLE(
    id uuid,
    starts_at timestamptz,
    terms_version bigint,
    cancellation_terms text,
    asset_ref text,
    deposit text,
    balance text,
    remaining integer,
    price_version bigint,
    no_show_terms text,
    chain_id integer,
    cancellation_deadline timestamptz
)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM ledger.branch b WHERE b.id = branch_) THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'booking scope denied';
    END IF;
    RETURN QUERY
        SELECT s.id,
               s.starts_at,
               s.terms_version,
               s.cancellation_terms,
               s.asset_ref,
               s.deposit::text,
               s.balance::text,
               greatest(0, s.capacity - (
                   SELECT coalesce(sum(b.party_size), 0)
                     FROM ledger.travel_booking b
                    WHERE b.branch_id = s.branch_id
                      AND b.slot_id = s.id
                      AND b.released_at IS NULL
                      AND (b.expires_at > statement_timestamp() OR b.issuance_started_at IS NOT NULL)
               ))::integer,
               s.price_version,
               s.no_show_terms,
               s.chain_id,
               s.starts_at - make_interval(secs => s.cancellation_cutoff_seconds)
          FROM ledger.travel_slot s
         WHERE s.branch_id = branch_
           AND s.enabled
           AND s.starts_at > statement_timestamp()
         ORDER BY s.starts_at, s.id
         LIMIT 50;
END $$;

CREATE FUNCTION ledger.public_travel_pickup_options(branch_ uuid)
RETURNS TABLE(id uuid, starts_at timestamptz, ends_at timestamptz, timezone text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    menu_ bigint;
    now_ timestamptz := statement_timestamp();
BEGIN
    IF NOT EXISTS (SELECT 1 FROM ledger.branch b WHERE b.id = branch_) THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'pickup scope unavailable';
    END IF;
    SELECT max(m.version) INTO menu_
      FROM ledger.menu_release m
     WHERE m.branch_id = branch_
       AND m.published_at <= now_
       AND m.expires_at > now_;
    IF menu_ IS NULL OR NOT ledger.catalog_is_open(branch_, menu_, now_) THEN
        RETURN;
    END IF;
    RETURN QUERY
        SELECT w.id, w.starts_at, w.ends_at, b.timezone
          FROM ledger.travel_pickup_window w
          JOIN ledger.branch b ON b.id = w.branch_id
         WHERE w.branch_id = branch_
           AND w.active
           AND w.starts_at > now_
           AND ledger.catalog_is_open(branch_, menu_, w.starts_at)
           AND ledger.catalog_is_open(branch_, menu_, w.ends_at - interval '1 microsecond')
           AND ledger.travel_pickup_remaining(branch_, w.id, w.capacity, now_) > 0
         ORDER BY w.starts_at, w.id
         LIMIT 48;
END $$;

-- ============================================================================
-- 6. Explicit Function Execution Permissions (REVOKE PUBLIC + Least Privilege)
-- ============================================================================

REVOKE ALL ON FUNCTION
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text, text, text, integer, bytea),
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text, text, text, integer),
    ledger.has_consumed_rental_wipe(bytea, text),
    ledger.has_rental_assignment_conflict(uuid, uuid, text, bigint),
    ledger.exchange_daily_usage(text, text),
    ledger.exchange_active_quotes(text),
    ledger.public_travel_options(uuid),
    ledger.public_travel_pickup_options(uuid)
FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text, text, text, integer, bytea),
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text, text, text, integer),
    ledger.has_consumed_rental_wipe(bytea, text),
    ledger.has_rental_assignment_conflict(uuid, uuid, text, bigint)
TO nu54_p05_settlement, nu54_p05_commerce;

GRANT EXECUTE ON FUNCTION
    ledger.exchange_daily_usage(text, text),
    ledger.exchange_active_quotes(text)
TO nu54_p05_exchange, nu54_p05_commerce;

GRANT EXECUTE ON FUNCTION
    ledger.public_travel_options(uuid),
    ledger.public_travel_pickup_options(uuid)
TO nu54_p05_commerce;
