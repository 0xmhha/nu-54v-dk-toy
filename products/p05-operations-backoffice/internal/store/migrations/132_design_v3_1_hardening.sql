-- 132_design_v3_1_hardening.sql
-- Additive Design v3.1 hardening migration over 001..131:
--   1. Drops the blocking FK on ledger.redeem_swap_order.origin_deposit_id so pooled/multi-deposit
--      and board-direct reverse redemptions are persisted without requiring a 1:1 local charge_swap_order row.
--   2. Extends ledger.rental_return_settlement with tx_hash_8283, tx_hash_11155111, and open_orders,
--      and hardens upsert_rental_return_settlement to COALESCE hashes and upsert safely across
--      (assignment_id) and (branch_id, device_id, generation) without unique-index collisions.
--   3. Adds tax-aware 8-arg ledger.customer_hold_check(..., tourist_tax jsonb) so buyer balance checks
--      compare against net_payable_amount when instant tax-free deduction applies.
--   4. Returns explicit created=true/false in ledger.escalate_support_ticket for exact 201 vs 200 idempotency,
--      and adds SECURITY DEFINER ledger.rental_board_open_orders(bytea) for nu54_p05_settlement.
--   5. Tightens SQL RBAC: revokes EXECUTE on exchange, support, and rental-return functions from
--      PUBLIC and nu54_p05_commerce, granting strictly to nu54_p05_exchange, nu54_p05_support,
--      and nu54_p05_settlement while preserving nu54_p05_commerce commerce & instant-tax-refund access.

-- ============================================================================
-- 1. Drop Blocking FK on ledger.redeem_swap_order.origin_deposit_id
-- ============================================================================

DO $drop_fk$
DECLARE
    con_name text;
BEGIN
    FOR con_name IN
        SELECT c.conname
          FROM pg_catalog.pg_constraint c
          JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
          JOIN pg_catalog.pg_namespace nsp ON nsp.oid = rel.relnamespace
         WHERE nsp.nspname = 'ledger'
           AND rel.relname = 'redeem_swap_order'
           AND c.contype = 'f'
           AND c.confrelid = 'ledger.charge_swap_order'::regclass
    LOOP
        EXECUTE format('ALTER TABLE ledger.redeem_swap_order DROP CONSTRAINT %I', con_name);
    END LOOP;
END
$drop_fk$;

DO $origin_chk$
BEGIN
    IF NOT EXISTS (
        SELECT 1
          FROM pg_catalog.pg_constraint c
          JOIN pg_catalog.pg_class rel ON rel.oid = c.conrelid
          JOIN pg_catalog.pg_namespace nsp ON nsp.oid = rel.relnamespace
         WHERE nsp.nspname = 'ledger'
           AND rel.relname = 'redeem_swap_order'
           AND c.conname = 'redeem_swap_origin_deposit_hex_chk'
    ) THEN
        ALTER TABLE ledger.redeem_swap_order
            ADD CONSTRAINT redeem_swap_origin_deposit_hex_chk
            CHECK (origin_deposit_id IS NULL OR origin_deposit_id ~ '^0x[0-9a-f]{64}$');
    END IF;
END
$origin_chk$;

