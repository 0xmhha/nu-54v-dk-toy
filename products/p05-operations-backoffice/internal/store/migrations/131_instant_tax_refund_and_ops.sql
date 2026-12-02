-- 131_instant_tax_refund_and_ops.sql
-- Additive Design v3 migration for:
--   1. Instant Tax Refund opt-in policy & immutable per-sale tax breakdown (order_tax_summary)
--   2. Cross-chain USDC <-> KRWC forward/reverse swap ledger & rate circuit breaker
--   3. P09 -> P05 Support escalation ticket & message queue
--   4. Rental hardware return -> reverse swap -> 0x8d wipe settlement tracking
-- Preserves 001..130 and all existing reserve_order / display-only tax-free behavior 100%.

DO $roles$
DECLARE
    capability text;
BEGIN
    FOREACH capability IN ARRAY ARRAY['nu54_p05_exchange', 'nu54_p05_support']
    LOOP
        IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = capability) THEN
            EXECUTE format('CREATE ROLE %I NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB', capability);
        ELSIF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = capability
            AND (rolcanlogin OR rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolreplication)) THEN
            RAISE EXCEPTION 'unsafe capability role %', capability;
        END IF;
    END LOOP;
END
$roles$;

GRANT USAGE ON SCHEMA ledger TO nu54_p05_exchange, nu54_p05_support;

-- ============================================================================
-- 1. Instant Tax Refund Policy & Order Tax Summary
-- ============================================================================

CREATE TABLE ledger.branch_tax_free_policy (
    branch_id uuid PRIMARY KEY REFERENCES ledger.branch,
    instant_refund_enabled boolean NOT NULL DEFAULT false,
    min_eligible_units ledger.units NOT NULL DEFAULT 15000 CHECK (min_eligible_units > 0),
    max_eligible_units ledger.units NOT NULL DEFAULT 1000000 CHECK (max_eligible_units > 0),
    refund_fee_bps smallint NOT NULL DEFAULT 0 CHECK (refund_fee_bps BETWEEN 0 AND 2000),
    updated_by uuid,
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at)),
    CHECK (max_eligible_units >= min_eligible_units)
);

CREATE TABLE ledger.order_tax_summary (
    sale_id uuid PRIMARY KEY,
    branch_id uuid NOT NULL,
    instant_refund_applied boolean NOT NULL,
    tax_free_shop_code text CHECK (tax_free_shop_code IS NULL OR tax_free_shop_code ~ '^[0-9A-Za-z-]{4,40}$'),
    gross_amount ledger.units NOT NULL,
    eligible_gross_amount ledger.units NOT NULL,
    supply_amount ledger.units NOT NULL,
    vat_amount ledger.units NOT NULL,
    fee_amount ledger.units NOT NULL DEFAULT 0,
    deduction_amount ledger.units NOT NULL,
    net_payable_amount ledger.units NOT NULL,
    tourist_country text CHECK (tourist_country IS NULL OR tourist_country ~ '^[A-Z]{2}$'),
    passport_digest bytea CHECK (passport_digest IS NULL OR octet_length(passport_digest) = 32),
    audit_status text NOT NULL DEFAULT 'none' CHECK (audit_status IN ('none', 'deducted', 'voided', 'reported')),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(created_at)),
    FOREIGN KEY (branch_id, sale_id) REFERENCES ledger.sale(branch_id, id),
    CHECK (net_payable_amount = gross_amount - deduction_amount),
    CHECK (deduction_amount <= vat_amount),
    CHECK (supply_amount + vat_amount = gross_amount),
    CHECK ((NOT instant_refund_applied) OR (deduction_amount > 0 AND passport_digest IS NOT NULL))
);
CREATE INDEX order_tax_summary_branch_idx ON ledger.order_tax_summary(branch_id, created_at DESC);

-- ============================================================================
-- 2. Cross-Chain Exchange Orders & Rate Circuit Breaker
-- ============================================================================

CREATE TABLE ledger.charge_swap_order (
    deposit_id text PRIMARY KEY CHECK (deposit_id ~ '^0x[0-9a-f]{64}$'),
    board_addr text NOT NULL CHECK (board_addr ~ '^0x[0-9a-f]{40}$'),
    payer_addr text NOT NULL CHECK (payer_addr ~ '^0x[0-9a-f]{40}$'),
    usdc_amount ledger.units NOT NULL CHECK (usdc_amount > 0),
    won_amount ledger.units NOT NULL CHECK (won_amount > 0),
    rate ledger.units NOT NULL CHECK (rate > 0),
    quote_expiry timestamptz NOT NULL CHECK (isfinite(quote_expiry)),
    quoter_sig text NOT NULL,
    quote_payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    tx_hash_11155111 text CHECK (tx_hash_11155111 IS NULL OR tx_hash_11155111 ~ '^0x[0-9a-f]{64}$'),
    tx_hash_8283 text CHECK (tx_hash_8283 IS NULL OR tx_hash_8283 ~ '^0x[0-9a-f]{64}$'),
    witness_block_hash text CHECK (witness_block_hash IS NULL OR witness_block_hash ~ '^0x[0-9a-f]{64}$'),
    state text NOT NULL CHECK (state IN ('quoted', 'deposited', 'witnessed', 'won_paid', 'completed', 'contested', 'refunded', 'failed')),
    error_reason text,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(created_at)),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at))
);
CREATE INDEX charge_swap_board_idx ON ledger.charge_swap_order(board_addr, created_at DESC);
CREATE INDEX charge_swap_payer_idx ON ledger.charge_swap_order(payer_addr, created_at DESC);
CREATE INDEX charge_swap_open_idx ON ledger.charge_swap_order(state, updated_at)
    WHERE state IN ('deposited', 'witnessed', 'won_paid');

CREATE TABLE ledger.redeem_swap_order (
    redeem_id text PRIMARY KEY CHECK (redeem_id ~ '^0x[0-9a-f]{64}$'),
    origin_deposit_id text REFERENCES ledger.charge_swap_order(deposit_id),
    board_addr text NOT NULL CHECK (board_addr ~ '^0x[0-9a-f]{40}$'),
    beneficiary_addr text NOT NULL CHECK (beneficiary_addr ~ '^0x[0-9a-f]{40}$'),
    won_amount ledger.units NOT NULL CHECK (won_amount > 0),
    usdc_amount ledger.units NOT NULL CHECK (usdc_amount > 0),
    rate ledger.units NOT NULL CHECK (rate > 0),
    quote_expiry timestamptz NOT NULL CHECK (isfinite(quote_expiry)),
    quoter_sig text NOT NULL,
    quote_payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    tx_hash_8283 text CHECK (tx_hash_8283 IS NULL OR tx_hash_8283 ~ '^0x[0-9a-f]{64}$'),
    tx_hash_11155111 text CHECK (tx_hash_11155111 IS NULL OR tx_hash_11155111 ~ '^0x[0-9a-f]{64}$'),
    witness_block_hash text CHECK (witness_block_hash IS NULL OR witness_block_hash ~ '^0x[0-9a-f]{64}$'),
    state text NOT NULL CHECK (state IN ('quoted', 'won_locked_8283', 'witnessed', 'usdc_redeemed_11155111', 'failed')),
    error_reason text,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(created_at)),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at))
);
CREATE INDEX redeem_swap_origin_idx ON ledger.redeem_swap_order(origin_deposit_id) WHERE origin_deposit_id IS NOT NULL;
CREATE INDEX redeem_swap_board_idx ON ledger.redeem_swap_order(board_addr, created_at DESC);
CREATE INDEX redeem_swap_open_idx ON ledger.redeem_swap_order(state, updated_at)
    WHERE state IN ('won_locked_8283', 'witnessed');

