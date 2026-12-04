-- 025_charge_exchange_strict_views.sql (View/function-only additive hardening over 001..024)
-- 1. Restricts SECURITY DEFINER function search_path strictly to pg_catalog (removing temp schema).
-- 2. Tightens dual-chain exchange views so recorded secondary-chain heights fail closed when
--    secondary chain_watermark rows are missing or unfinalized (preserving single-chain legacy
--    fixtures that have no watermarks and non-exchange manifest_ref).

ALTER FUNCTION chainview.upsert_chain_watermark(bigint, text, bigint, text)
    SET search_path = pg_catalog;

ALTER FUNCTION chainview.bootstrap_exchange_stream(uuid, uuid, text, text, bigint, text)
    SET search_path = pg_catalog;

CREATE OR REPLACE VIEW chainview.active_exchange_summary WITH (security_barrier = true) AS
SELECT
    d.chain_id::text AS chain_ref,
    d.chain_id,
    d.contract_ref,
    d.deposit_id,
    d.board_addr,
    d.payer_addr,
    d.usdc_amount,
    d.remaining_usdc,
    d.won_amount,
    d.rate,
    d.state,
    d.contest_until,
    CASE
        WHEN d.block_height_8283 IS NOT NULL
             AND (w8283.finalized_height IS NULL OR w8283.finalized_height < d.block_height_8283)
        THEN false
        ELSE d.won_paid
    END AS won_paid,
    CASE
        WHEN d.block_height_8283 IS NOT NULL
             AND (w8283.finalized_height IS NULL OR w8283.finalized_height < d.block_height_8283)
        THEN NULL
        ELSE d.won_paid_tx_hash
    END AS won_paid_tx_hash,
    d.won_block_hash,
    d.tx_hash,
    d.log_index,
    d.block_height,
    d.block_height_8283,
    d.block_height_11155111
FROM chainview.exchange_deposit_fact d
JOIN chainview.read_target t ON t.generation_id = d.generation_id
JOIN chainview.generation g ON g.id = d.generation_id
JOIN chainview.stream s ON s.id = t.stream_id
LEFT JOIN chainview.chain_watermark w ON w.chain_id = d.chain_id
LEFT JOIN chainview.chain_watermark w8283 ON w8283.chain_id = 8283
LEFT JOIN chainview.chain_watermark w11155111 ON w11155111.chain_id = 11155111
WHERE g.state = 'ready'
    AND (
        (w.chain_id IS NOT NULL AND d.block_height <= w.finalized_height)
        OR (
            w.chain_id IS NULL
            AND s.manifest_ref <> 'nu54-charge-exchange-v3.1'
            AND d.block_height <= g.finalized_height
        )
    )
    AND (
        d.block_height_11155111 IS NULL
        OR (w11155111.finalized_height IS NOT NULL AND w11155111.finalized_height >= d.block_height_11155111)
        OR (w11155111.chain_id IS NULL AND w.chain_id IS NULL AND s.manifest_ref <> 'nu54-charge-exchange-v3.1')
    )
    AND NOT EXISTS (
        SELECT 1
        FROM chainview.incident i
        JOIN chainview.generation affected ON affected.id = i.generation_id
        WHERE affected.stream_id = t.stream_id AND i.resolved_at IS NULL
    );

CREATE OR REPLACE VIEW chainview.active_exchange_redeem_summary WITH (security_barrier = true) AS
SELECT
    r.chain_id::text AS chain_ref,
    r.chain_id,
    r.contract_ref,
    r.redeem_id,
    r.origin_deposit_id,
    r.board_addr,
    r.beneficiary_addr,
    r.won_amount,
    r.asset_amount,
    r.usdc_amount,
    r.rate,
    r.quote_expiry,
    r.state,
    r.tx_hash_8283,
    r.tx_hash_11155111,
    r.source_block_hash,
    r.log_index,
    r.block_height,
    r.block_height_8283,
    r.block_height_11155111
FROM chainview.exchange_redeem_fact r
JOIN chainview.read_target t ON t.generation_id = r.generation_id
JOIN chainview.generation g ON g.id = r.generation_id
JOIN chainview.stream s ON s.id = t.stream_id
LEFT JOIN chainview.chain_watermark w ON w.chain_id = r.chain_id
LEFT JOIN chainview.chain_watermark w8283 ON w8283.chain_id = 8283
LEFT JOIN chainview.chain_watermark w11155111 ON w11155111.chain_id = 11155111
WHERE g.state = 'ready'
    AND (
        (w.chain_id IS NOT NULL AND r.block_height <= w.finalized_height)
        OR (
            w.chain_id IS NULL
            AND s.manifest_ref <> 'nu54-charge-exchange-v3.1'
            AND r.block_height <= g.finalized_height
        )
    )
    AND (
        r.block_height_8283 IS NULL
        OR (w8283.finalized_height IS NOT NULL AND w8283.finalized_height >= r.block_height_8283)
        OR (w8283.chain_id IS NULL AND w.chain_id IS NULL AND s.manifest_ref <> 'nu54-charge-exchange-v3.1')
    )
    AND (
        r.block_height_11155111 IS NULL
        OR (w11155111.finalized_height IS NOT NULL AND w11155111.finalized_height >= r.block_height_11155111)
        OR (w11155111.chain_id IS NULL AND w.chain_id IS NULL AND s.manifest_ref <> 'nu54-charge-exchange-v3.1')
    )
    AND NOT EXISTS (
        SELECT 1
        FROM chainview.incident i
        JOIN chainview.generation affected ON affected.id = i.generation_id
        WHERE affected.stream_id = t.stream_id AND i.resolved_at IS NULL
    );

REVOKE ALL ON chainview.active_exchange_summary,
    chainview.active_exchange_redeem_summary FROM PUBLIC;

GRANT SELECT ON chainview.active_exchange_summary, chainview.active_exchange_redeem_summary
    TO nu54_p07_reconcile, nu54_p07_explorer;

GRANT SELECT ON chainview.active_exchange_summary, chainview.active_exchange_redeem_summary
    TO nu54_p07_public;