CREATE OR REPLACE FUNCTION ledger.upsert_redeem_swap_order(
    redeem_id_ text,
    origin_deposit_id_ text,
    board_addr_ text,
    beneficiary_addr_ text,
    won_amount_ numeric,
    usdc_amount_ numeric,
    rate_ numeric,
    quote_expiry_ timestamptz,
    quoter_sig_ text,
    quote_payload_ jsonb,
    state_ text
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    rec ledger.redeem_swap_order;
BEGIN
    INSERT INTO ledger.redeem_swap_order(
        redeem_id, origin_deposit_id, board_addr, beneficiary_addr, won_amount, usdc_amount, rate,
        quote_expiry, quoter_sig, quote_payload, state, created_at, updated_at
    ) VALUES (
        lower(redeem_id_), lower(origin_deposit_id_), lower(board_addr_), lower(beneficiary_addr_),
        won_amount_, usdc_amount_, rate_, quote_expiry_, quoter_sig_, coalesce(quote_payload_, '{}'::jsonb),
        state_, clock_timestamp(), clock_timestamp()
    )
    ON CONFLICT (redeem_id) DO UPDATE
        SET origin_deposit_id = coalesce(EXCLUDED.origin_deposit_id, ledger.redeem_swap_order.origin_deposit_id),
            state = EXCLUDED.state,
            updated_at = clock_timestamp()
    RETURNING * INTO rec;
    RETURN to_jsonb(rec);
END $$;

-- ============================================================================
-- 2. Extend ledger.rental_return_settlement & Safe COALESCE Upserts
-- ============================================================================

ALTER TABLE ledger.rental_return_settlement
    ADD COLUMN IF NOT EXISTS tx_hash_8283 text CHECK (tx_hash_8283 IS NULL OR tx_hash_8283 ~ '^0x[0-9a-f]{64}$'),
    ADD COLUMN IF NOT EXISTS tx_hash_11155111 text CHECK (tx_hash_11155111 IS NULL OR tx_hash_11155111 ~ '^0x[0-9a-f]{64}$'),
    ADD COLUMN IF NOT EXISTS open_orders integer NOT NULL DEFAULT 0 CHECK (open_orders >= 0);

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
    open_orders_ integer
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
        UPDATE ledger.rental_return_settlement r
           SET board_addr = coalesce(lower(board_addr_), r.board_addr),
               return_evm_addr = coalesce(lower(return_evm_addr_), r.return_evm_addr),
               remaining_krwc = coalesce(remaining_krwc_, r.remaining_krwc),
               usdc_redeemed = coalesce(usdc_redeemed_, r.usdc_redeemed),
               redeem_id = coalesce(lower(redeem_id_), r.redeem_id),
               tx_hash_8283 = coalesce(lower(tx_hash_8283_), r.tx_hash_8283),
               tx_hash_11155111 = coalesce(lower(tx_hash_11155111_), r.tx_hash_11155111),
               open_orders = coalesce(open_orders_, r.open_orders),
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
        wipe_attestation_hex, wipe_proof_digest, state, updated_at
    ) VALUES (
        assignment_id_, branch_, device_, generation_, lower(board_addr_), lower(return_evm_addr_),
        coalesce(remaining_krwc_, 0), coalesce(usdc_redeemed_, 0), lower(redeem_id_),
        lower(tx_hash_8283_), lower(tx_hash_11155111_), coalesce(open_orders_, 0),
        lower(wipe_attestation_hex_), lower(wipe_proof_digest_), state_, clock_timestamp()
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
            wipe_attestation_hex = coalesce(EXCLUDED.wipe_attestation_hex, ledger.rental_return_settlement.wipe_attestation_hex),
            wipe_proof_digest = coalesce(EXCLUDED.wipe_proof_digest, ledger.rental_return_settlement.wipe_proof_digest),
            state = EXCLUDED.state,
            updated_at = clock_timestamp()
    RETURNING * INTO rec;
    RETURN to_jsonb(rec);
END $$;

-- Preserve 12-argument caller compatibility while routing through the hardened 15-argument upsert.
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
    state_ text
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    RETURN ledger.upsert_rental_return_settlement(
        assignment_id_, branch_, device_, generation_, board_addr_, return_evm_addr_,
        remaining_krwc_, usdc_redeemed_, redeem_id_, wipe_attestation_hex_,
        wipe_proof_digest_, state_, NULL::text, NULL::text, NULL::integer
    );
END $$;

-- Least-privilege helper allowing nu54_p05_settlement to check unfinished board orders before reverse-swap & wipe.
CREATE FUNCTION ledger.rental_board_open_orders(payer_ bytea) RETURNS integer
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    IF payer_ IS NULL OR octet_length(payer_) <> 20 THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid board address';
    END IF;
    RETURN ledger.payer_open_orders(payer_);
END $$;

-- ============================================================================
-- 3. Tax-Aware Customer Hold Check (8-Arg Overload Preserving 7-Arg Callers)
-- ============================================================================

CREATE FUNCTION ledger.customer_hold_check(
    tenant uuid,
    branch uuid,
    actor uuid,
    key_ uuid,
    menu_ bigint,
    asset_ text,
    lines jsonb,
    tourist_tax jsonb
)
RETURNS TABLE(payer_ bytea, amount_ numeric, released_ boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $taxcheck$
DECLARE
    g ledger.commerce_grant := ledger.commerce_allowed(tenant, branch, actor);
    normalized jsonb;
    account bytea;
    gross_ numeric;
    vat10_gross_ numeric;
    eligible_gross_ numeric;
    priced integer;
    answered boolean;
    prior uuid;
    shop_code_ text;
    tf_policy ledger.branch_tax_free_policy;
    is_won_ boolean;
    unit_ numeric;
    tourist_eligible_ boolean := false;
    tourist_country_ text;
    passport_hex_ text;
    calc record;
BEGIN
    IF tourist_tax IS NULL THEN
        RETURN QUERY SELECT * FROM ledger.customer_hold_check(tenant, branch, actor, key_, menu_, asset_, lines);
        RETURN;
    END IF;

    IF g.role_code IS DISTINCT FROM 'customer' THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'order scope denied';
    END IF;

    SELECT a.payer INTO account FROM ledger.customer_account a WHERE a.actor_id = actor;
    SELECT true, r.sale_id INTO answered, prior FROM ledger.menu_reservation_outcome r
     WHERE r.branch_id = branch AND r.actor_id = actor AND r.request_key = key_;
    IF answered IS NULL THEN
        SELECT true, r.result_ref INTO answered, prior FROM ledger.command_receipt r
         WHERE r.branch_id = branch AND r.scope_ref = actor AND r.operation = 'create_sale' AND r.request_key = key_;
    END IF;
    IF account IS NULL OR answered THEN
        RETURN QUERY SELECT account, NULL::numeric, account IS NOT NULL AND prior IS NOT NULL
            AND EXISTS (SELECT FROM ledger.sale s WHERE s.id = prior AND s.branch_id = branch AND s.state = 'closed')
            AND NOT EXISTS (SELECT FROM ledger.payment p WHERE p.sale_id = prior);
        RETURN;
    END IF;

    IF jsonb_typeof(tourist_tax) <> 'object' OR jsonb_typeof(tourist_tax->'eligible') <> 'boolean' THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid tourist tax declaration';
    END IF;
    tourist_eligible_ := (tourist_tax->>'eligible')::boolean;
    IF tourist_tax ? 'residencyConfirmed' THEN
        IF jsonb_typeof(tourist_tax->'residencyConfirmed') <> 'boolean' THEN
            RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid residency confirmation';
        END IF;
        IF NOT (tourist_tax->>'residencyConfirmed')::boolean THEN
            tourist_eligible_ := false;
        END IF;
    END IF;
    tourist_country_ := tourist_tax->>'countryCode';
    passport_hex_ := lower(coalesce(tourist_tax->>'passportDigest', ''));
    IF tourist_country_ IS NULL OR tourist_country_ !~ '^[A-Z]{2}$' OR passport_hex_ !~ '^0x[0-9a-f]{64}$' THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid tourist country or passport digest';
    END IF;

    normalized := ledger.canonical_order_lines(lines);
    WITH line_prices AS (
        SELECT p.sku, p.option_key, x.quantity, p.unit_price::numeric AS unit_price,
               (p.unit_price::numeric * x.quantity) AS line_total,
               (SELECT e.row->'metadata'
                  FROM ledger.catalog_pricing c, jsonb_array_elements(c.breakdown) e(row)
                 WHERE c.branch_id = branch AND c.version = menu_
                   AND e.row->>'sku' = p.sku AND e.row->>'option' = p.option_key
                 LIMIT 1) AS meta
          FROM jsonb_to_recordset(normalized) x(sku text, option_key text, quantity bigint)
          LEFT JOIN ledger.price p ON p.branch_id = branch AND p.version = menu_
            AND p.sku = x.sku AND p.option_key = x.option_key AND p.asset_ref = asset_
    )
    SELECT coalesce(sum(line_total), 0),
           coalesce(sum(CASE WHEN meta->>'tax' = 'vat10' THEN line_total ELSE 0 END), 0),
           coalesce(sum(CASE WHEN meta->>'tax' = 'vat10' AND (meta->>'takeAway')::boolean IS TRUE AND (meta->>'taxRefund')::boolean IS TRUE THEN line_total ELSE 0 END), 0),
           count(sku)
      INTO gross_, vat10_gross_, eligible_gross_, priced
      FROM line_prices;

    IF priced IS DISTINCT FROM jsonb_array_length(normalized) THEN
        RETURN QUERY SELECT account, NULL::numeric, false;
        RETURN;
    END IF;

    SELECT s.designation INTO shop_code_ FROM ledger.branch_tax_free_shop s WHERE s.branch_id = branch;
    SELECT * INTO tf_policy FROM ledger.branch_tax_free_policy p WHERE p.branch_id = branch;
    SELECT EXISTS (SELECT FROM ledger.whole_amount_asset a WHERE a.asset_ref = asset_) INTO is_won_;
    unit_ := ledger.whole_unit(asset_);

    SELECT * INTO calc FROM ledger.calculate_instant_tax_refund(
        gross_,
        vat10_gross_,
        eligible_gross_,
        unit_,
        is_won_ AND coalesce(tf_policy.instant_refund_enabled, false),
        shop_code_,
        tourist_eligible_,
        coalesce(tf_policy.min_eligible_units::numeric, 15000::numeric),
        tf_policy.max_eligible_units::numeric,
        coalesce(tf_policy.refund_fee_bps, 0::smallint)
    );

    RETURN QUERY SELECT account, calc.net_payable_amount, false;
END
$taxcheck$;

-- ============================================================================
-- 4. Support Escalation Idempotency (Accurate created=true/false)
-- ============================================================================

CREATE OR REPLACE FUNCTION ledger.escalate_support_ticket(
    source_product_ text,
    p09_ref_ uuid,
    branch_ uuid,
    sale_ uuid,
    booking_ uuid,
    board_ text,
    subject_alias_ text,
    category_ text,
    severity_ text,
    initial_body_ text,
    context_ jsonb
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    existing ledger.support_ticket;
    created ledger.support_ticket;
BEGIN
    IF p09_ref_ IS NOT NULL THEN
        PERFORM pg_advisory_xact_lock(hashtextextended('support_esc:' || p09_ref_::text, 132));
        SELECT * INTO existing FROM ledger.support_ticket t WHERE t.p09_escalation_ref = p09_ref_;
        IF FOUND THEN
            RETURN ledger.get_support_ticket(existing.id) || jsonb_build_object('created', false);
        END IF;
    END IF;

    INSERT INTO ledger.support_ticket(
        source_product, p09_escalation_ref, branch_id, sale_id, booking_ref, board_addr,
        subject_alias, category, severity, status, context_snapshot, created_at, updated_at
    ) VALUES (
        source_product_, p09_ref_, branch_, sale_, booking_, lower(board_),
        subject_alias_, category_, severity_, 'open', coalesce(context_, '{}'::jsonb), clock_timestamp(), clock_timestamp()
    ) RETURNING * INTO created;

    IF initial_body_ IS NOT NULL AND length(btrim(initial_body_)) > 0 THEN
        INSERT INTO ledger.support_message(ticket_id, sender_role, body, created_at)
        VALUES (created.id, 'tourist_ai', btrim(initial_body_), clock_timestamp());
    END IF;

    RETURN ledger.get_support_ticket(created.id) || jsonb_build_object('created', true);
END $$;

-- ============================================================================
-- 5. Least-Privilege SQL RBAC Tightening (REVOKE from PUBLIC & nu54_p05_commerce)
-- ============================================================================

REVOKE ALL ON FUNCTION
    ledger.customer_hold_check(uuid, uuid, uuid, uuid, bigint, text, jsonb, jsonb),
    ledger.rental_board_open_orders(bytea),
    ledger.upsert_charge_swap_order(text, text, text, numeric, numeric, numeric, timestamptz, text, jsonb, text),
    ledger.update_charge_swap_state(text, text, text, text, text, text),
    ledger.get_charge_swap_order(text),
    ledger.list_charge_swap_orders(integer),
    ledger.upsert_redeem_swap_order(text, text, text, text, numeric, numeric, numeric, timestamptz, text, jsonb, text),
    ledger.update_redeem_swap_state(text, text, text, text, text, text),
    ledger.get_redeem_swap_order(text),
    ledger.list_redeem_swap_orders(integer),
    ledger.set_rate_circuit_breaker(text, numeric, numeric, integer, boolean, text),
    ledger.get_rate_circuit_breaker(text),
    ledger.exchange_pair_completed(text, text),
    ledger.exchange_daily_usage(text, text),
    ledger.escalate_support_ticket(text, uuid, uuid, uuid, uuid, text, text, text, text, text, jsonb),
    ledger.get_support_ticket(uuid),
    ledger.list_support_tickets(text, uuid, integer),
    ledger.act_support_ticket(uuid, uuid, text, text, text, uuid),
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text),
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text, text, text, integer),
    ledger.get_rental_return_settlement(uuid, text, bigint),
    ledger.list_rental_return_settlements(uuid, integer)
FROM PUBLIC;

-- Remove over-broad EXECUTE privileges granted to nu54_p05_commerce in migration 131.
REVOKE EXECUTE ON FUNCTION
    ledger.upsert_charge_swap_order(text, text, text, numeric, numeric, numeric, timestamptz, text, jsonb, text),
    ledger.update_charge_swap_state(text, text, text, text, text, text),
    ledger.get_charge_swap_order(text),
    ledger.list_charge_swap_orders(integer),
    ledger.upsert_redeem_swap_order(text, text, text, text, numeric, numeric, numeric, timestamptz, text, jsonb, text),
    ledger.update_redeem_swap_state(text, text, text, text, text, text),
    ledger.get_redeem_swap_order(text),
    ledger.list_redeem_swap_orders(integer),
    ledger.set_rate_circuit_breaker(text, numeric, numeric, integer, boolean, text),
    ledger.get_rate_circuit_breaker(text),
    ledger.exchange_pair_completed(text, text),
    ledger.exchange_daily_usage(text, text),
    ledger.escalate_support_ticket(text, uuid, uuid, uuid, uuid, text, text, text, text, text, jsonb),
    ledger.get_support_ticket(uuid),
    ledger.list_support_tickets(text, uuid, integer),
    ledger.act_support_ticket(uuid, uuid, text, text, text, uuid),
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text),
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text, text, text, integer),
    ledger.get_rental_return_settlement(uuid, text, bigint),
    ledger.list_rental_return_settlements(uuid, integer)