CREATE TABLE ledger.rate_circuit_breaker (
    provider_addr text PRIMARY KEY CHECK (provider_addr ~ '^0x[0-9a-f]{40}$'),
    baseline_rate ledger.units NOT NULL CHECK (baseline_rate > 0),
    current_rate ledger.units NOT NULL CHECK (current_rate > 0),
    deviation_bps integer NOT NULL CHECK (deviation_bps >= 0),
    tripped boolean NOT NULL DEFAULT false,
    tripped_reason text,
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at))
);

-- ============================================================================
-- 3. Support Escalation Queue (P09 -> P05)
-- ============================================================================

CREATE TABLE ledger.support_ticket (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    source_product text NOT NULL CHECK (source_product IN ('p09', 'p02', 'p04')),
    p09_escalation_ref uuid UNIQUE,
    branch_id uuid REFERENCES ledger.branch,
    sale_id uuid,
    booking_ref uuid,
    board_addr text CHECK (board_addr IS NULL OR board_addr ~ '^0x[0-9a-f]{40}$'),
    subject_alias text NOT NULL CHECK (length(subject_alias) BETWEEN 1 AND 120),
    category text NOT NULL CHECK (category IN ('order_delay', 'pickup_missed', 'escrow_dispute', 'tax_refund', 'board_pin_lock', 'swap_stuck', 'general')),
    severity text NOT NULL CHECK (severity IN ('low', 'medium', 'high', 'critical')),
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'triaging', 'in_progress', 'resolved', 'closed')),
    resolution_playbook text,
    assigned_operator uuid,
    context_snapshot jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(created_at)),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at))
);
CREATE INDEX support_ticket_status_idx ON ledger.support_ticket(status, created_at DESC);
CREATE INDEX support_ticket_branch_idx ON ledger.support_ticket(branch_id) WHERE branch_id IS NOT NULL;

CREATE TABLE ledger.support_message (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id uuid NOT NULL REFERENCES ledger.support_ticket(id) ON DELETE CASCADE,
    sender_role text NOT NULL CHECK (sender_role IN ('tourist_ai', 'operator', 'system')),
    body text NOT NULL CHECK (length(body) BETWEEN 1 AND 2000),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(created_at))
);
CREATE INDEX support_message_ticket_idx ON ledger.support_message(ticket_id, created_at ASC);

-- ============================================================================
-- 4. Rental Return Redeem-Wipe Settlement
-- ============================================================================

CREATE TABLE ledger.rental_return_settlement (
    assignment_id uuid PRIMARY KEY,
    branch_id uuid NOT NULL REFERENCES ledger.branch,
    device_id text NOT NULL CHECK (length(device_id) BETWEEN 1 AND 120),
    generation bigint NOT NULL CHECK (generation > 0),
    board_addr text CHECK (board_addr IS NULL OR board_addr ~ '^0x[0-9a-f]{40}$'),
    return_evm_addr text CHECK (return_evm_addr IS NULL OR return_evm_addr ~ '^0x[0-9a-f]{40}$'),
    remaining_krwc ledger.units NOT NULL DEFAULT 0,
    usdc_redeemed ledger.units NOT NULL DEFAULT 0,
    redeem_id text REFERENCES ledger.redeem_swap_order(redeem_id),
    wipe_attestation_hex text CHECK (wipe_attestation_hex IS NULL OR (length(wipe_attestation_hex) = 258 AND wipe_attestation_hex ~ '^0x[0-9a-f]+$')),
    wipe_proof_digest text CHECK (wipe_proof_digest IS NULL OR wipe_proof_digest ~ '^0x[0-9a-f]{64}$'),
    state text NOT NULL CHECK (state IN ('pending_sweep', 'swept_8283', 'redeemed_11155111', 'wiped_factory', 'closed')),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at))
);
CREATE INDEX rental_return_branch_idx ON ledger.rental_return_settlement(branch_id, state);
CREATE UNIQUE INDEX rental_return_device_gen_idx ON ledger.rental_return_settlement(branch_id, device_id, generation);

-- Revoke all direct table access from PUBLIC and runtime roles; all access goes via SECURITY DEFINER functions.
REVOKE ALL ON
    ledger.branch_tax_free_policy,
    ledger.order_tax_summary,
    ledger.charge_swap_order,
    ledger.redeem_swap_order,
    ledger.rate_circuit_breaker,
    ledger.support_ticket,
    ledger.support_message,
    ledger.rental_return_settlement
FROM PUBLIC, nu54_p05_commerce, nu54_p05_settlement, nu54_p05_exchange, nu54_p05_support;

-- ============================================================================
-- 5. Instant Tax Refund Functions (Bit-Exact Integer Math)
-- ============================================================================

CREATE FUNCTION ledger.calculate_instant_tax_refund(
    gross_total_ numeric,
    vat10_gross_ numeric,
    eligible_gross_ numeric,
    unit_ numeric,
    enabled_ boolean,
    shop_code_ text,
    eligible_tourist_ boolean,
    min_won_ numeric,
    max_won_ numeric,
    fee_bps_ smallint
)
RETURNS TABLE(
    instant_refund_applied boolean,
    gross_amount numeric,
    eligible_gross_amount numeric,
    supply_amount numeric,
    vat_amount numeric,
    fee_amount numeric,
    deduction_amount numeric,
    net_payable_amount numeric
)
LANGUAGE plpgsql IMMUTABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    supply_vat10 numeric;
    vat_total numeric;
    supply_total numeric;
    supply_elig numeric;
    vat_elig numeric;
    fee_amt numeric := 0;
    deduct_amt numeric := 0;
    applied boolean := false;
    effective_min numeric := coalesce(min_won_, 15000::numeric);
    effective_fee smallint := coalesce(fee_bps_, 0::smallint);
BEGIN
    IF gross_total_ IS NULL OR gross_total_ < 0 OR vat10_gross_ IS NULL OR vat10_gross_ < 0
       OR eligible_gross_ IS NULL OR eligible_gross_ < 0 OR eligible_gross_ > vat10_gross_
       OR vat10_gross_ > gross_total_ OR unit_ IS NULL OR unit_ <= 0 THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid tax calculation inputs';
    END IF;

    supply_vat10 := div(vat10_gross_ * 20 + 11 * unit_, 22 * unit_) * unit_;
    vat_total := vat10_gross_ - supply_vat10;
    supply_total := gross_total_ - vat_total;

    IF enabled_ IS TRUE
       AND shop_code_ IS NOT NULL AND shop_code_ ~ '^[0-9A-Za-z-]{4,40}$'
       AND eligible_tourist_ IS TRUE
       AND effective_min > 0
       AND (max_won_ IS NULL OR max_won_ >= effective_min)
       AND effective_fee BETWEEN 0 AND 2000
       AND eligible_gross_ > 0
       AND eligible_gross_ >= effective_min * unit_
       AND (max_won_ IS NULL OR eligible_gross_ <= max_won_ * unit_)
    THEN
        supply_elig := div(eligible_gross_ * 20 + 11 * unit_, 22 * unit_) * unit_;
        vat_elig := eligible_gross_ - supply_elig;
        IF effective_fee > 0 THEN
            fee_amt := div(vat_elig * effective_fee, 10000 * unit_) * unit_;
        END IF;
        deduct_amt := vat_elig - fee_amt;
        applied := deduct_amt > 0;
    END IF;

    RETURN QUERY SELECT
        applied,
        gross_total_,
        eligible_gross_,
        supply_total,
        vat_total,
        fee_amt,
        deduct_amt,
        gross_total_ - deduct_amt;
END $$;

-- Removing a branch's tax-free designation automatically disables instant tax-free deduction.
CREATE OR REPLACE FUNCTION ledger.set_tax_free_shop(tenant uuid, branch uuid, actor uuid, designation_ text, on_ date, operator_ text)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    PERFORM ledger.require_terminal_operator(tenant, branch, actor);
    IF designation_ IS NULL THEN
        DELETE FROM ledger.branch_tax_free_shop s WHERE s.branch_id = branch;
        IF FOUND THEN
            UPDATE ledger.branch_tax_free_policy p
               SET instant_refund_enabled = false, updated_by = actor, updated_at = clock_timestamp()
             WHERE p.branch_id = branch AND p.instant_refund_enabled;
            INSERT INTO ledger.branch_state_log (branch_id, actor, at, change)
            VALUES (branch, actor, clock_timestamp(), jsonb_build_object('taxFreeShop', NULL::text));
        END IF;
        RETURN ledger.operator_order_state(tenant, branch, actor);
    END IF;
    IF on_ IS NULL OR on_ > ledger.branch_today(branch, clock_timestamp()) OR operator_ IS NULL THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid tax-free shop';
    END IF;
    INSERT INTO ledger.branch_tax_free_shop VALUES (branch, designation_, on_, btrim(operator_), actor, clock_timestamp())
    ON CONFLICT (branch_id) DO UPDATE SET designation = EXCLUDED.designation, designated_on = EXCLUDED.designated_on,
        refund_operator = EXCLUDED.refund_operator, confirmed_by = EXCLUDED.confirmed_by, confirmed_at = EXCLUDED.confirmed_at;
    INSERT INTO ledger.branch_state_log (branch_id, actor, at, change)
    VALUES (branch, actor, clock_timestamp(), jsonb_build_object('taxFreeShop', designation_));
    RETURN ledger.operator_order_state(tenant, branch, actor);
END $$;