FROM nu54_p05_commerce;

-- Preserve nu54_p05_commerce strictly on commerce & instant-tax-refund functions.
GRANT EXECUTE ON FUNCTION
    ledger.customer_hold_check(uuid, uuid, uuid, uuid, bigint, text, jsonb, jsonb)
TO nu54_p05_commerce;

-- Strict separation of privileges per capability role.
GRANT EXECUTE ON FUNCTION
    ledger.upsert_charge_swap_order(text, text, text, numeric, numeric, numeric, timestamptz, text, jsonb, text),
    ledger.update_charge_swap_state(text, text, text, text, text, text),
    ledger.get_charge_swap_order(text),
    ledger.list_charge_swap_orders(integer),
    ledger.upsert_redeem_swap_order(text, text, text, text, numeric, numeric, numeric, timestamptz, text, jsonb, text),
    ledger.update_redeem_swap_state(text, text, text, text, text, text),
    ledger.get_redeem_swap_order(text),
    ledger.list_redeem_swap_orders(integer),
    ledger.set_rate_circuit_breaker(text, numeric, numeric, integer, boolean, text),
    ledger.get_rate_circuit_breaker(text),
    ledger.exchange_pair_completed(text, text),
    ledger.exchange_daily_usage(text, text)
TO nu54_p05_exchange;

GRANT EXECUTE ON FUNCTION
    ledger.escalate_support_ticket(text, uuid, uuid, uuid, uuid, text, text, text, text, text, jsonb),
    ledger.get_support_ticket(uuid),
    ledger.list_support_tickets(text, uuid, integer),
    ledger.act_support_ticket(uuid, uuid, text, text, text, uuid)
TO nu54_p05_support;

GRANT EXECUTE ON FUNCTION
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text),
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text, text, text, integer),
    ledger.get_rental_return_settlement(uuid, text, bigint),
    ledger.list_rental_return_settlements(uuid, integer),
    ledger.rental_board_open_orders(bytea)
TO nu54_p05_settlement;