CREATE FUNCTION ledger.set_instant_tax_refund_policy(
    tenant uuid,
    branch uuid,
    actor uuid,
    enabled_ boolean,
    min_units_ numeric,
    max_units_ numeric,
    fee_bps_ smallint
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    min_val numeric := coalesce(min_units_, 15000::numeric);
    max_val numeric := coalesce(max_units_, 1000000::numeric);
    fee_val smallint := coalesce(fee_bps_, 0::smallint);
BEGIN
    PERFORM ledger.require_terminal_operator(tenant, branch, actor);
    IF enabled_ IS NULL OR min_val <= 0 OR min_val <> trunc(min_val)
       OR max_val < min_val OR max_val <> trunc(max_val)
       OR fee_val < 0 OR fee_val > 2000 THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid instant tax refund policy';
    END IF;
    IF enabled_ AND NOT EXISTS (SELECT FROM ledger.branch_tax_free_shop s WHERE s.branch_id = branch) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'tax-free shop designation required';
    END IF;
    INSERT INTO ledger.branch_tax_free_policy(branch_id, instant_refund_enabled, min_eligible_units, max_eligible_units, refund_fee_bps, updated_by, updated_at)
    VALUES (branch, enabled_, min_val, max_val, fee_val, actor, clock_timestamp())
    ON CONFLICT (branch_id) DO UPDATE
        SET instant_refund_enabled = EXCLUDED.instant_refund_enabled,
            min_eligible_units = EXCLUDED.min_eligible_units,
            max_eligible_units = EXCLUDED.max_eligible_units,
            refund_fee_bps = EXCLUDED.refund_fee_bps,
            updated_by = EXCLUDED.updated_by,
            updated_at = EXCLUDED.updated_at;
    INSERT INTO ledger.branch_state_log (branch_id, actor, at, change)
    VALUES (branch, actor, clock_timestamp(), jsonb_build_object(
        'instantTaxRefund', jsonb_build_object(
            'enabled', enabled_,
            'minWon', min_val::text,
            'maxWon', max_val::text,
            'feeBps', fee_val
        )
    ));
    RETURN ledger.operator_order_state(tenant, branch, actor);
END $$;

-- Additive update: includes instantTaxRefund when configured; preserves all existing keys.
CREATE OR REPLACE FUNCTION ledger.operator_order_state(tenant uuid, branch uuid, actor uuid) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    PERFORM ledger.require_terminal_operator(tenant, branch, actor);
    RETURN jsonb_build_object(
        'mode', coalesce((SELECT s.mode FROM ledger.branch_order_state s WHERE s.branch_id = branch), 'open'),
        'busyMinutes', (SELECT s.busy_minutes FROM ledger.branch_order_state s WHERE s.branch_id = branch),
        'resumeAt', (SELECT s.resume_note FROM ledger.branch_order_state s WHERE s.branch_id = branch),
        'changedBy', (SELECT s.changed_by FROM ledger.branch_order_state s WHERE s.branch_id = branch),
        'changedAt', (SELECT s.changed_at FROM ledger.branch_order_state s WHERE s.branch_id = branch),
        'today', ledger.branch_today(branch, clock_timestamp()),
        'closedDays', coalesce((SELECT jsonb_agg(jsonb_build_object('day', d.day, 'addedBy', d.added_by, 'addedAt', d.added_at) ORDER BY d.day)
            FROM ledger.branch_closed_day d WHERE d.branch_id = branch AND d.day >= ledger.branch_today(branch, clock_timestamp())), '[]'),
        'soldOut', coalesce((SELECT jsonb_agg(jsonb_build_object('sku', s.sku, 'by', s.marked_by, 'at', s.marked_at) ORDER BY s.sku COLLATE "C")
            FROM ledger.menu_sold_out s WHERE s.branch_id = branch), '[]'),
        'autoKitchen', ledger.branch_auto_kitchen(branch),
        'taxFreeShop', (SELECT jsonb_build_object('designation', t.designation, 'designatedOn', t.designated_on,
            'refundOperator', t.refund_operator, 'by', t.confirmed_by, 'at', t.confirmed_at)
            FROM ledger.branch_tax_free_shop t WHERE t.branch_id = branch),
        'instantTaxRefund', (SELECT jsonb_build_object('enabled', p.instant_refund_enabled,
            'minWon', p.min_eligible_units::text, 'maxWon', p.max_eligible_units::text,
            'feeBps', p.refund_fee_bps, 'by', p.updated_by, 'at', p.updated_at)
            FROM ledger.branch_tax_free_policy p WHERE p.branch_id = branch),
        'log', coalesce((SELECT jsonb_agg(jsonb_build_object('by', l.actor, 'at', l.at, 'change', l.change) ORDER BY l.id DESC)
            FROM (SELECT * FROM ledger.branch_state_log l WHERE l.branch_id = branch ORDER BY l.id DESC LIMIT 20) l), '[]'));
END $$;

-- Helper producing the customer-facing instantTaxRefund object only when shop is designated AND instant refund is enabled.
CREATE FUNCTION ledger.branch_customer_instant_tax_refund(branch uuid) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT jsonb_build_object(
        'enabled', true,
        'minWon', p.min_eligible_units::text,
        'maxWon', p.max_eligible_units::text,
        'feeBps', p.refund_fee_bps
    )
    FROM ledger.branch_tax_free_policy p
    JOIN ledger.branch_tax_free_shop s ON s.branch_id = p.branch_id
    WHERE p.branch_id = branch AND p.instant_refund_enabled
$$;

-- Additive update: omits instantTaxRefund completely (via jsonb_strip_nulls) when disabled.
CREATE OR REPLACE FUNCTION ledger.customer_order_state(tenant uuid, branch uuid, actor uuid) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    PERFORM ledger.commerce_allowed(tenant, branch, actor);
    RETURN jsonb_strip_nulls(jsonb_build_object(
        'mode', CASE WHEN EXISTS (SELECT FROM ledger.branch_closed_day d WHERE d.branch_id = branch
                                    AND d.day = ledger.branch_today(branch, clock_timestamp())) THEN 'closed'
                     ELSE coalesce((SELECT s.mode FROM ledger.branch_order_state s WHERE s.branch_id = branch), 'open') END,
        'busyMinutes', (SELECT s.busy_minutes FROM ledger.branch_order_state s WHERE s.branch_id = branch),
        'resumeAt', (SELECT s.resume_note FROM ledger.branch_order_state s WHERE s.branch_id = branch),
        'autoKitchen', CASE WHEN ledger.branch_auto_kitchen(branch) THEN true END,
        'taxFreeShop', (SELECT t.designation FROM ledger.branch_tax_free_shop t WHERE t.branch_id = branch),
        'instantTaxRefund', ledger.branch_customer_instant_tax_refund(branch),
        'soldOut', (SELECT jsonb_agg(s.sku ORDER BY s.sku COLLATE "C") FROM ledger.menu_sold_out s WHERE s.branch_id = branch)));
END $$;

-- Keep public_menu_window.state 100% consistent with customer_order_state.
CREATE OR REPLACE FUNCTION ledger.public_menu_window(branch_ uuid, page_ integer)
RETURNS TABLE(snapshot_version bigint, items jsonb, options jsonb, photos jsonb, state jsonb, label text)
LANGUAGE plpgsql STABLE SECURITY DEFINER ROWS 1 SET search_path = pg_catalog, pg_temp AS $menu$
DECLARE newest bigint; live boolean; name_ text;
BEGIN
    IF page_ IS NULL OR page_ < 0 OR page_ > 32767 THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid page';
    END IF;
    SELECT l.label INTO name_ FROM ledger.operator_branch_label l WHERE l.branch_id = branch_;
    IF name_ IS NULL OR NOT ledger.store_page_published(branch_) THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'no such store';
    END IF;
    IF EXISTS (SELECT FROM ledger.catalog_pricing p WHERE p.branch_id = branch_) THEN
        SELECT max(m.version) INTO newest FROM ledger.menu_release m WHERE m.branch_id = branch_;
    ELSE
        SELECT max(m.version) INTO newest FROM ledger.menu_release m WHERE m.branch_id = branch_
            AND m.published_at <= statement_timestamp() AND m.expires_at > statement_timestamp();
    END IF;
    -- On sale now, as migration 128 decided: the release's own dates and the hours of its price list.
    -- A paused store or a closed day keeps its rows; the state beside them says so.
    live := EXISTS (SELECT FROM ledger.menu_release m WHERE m.branch_id = branch_ AND m.version = newest
            AND m.published_at <= statement_timestamp() AND m.expires_at > statement_timestamp())
        AND coalesce((SELECT (statement_timestamp() AT TIME ZONE (p.hours->>'zone'))::time >= (p.hours->>'opens')::time
                         AND (statement_timestamp() AT TIME ZONE (p.hours->>'zone'))::time < (p.hours->>'closes')::time
                        FROM ledger.catalog_pricing p WHERE p.branch_id = branch_ AND p.version = newest), true);
    RETURN QUERY
    WITH prices AS MATERIALIZED (
        SELECT m.version, m.expires_at, p.sku, p.option_key, p.label AS name, p.asset_ref, p.unit_price::numeric AS unit_price,
               least(coalesce(s.available, 0), item.available) AS available, coalesce(s.available, 0) AS sku_available,
               (SELECT CASE WHEN e.row->'required' = 'true'::jsonb
                           THEN coalesce(nullif(e.row->'metadata', 'null'::jsonb), '{}'::jsonb) || '{"optionRequired":true}'::jsonb
                           ELSE e.row->'metadata' END
                  FROM jsonb_array_elements(c.breakdown) e(row)
                 WHERE e.row->>'sku' = p.sku AND e.row->>'option' = p.option_key) AS metadata,
               CASE WHEN k.category_key IS NOT NULL
                    THEN jsonb_build_object('key', k.category_key, 'sortOrder', k.sort_order, 'labels', k.labels) END AS category
          FROM ledger.menu_release m JOIN ledger.price p USING (branch_id, version)
          LEFT JOIN ledger.stock s ON s.branch_id = branch_ AND s.sku = p.sku
          LEFT JOIN ledger.catalog_pricing c ON c.branch_id = branch_ AND c.version = m.version
          LEFT JOIN ledger.catalog_option_stock item ON (item.branch_id, item.sku, item.option_key) = (branch_, p.sku, p.option_key)
          LEFT JOIN ledger.menu_sku_category sc ON (sc.branch_id, sc.version, sc.sku) = (branch_, m.version, p.sku)
          LEFT JOIN ledger.menu_category k ON (k.branch_id, k.version, k.category_key) = (sc.branch_id, sc.version, sc.category_key)
         WHERE live AND m.branch_id = branch_ AND m.version = newest
         ORDER BY p.sku, p.option_key LIMIT 50 OFFSET page_ * 50
    ), page AS (
        SELECT CASE WHEN live AND EXISTS (SELECT FROM ledger.price p WHERE p.branch_id = branch_ AND p.version = newest) THEN newest END AS version,
               coalesce((SELECT jsonb_agg(jsonb_build_object('version', p.version, 'expiresAt', p.expires_at, 'sku', p.sku,
                   'optionKey', p.option_key, 'label', p.name, 'asset', p.asset_ref, 'unitPrice', p.unit_price::text,
                   'available', CASE WHEN p.available > 0 THEN 1000 ELSE 0 END,
                   'skuAvailable', CASE WHEN p.sku_available > 0 THEN 1000 ELSE 0 END, 'metadata', p.metadata, 'category', p.category)
                   ORDER BY p.sku, p.option_key) FROM prices p), '[]'::jsonb) AS rows
    )
    SELECT page.version, page.rows,
        coalesce((SELECT jsonb_agg(jsonb_build_object('sku', o.sku, 'groups', (
            SELECT jsonb_agg(jsonb_build_object('key', g->'key', 'labels', g->'labels', 'values', (
                SELECT jsonb_agg(jsonb_build_object('key', v->'key', 'labels', v->'labels') ORDER BY place)
                FROM jsonb_array_elements(g->'values') WITH ORDINALITY x(v, place))) ORDER BY seq)
            FROM jsonb_array_elements(o.groups) WITH ORDINALITY y(g, seq))) ORDER BY o.sku COLLATE "C")
          FROM ledger.menu_sku_options o WHERE o.branch_id = branch_ AND o.version = page.version
           AND o.sku IN (SELECT item->>'sku' FROM jsonb_array_elements(page.rows) item)), '[]'::jsonb),
        coalesce((SELECT jsonb_agg(jsonb_build_object('sku', s.sku, 'photo', s.digest, 'thumb', p.thumb_digest) ORDER BY s.sku COLLATE "C")
          FROM ledger.menu_sku_photo s JOIN ledger.menu_photo p USING (branch_id, digest)
         WHERE s.branch_id = branch_ AND s.version = page.version
           AND s.sku IN (SELECT item->>'sku' FROM jsonb_array_elements(page.rows) item)), '[]'::jsonb),
        jsonb_strip_nulls(jsonb_build_object(
            'mode', CASE WHEN EXISTS (SELECT FROM ledger.branch_closed_day d WHERE d.branch_id = branch_
                                        AND d.day = ledger.branch_today(branch_, clock_timestamp())) THEN 'closed'
                         ELSE coalesce((SELECT s.mode FROM ledger.branch_order_state s WHERE s.branch_id = branch_), 'open') END,
            'busyMinutes', (SELECT s.busy_minutes FROM ledger.branch_order_state s WHERE s.branch_id = branch_),
            'resumeAt', (SELECT s.resume_note FROM ledger.branch_order_state s WHERE s.branch_id = branch_),
            'autoKitchen', CASE WHEN ledger.branch_auto_kitchen(branch_) THEN true END,
            'taxFreeShop', (SELECT t.designation FROM ledger.branch_tax_free_shop t WHERE t.branch_id = branch_),
            'instantTaxRefund', ledger.branch_customer_instant_tax_refund(branch_),
            'soldOut', (SELECT jsonb_agg(s.sku ORDER BY s.sku COLLATE "C") FROM ledger.menu_sold_out s WHERE s.branch_id = branch_))),
        name_
    FROM page;
END
$menu$;

CREATE FUNCTION ledger.format_order_tax_summary(row_ ledger.order_tax_summary) RETURNS jsonb
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog, pg_temp AS $$
    SELECT jsonb_strip_nulls(jsonb_build_object(
        'saleId', row_.sale_id,
        'instantRefundApplied', row_.instant_refund_applied,
        'taxFreeShopCode', row_.tax_free_shop_code,
        'grossTotal', row_.gross_amount::text,
        'eligibleGross', row_.eligible_gross_amount::text,
        'supplyAmount', row_.supply_amount::text,
        'vatAmount', row_.vat_amount::text,
        'feeAmount', row_.fee_amount::text,
        'taxRefundDeduction', row_.deduction_amount::text,
        'netPayable', row_.net_payable_amount::text,
        'countryCode', row_.tourist_country,
        'passportDigest', CASE WHEN row_.passport_digest IS NOT NULL THEN '0x' || encode(row_.passport_digest, 'hex') END,
        'auditStatus', row_.audit_status
    ))
$$;

-- Reserve an order with optional tourist tax-free declaration. When tourist_tax is NULL,
-- delegates directly to ledger.reserve_order (preserving all existing behavior 100%).
-- When tourist_tax is supplied, computes exact VAT deduction atomically and locks netPayable into ledger.sale.amount.
CREATE FUNCTION ledger.reserve_order_v3(
    tenant uuid,
    branch uuid,
    actor uuid,
    request_key uuid,
    origin_ text,
    origin_ref_ uuid,
    menu_ bigint,
    asset_ text,
    lines jsonb,
    role_ text,
    tourist_tax jsonb
)
RETURNS TABLE(sale_id uuid, tax_breakdown jsonb)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    actor_grant ledger.commerce_grant := ledger.commerce_allowed(tenant, branch, actor);
    policy ledger.command_rule;
    published ledger.menu_release;
    prior ledger.command_receipt;
    existing ledger.sale;
    checkout ledger.order_checkout;
    existing_tax ledger.order_tax_summary;
    hold_until timestamptz;
    order_ uuid;
    intent bytea;
    normalized jsonb;
    gross_ numeric;
    vat10_gross_ numeric;
    eligible_gross_ numeric;
    priced integer;
    held record;
    shop_code_ text;
    tf_policy ledger.branch_tax_free_policy;
    is_won_ boolean;
    unit_ numeric;
    tourist_eligible_ boolean := false;
    tourist_country_ text;
    passport_hex_ text;
    passport_bytes_ bytea;
    calc record;
    tax_row ledger.order_tax_summary;
BEGIN
    IF tourist_tax IS NULL THEN
        order_ := ledger.reserve_order(tenant, branch, actor, request_key, origin_, origin_ref_, menu_, asset_, lines, role_);
        SELECT * INTO existing_tax FROM ledger.order_tax_summary t WHERE t.sale_id = order_;
        IF FOUND THEN
            RETURN QUERY SELECT order_, ledger.format_order_tax_summary(existing_tax);
        ELSE
            RETURN QUERY SELECT order_, NULL::jsonb;
        END IF;
        RETURN;
    END IF;

    IF role_ IS DISTINCT FROM actor_grant.role_code OR origin_ NOT IN ('pos', 'menu') OR (actor_grant.role_code = 'customer' AND origin_ <> 'menu') OR
       (actor_grant.role_code = 'terminal' AND actor_grant.terminal_mode <> origin_) THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'order scope denied';
    END IF;
    IF request_key IS NULL OR origin_ref_ IS NULL OR lines IS NULL OR asset_ IS NULL OR asset_ !~ '^0x[0-9a-f]{40}$'
       OR jsonb_typeof(tourist_tax) <> 'object' THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid order';
    END IF;

    IF jsonb_typeof(tourist_tax->'eligible') <> 'boolean' THEN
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
    passport_bytes_ := decode(substr(passport_hex_, 3), 'hex');

    normalized := ledger.canonical_order_lines(lines);
    intent := sha256(convert_to(jsonb_build_array(
        'reserve-order-v3', tenant, branch, origin_, origin_ref_, menu_, asset_, normalized,
        tourist_eligible_, tourist_country_, passport_hex_
    )::text, 'UTF8'));

    PERFORM pg_advisory_xact_lock(hashtextextended(branch::text || actor::text || 'create_sale' || request_key::text, 0));
    SELECT * INTO prior FROM ledger.command_receipt r WHERE r.branch_id = branch AND r.scope_ref = actor
      AND r.operation = 'create_sale' AND r.request_key = reserve_order_v3.request_key;
    IF FOUND THEN
        IF prior.intent_digest <> intent THEN RAISE EXCEPTION USING ERRCODE = 'P0501', MESSAGE = 'request conflict'; END IF;
        IF prior.retire_after <= statement_timestamp() THEN RAISE EXCEPTION USING ERRCODE = 'P0502', MESSAGE = 'request expired'; END IF;
        SELECT * INTO existing_tax FROM ledger.order_tax_summary t WHERE t.sale_id = prior.result_ref;
        RETURN QUERY SELECT prior.result_ref, CASE WHEN FOUND THEN ledger.format_order_tax_summary(existing_tax) END;
        RETURN;
    END IF;

    PERFORM pg_advisory_xact_lock(hashtextextended(branch::text || origin_ || origin_ref_::text, 1));
    SELECT * INTO existing FROM ledger.sale s WHERE s.branch_id = branch AND s.origin = origin_ AND s.origin_ref = origin_ref_ FOR UPDATE;
    IF FOUND THEN
        SELECT * INTO checkout FROM ledger.order_checkout c
          WHERE c.sale_id = existing.id AND c.creator = actor AND c.intent_digest = intent;
        IF NOT FOUND THEN RAISE EXCEPTION USING ERRCODE = 'P0501', MESSAGE = 'request conflict'; END IF;
        IF checkout.expires_at <= clock_timestamp() THEN
            RAISE EXCEPTION USING ERRCODE = 'P0502', MESSAGE = 'request expired';
        END IF;
        INSERT INTO ledger.command_receipt
          VALUES (branch, actor, 'create_sale', request_key, checkout.intent_digest, existing.id, statement_timestamp(), checkout.expires_at);
        SELECT * INTO existing_tax FROM ledger.order_tax_summary t WHERE t.sale_id = existing.id;
        RETURN QUERY SELECT existing.id, CASE WHEN FOUND THEN ledger.format_order_tax_summary(existing_tax) END;
        RETURN;
    END IF;

    PERFORM pg_advisory_xact_lock_shared(hashtextextended(branch::text || 'operator-catalog', 0));
    IF EXISTS (SELECT 1 FROM ledger.catalog_pricing p WHERE p.branch_id = branch) AND (
       menu_ IS DISTINCT FROM (SELECT max(m.version) FROM ledger.menu_release m WHERE m.branch_id = branch)
       OR NOT ledger.catalog_is_open(branch, menu_, clock_timestamp())
    ) THEN
        RAISE EXCEPTION USING ERRCODE = 'P0702', MESSAGE = 'stale or closed menu';
    END IF;
    SELECT * INTO policy FROM ledger.command_rule c WHERE c.branch_id = branch FOR SHARE;
    IF NOT FOUND THEN RAISE EXCEPTION USING ERRCODE = 'P0503', MESSAGE = 'order policy unavailable'; END IF;
    SELECT * INTO published FROM ledger.menu_release m WHERE m.branch_id = branch AND m.version = menu_
      AND m.published_at <= statement_timestamp() AND m.expires_at > statement_timestamp() FOR SHARE;
    IF NOT FOUND THEN RAISE EXCEPTION USING ERRCODE = 'P0702', MESSAGE = 'stale menu'; END IF;
    hold_until := LEAST(published.expires_at, statement_timestamp() + policy.receipt_window, actor_grant.valid_until);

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

    IF priced <> jsonb_array_length(normalized) THEN
        RAISE EXCEPTION USING ERRCODE = 'P0702', MESSAGE = 'price version mismatch';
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

    FOR held IN SELECT x.sku, sum(x.quantity)::bigint AS quantity
        FROM jsonb_to_recordset(normalized) x(sku text, quantity bigint)
        GROUP BY x.sku ORDER BY x.sku COLLATE "C"
    LOOP
        UPDATE ledger.stock s SET available = s.available - held.quantity
         WHERE s.branch_id = branch AND s.sku = held.sku AND s.available >= held.quantity;
        IF NOT FOUND THEN
            RAISE EXCEPTION USING ERRCODE = 'P0701', MESSAGE = 'insufficient stock',
                DETAIL = jsonb_build_object('sku', held.sku)::text;
        END IF;
    END LOOP;

    INSERT INTO ledger.sale(branch_id, origin, origin_ref, asset_ref, amount)
      VALUES (branch, origin_, origin_ref_, asset_, calc.net_payable_amount) RETURNING id INTO order_;
    INSERT INTO ledger.order_checkout VALUES (order_, branch, actor, menu_, hold_until, intent);
    INSERT INTO ledger.order_line
      SELECT order_, branch, menu_, p.sku, p.option_key, x.quantity, p.unit_price
      FROM jsonb_to_recordset(normalized) x(sku text, option_key text, quantity bigint)
      JOIN ledger.price p ON p.branch_id = branch AND p.version = menu_ AND p.sku = x.sku AND p.option_key = x.option_key
      ORDER BY p.sku COLLATE "C", p.option_key COLLATE "C";

    INSERT INTO ledger.order_tax_summary(
        sale_id, branch_id, instant_refund_applied, tax_free_shop_code,
        gross_amount, eligible_gross_amount, supply_amount, vat_amount,
        fee_amount, deduction_amount, net_payable_amount,
        tourist_country, passport_digest, audit_status
    ) VALUES (
        order_, branch, calc.instant_refund_applied, shop_code_,
        calc.gross_amount, calc.eligible_gross_amount, calc.supply_amount, calc.vat_amount,
        calc.fee_amount, calc.deduction_amount, calc.net_payable_amount,
        tourist_country_, passport_bytes_,
        CASE WHEN calc.instant_refund_applied THEN 'deducted' ELSE 'none' END
    ) RETURNING * INTO tax_row;

    INSERT INTO ledger.command_receipt
      VALUES (branch, actor, 'create_sale', request_key, intent, order_, statement_timestamp(), hold_until);

    RETURN QUERY SELECT order_, ledger.format_order_tax_summary(tax_row);
END $$;

CREATE FUNCTION ledger.order_tax_breakdown(tenant uuid, branch uuid, actor uuid, sale_ uuid) RETURNS jsonb
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    tax_row ledger.order_tax_summary;
BEGIN
    PERFORM ledger.commerce_allowed(tenant, branch, actor);
    SELECT * INTO tax_row FROM ledger.order_tax_summary t WHERE t.branch_id = branch AND t.sale_id = sale_;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    RETURN ledger.format_order_tax_summary(tax_row);
END $$;

-- ============================================================================
-- 6. Exchange Engine Persistence Functions
-- ============================================================================

CREATE FUNCTION ledger.upsert_charge_swap_order(
    deposit_id_ text,
    board_addr_ text,
    payer_addr_ text,
    usdc_amount_ numeric,
    won_amount_ numeric,
    rate_ numeric,
    quote_expiry_ timestamptz,
    quoter_sig_ text,
    quote_payload_ jsonb,
    state_ text
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    rec ledger.charge_swap_order;
BEGIN
    INSERT INTO ledger.charge_swap_order(
        deposit_id, board_addr, payer_addr, usdc_amount, won_amount, rate,
        quote_expiry, quoter_sig, quote_payload, state, created_at, updated_at
    ) VALUES (
        lower(deposit_id_), lower(board_addr_), lower(payer_addr_), usdc_amount_, won_amount_, rate_,
        quote_expiry_, quoter_sig_, coalesce(quote_payload_, '{}'::jsonb), state_, clock_timestamp(), clock_timestamp()
    )
    ON CONFLICT (deposit_id) DO UPDATE
        SET state = EXCLUDED.state,
            updated_at = clock_timestamp()
    RETURNING * INTO rec;
    RETURN to_jsonb(rec);
END $$;

CREATE FUNCTION ledger.update_charge_swap_state(
    deposit_id_ text,
    state_ text,
    tx_hash_11155111_ text,
    tx_hash_8283_ text,
    witness_block_hash_ text,
    error_reason_ text
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    rec ledger.charge_swap_order;
BEGIN
    UPDATE ledger.charge_swap_order c
       SET state = state_,
           tx_hash_11155111 = coalesce(lower(tx_hash_11155111_), c.tx_hash_11155111),
           tx_hash_8283 = coalesce(lower(tx_hash_8283_), c.tx_hash_8283),
           witness_block_hash = coalesce(lower(witness_block_hash_), c.witness_block_hash),
           error_reason = error_reason_,
           updated_at = clock_timestamp()
     WHERE c.deposit_id = lower(deposit_id_)
     RETURNING * INTO rec;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    RETURN to_jsonb(rec);
END $$;

CREATE FUNCTION ledger.get_charge_swap_order(deposit_id_ text) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT to_jsonb(c) FROM ledger.charge_swap_order c WHERE c.deposit_id = lower(deposit_id_)
$$;

CREATE FUNCTION ledger.list_charge_swap_orders(limit_ integer) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT coalesce(jsonb_agg(to_jsonb(c) ORDER BY c.created_at DESC), '[]'::jsonb)
      FROM (SELECT * FROM ledger.charge_swap_order ORDER BY created_at DESC LIMIT greatest(1, least(coalesce(limit_, 100), 500))) c
$$;

CREATE FUNCTION ledger.upsert_redeem_swap_order(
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
        SET state = EXCLUDED.state,
            updated_at = clock_timestamp()
    RETURNING * INTO rec;
    RETURN to_jsonb(rec);
END $$;

CREATE FUNCTION ledger.update_redeem_swap_state(
    redeem_id_ text,
    state_ text,
    tx_hash_8283_ text,
    tx_hash_11155111_ text,
    witness_block_hash_ text,
    error_reason_ text
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    rec ledger.redeem_swap_order;
BEGIN
    UPDATE ledger.redeem_swap_order r
       SET state = state_,
           tx_hash_8283 = coalesce(lower(tx_hash_8283_), r.tx_hash_8283),
           tx_hash_11155111 = coalesce(lower(tx_hash_11155111_), r.tx_hash_11155111),
           witness_block_hash = coalesce(lower(witness_block_hash_), r.witness_block_hash),
           error_reason = error_reason_,
           updated_at = clock_timestamp()
     WHERE r.redeem_id = lower(redeem_id_)
     RETURNING * INTO rec;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    RETURN to_jsonb(rec);
END $$;

CREATE FUNCTION ledger.get_redeem_swap_order(redeem_id_ text) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT to_jsonb(r) FROM ledger.redeem_swap_order r WHERE r.redeem_id = lower(redeem_id_)
$$;

CREATE FUNCTION ledger.list_redeem_swap_orders(limit_ integer) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT coalesce(jsonb_agg(to_jsonb(r) ORDER BY r.created_at DESC), '[]'::jsonb)
      FROM (SELECT * FROM ledger.redeem_swap_order ORDER BY created_at DESC LIMIT greatest(1, least(coalesce(limit_, 100), 500))) r
$$;

CREATE FUNCTION ledger.set_rate_circuit_breaker(
    provider_addr_ text,
    baseline_rate_ numeric,
    current_rate_ numeric,
    deviation_bps_ integer,
    tripped_ boolean,
    tripped_reason_ text
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    rec ledger.rate_circuit_breaker;
BEGIN
    INSERT INTO ledger.rate_circuit_breaker(provider_addr, baseline_rate, current_rate, deviation_bps, tripped, tripped_reason, updated_at)
    VALUES (lower(provider_addr_), baseline_rate_, current_rate_, deviation_bps_, tripped_, tripped_reason_, clock_timestamp())
    ON CONFLICT (provider_addr) DO UPDATE
        SET baseline_rate = EXCLUDED.baseline_rate,
            current_rate = EXCLUDED.current_rate,
            deviation_bps = EXCLUDED.deviation_bps,
            tripped = EXCLUDED.tripped,
            tripped_reason = EXCLUDED.tripped_reason,
            updated_at = clock_timestamp()
    RETURNING * INTO rec;
    RETURN to_jsonb(rec);
END $$;

CREATE FUNCTION ledger.get_rate_circuit_breaker(provider_addr_ text) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT to_jsonb(b) FROM ledger.rate_circuit_breaker b WHERE b.provider_addr = lower(provider_addr_)
$$;

CREATE FUNCTION ledger.exchange_pair_completed(payer_addr_ text, board_addr_ text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT EXISTS (
        SELECT 1 FROM ledger.charge_swap_order c
         WHERE c.payer_addr = lower(payer_addr_)
           AND c.board_addr = lower(board_addr_)
           AND c.state IN ('won_paid', 'completed')
    )
$$;

CREATE FUNCTION ledger.exchange_daily_usage(board_addr_ text, payer_addr_ text)
RETURNS TABLE(board_won numeric, payer_won numeric, total_won numeric)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT
        coalesce(sum(CASE WHEN c.board_addr = lower(board_addr_) THEN c.won_amount ELSE 0 END), 0),
        coalesce(sum(CASE WHEN c.payer_addr = lower(payer_addr_) THEN c.won_amount ELSE 0 END), 0),
        coalesce(sum(c.won_amount), 0)
    FROM ledger.charge_swap_order c
    WHERE c.created_at >= clock_timestamp() - interval '24 hours'
      AND c.state NOT IN ('failed', 'refunded')
$$;

-- ============================================================================
-- 7. Support Escalation Queue Functions
-- ============================================================================

CREATE FUNCTION ledger.escalate_support_ticket(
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
        SELECT * INTO existing FROM ledger.support_ticket t WHERE t.p09_escalation_ref = p09_ref_;
        IF FOUND THEN
            RETURN ledger.get_support_ticket(existing.id);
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

    RETURN ledger.get_support_ticket(created.id);
END $$;

CREATE FUNCTION ledger.get_support_ticket(ticket_id_ uuid) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT jsonb_build_object(
        'id', t.id,
        'sourceProduct', t.source_product,
        'escalationRef', t.p09_escalation_ref,
        'branchId', t.branch_id,
        'saleId', t.sale_id,
        'bookingRef', t.booking_ref,
        'boardAddr', t.board_addr,
        'subjectAlias', t.subject_alias,
        'category', t.category,
        'severity', t.severity,
        'status', t.status,
        'resolutionPlaybook', t.resolution_playbook,
        'assignedOperator', t.assigned_operator,
        'contextSnapshot', t.context_snapshot,
        'createdAt', t.created_at,
        'updatedAt', t.updated_at,
        'messages', coalesce((
            SELECT jsonb_agg(jsonb_build_object(
                'id', m.id,
                'senderRole', m.sender_role,
                'body', m.body,
                'createdAt', m.created_at
            ) ORDER BY m.created_at ASC, m.id ASC)
            FROM ledger.support_message m WHERE m.ticket_id = t.id
        ), '[]'::jsonb)
    )
    FROM ledger.support_ticket t WHERE t.id = ticket_id_
$$;

CREATE FUNCTION ledger.list_support_tickets(status_ text, branch_ uuid, limit_ integer) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT coalesce(jsonb_agg(ledger.get_support_ticket(t.id) ORDER BY t.created_at DESC), '[]'::jsonb)
    FROM (
        SELECT id, created_at FROM ledger.support_ticket
        WHERE (status_ IS NULL OR status = status_)
          AND (branch_ IS NULL OR branch_id = branch_)
        ORDER BY created_at DESC
        LIMIT greatest(1, least(coalesce(limit_, 100), 200))
    ) t
$$;

CREATE FUNCTION ledger.act_support_ticket(
    ticket_id_ uuid,
    actor_ uuid,
    action_ text,
    body_ text,
    playbook_ text,
    assigned_ uuid
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    rec ledger.support_ticket;
    next_status text;
BEGIN
    SELECT * INTO rec FROM ledger.support_ticket t WHERE t.id = ticket_id_ FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION USING ERRCODE = 'P0002', MESSAGE = 'support ticket not found';
    END IF;
    CASE action_
        WHEN 'assign' THEN
            next_status := CASE WHEN rec.status = 'open' THEN 'in_progress' ELSE rec.status END;
            UPDATE ledger.support_ticket
               SET assigned_operator = coalesce(assigned_, actor_),
                   status = next_status,
                   updated_at = clock_timestamp()
             WHERE id = ticket_id_;
        WHEN 'triage' THEN
            UPDATE ledger.support_ticket
               SET assigned_operator = coalesce(assigned_, assigned_operator, actor_),
                   status = 'triaging',
                   resolution_playbook = coalesce(playbook_, resolution_playbook),
                   updated_at = clock_timestamp()
             WHERE id = ticket_id_;
        WHEN 'reply' THEN
            IF body_ IS NULL OR length(btrim(body_)) = 0 THEN
                RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'reply body required';
            END IF;
            UPDATE ledger.support_ticket
               SET assigned_operator = coalesce(assigned_operator, actor_),
                   status = CASE WHEN status = 'open' THEN 'in_progress' ELSE status END,
                   updated_at = clock_timestamp()
             WHERE id = ticket_id_;
        WHEN 'resolve' THEN
            UPDATE ledger.support_ticket
               SET assigned_operator = coalesce(assigned_operator, actor_),
                   status = 'resolved',
                   resolution_playbook = coalesce(playbook_, resolution_playbook),
                   updated_at = clock_timestamp()
             WHERE id = ticket_id_;
        WHEN 'close' THEN
            UPDATE ledger.support_ticket
               SET status = 'closed',
                   resolution_playbook = coalesce(playbook_, resolution_playbook),
                   updated_at = clock_timestamp()
             WHERE id = ticket_id_;
        ELSE
            RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid ticket action';
    END CASE;

    IF body_ IS NOT NULL AND length(btrim(body_)) > 0 THEN
        INSERT INTO ledger.support_message(ticket_id, sender_role, body, created_at)
        VALUES (ticket_id_, 'operator', btrim(body_), clock_timestamp());
    END IF;

    RETURN ledger.get_support_ticket(ticket_id_);
END $$;

-- ============================================================================
-- 8. Rental Return Redeem-Wipe Settlement Functions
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
    state_ text
)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    rec ledger.rental_return_settlement;
BEGIN
    INSERT INTO ledger.rental_return_settlement(
        assignment_id, branch_id, device_id, generation, board_addr, return_evm_addr,
        remaining_krwc, usdc_redeemed, redeem_id, wipe_attestation_hex, wipe_proof_digest,
        state, updated_at
    ) VALUES (
        assignment_id_, branch_, device_, generation_, lower(board_addr_), lower(return_evm_addr_),
        coalesce(remaining_krwc_, 0), coalesce(usdc_redeemed_, 0), lower(redeem_id_),
        lower(wipe_attestation_hex_), lower(wipe_proof_digest_), state_, clock_timestamp()
    )
    ON CONFLICT (assignment_id) DO UPDATE
        SET return_evm_addr = coalesce(EXCLUDED.return_evm_addr, ledger.rental_return_settlement.return_evm_addr),
            remaining_krwc = EXCLUDED.remaining_krwc,
            usdc_redeemed = EXCLUDED.usdc_redeemed,
            redeem_id = coalesce(EXCLUDED.redeem_id, ledger.rental_return_settlement.redeem_id),
            wipe_attestation_hex = coalesce(EXCLUDED.wipe_attestation_hex, ledger.rental_return_settlement.wipe_attestation_hex),
            wipe_proof_digest = coalesce(EXCLUDED.wipe_proof_digest, ledger.rental_return_settlement.wipe_proof_digest),
            state = EXCLUDED.state,
            updated_at = clock_timestamp()
    RETURNING * INTO rec;
    RETURN to_jsonb(rec);
END $$;

CREATE FUNCTION ledger.get_rental_return_settlement(branch_ uuid, device_ text, generation_ bigint) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT to_jsonb(r)
      FROM ledger.rental_return_settlement r
     WHERE r.branch_id = branch_ AND r.device_id = device_
       AND (generation_ IS NULL OR r.generation = generation_)
     ORDER BY r.generation DESC
     LIMIT 1
$$;

CREATE FUNCTION ledger.list_rental_return_settlements(branch_ uuid, limit_ integer) RETURNS jsonb
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
    SELECT coalesce(jsonb_agg(to_jsonb(r) ORDER BY r.updated_at DESC), '[]'::jsonb)
      FROM (
          SELECT * FROM ledger.rental_return_settlement
          WHERE branch_ IS NULL OR branch_id = branch_
          ORDER BY updated_at DESC
          LIMIT greatest(1, least(coalesce(limit_, 100), 200))
      ) r
$$;

-- ============================================================================
-- 9. Function Execution Permissions (Least-Privilege)
-- ============================================================================

REVOKE ALL ON FUNCTION
    ledger.calculate_instant_tax_refund(numeric, numeric, numeric, numeric, boolean, text, boolean, numeric, numeric, smallint),
    ledger.set_instant_tax_refund_policy(uuid, uuid, uuid, boolean, numeric, numeric, smallint),
    ledger.branch_customer_instant_tax_refund(uuid),
    ledger.format_order_tax_summary(ledger.order_tax_summary),
    ledger.reserve_order_v3(uuid, uuid, uuid, uuid, text, uuid, bigint, text, jsonb, text, jsonb),
    ledger.order_tax_breakdown(uuid, uuid, uuid, uuid),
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
    ledger.get_rental_return_settlement(uuid, text, bigint),
    ledger.list_rental_return_settlements(uuid, integer)
FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
    ledger.calculate_instant_tax_refund(numeric, numeric, numeric, numeric, boolean, text, boolean, numeric, numeric, smallint),
    ledger.set_instant_tax_refund_policy(uuid, uuid, uuid, boolean, numeric, numeric, smallint),
    ledger.reserve_order_v3(uuid, uuid, uuid, uuid, text, uuid, bigint, text, jsonb, text, jsonb),
    ledger.order_tax_breakdown(uuid, uuid, uuid, uuid)
TO nu54_p05_commerce;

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
TO nu54_p05_exchange, nu54_p05_commerce;

GRANT EXECUTE ON FUNCTION
    ledger.escalate_support_ticket(text, uuid, uuid, uuid, uuid, text, text, text, text, text, jsonb),
    ledger.get_support_ticket(uuid),
    ledger.list_support_tickets(text, uuid, integer),
    ledger.act_support_ticket(uuid, uuid, text, text, text, uuid)
TO nu54_p05_support, nu54_p05_commerce;

GRANT EXECUTE ON FUNCTION
    ledger.upsert_rental_return_settlement(uuid, uuid, text, bigint, text, text, numeric, numeric, text, text, text, text),
    ledger.get_rental_return_settlement(uuid, text, bigint),
    ledger.list_rental_return_settlements(uuid, integer)
TO nu54_p05_settlement, nu54_p05_commerce;
