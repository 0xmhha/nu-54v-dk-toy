-- 023_charge_exchange_dual_chain.sql (Additive over 001..022)
-- Decouples per-chain finality watermarks (8283 StableNet vs 11155111 Sepolia) so diverging
-- block heights never stall dual-chain exchange explorer visibility, adds per-chain block height
-- correlation columns, and provides scoped SECURITY DEFINER watermark & stream bootstrap RPCs.

CREATE TABLE chainview.chain_watermark (
    chain_id bigint PRIMARY KEY CHECK (chain_id > 0),
    rpc_tag text NOT NULL CHECK (length(btrim(rpc_tag)) BETWEEN 1 AND 64),
    finalized_height bigint NOT NULL CHECK (finalized_height >= 0),
    finalized_hash text NOT NULL CHECK (finalized_hash ~ '^0x[0-9a-f]{64}$'),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at))
);

ALTER TABLE chainview.exchange_deposit_fact
    ADD COLUMN block_height_8283 bigint CHECK (block_height_8283 IS NULL OR block_height_8283 >= 0),
    ADD COLUMN block_height_11155111 bigint CHECK (block_height_11155111 IS NULL OR block_height_11155111 >= 0);

ALTER TABLE chainview.exchange_redeem_fact
    ADD COLUMN block_height_8283 bigint CHECK (block_height_8283 IS NULL OR block_height_8283 >= 0),
    ADD COLUMN block_height_11155111 bigint CHECK (block_height_11155111 IS NULL OR block_height_11155111 >= 0);

UPDATE chainview.exchange_deposit_fact
SET block_height_11155111 = block_height
WHERE chain_id = 11155111 AND block_height_11155111 IS NULL;

UPDATE chainview.exchange_deposit_fact
SET block_height_8283 = block_height
WHERE chain_id = 8283 AND block_height_8283 IS NULL;

UPDATE chainview.exchange_redeem_fact
SET block_height_8283 = block_height
WHERE chain_id = 8283 AND block_height_8283 IS NULL;

UPDATE chainview.exchange_redeem_fact
SET block_height_11155111 = block_height
WHERE chain_id = 11155111 AND block_height_11155111 IS NULL;

CREATE INDEX exchange_deposit_payer_addr_idx
    ON chainview.exchange_deposit_fact(payer_addr, block_height DESC);

CREATE INDEX exchange_redeem_beneficiary_addr_idx
    ON chainview.exchange_redeem_fact(beneficiary_addr, block_height DESC);

CREATE FUNCTION chainview.upsert_chain_watermark(
    chain_id_ bigint,
    rpc_tag_ text,
    finalized_height_ bigint,
    finalized_hash_ text
)
RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $watermark$
BEGIN
    IF chain_id_ IS NULL OR chain_id_ <= 0
       OR rpc_tag_ IS NULL OR length(btrim(rpc_tag_)) = 0 OR length(btrim(rpc_tag_)) > 64
       OR finalized_height_ IS NULL OR finalized_height_ < 0
       OR finalized_hash_ IS NULL OR lower(finalized_hash_) !~ '^0x[0-9a-f]{64}$' THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid chain watermark';
    END IF;

    INSERT INTO chainview.chain_watermark(chain_id, rpc_tag, finalized_height, finalized_hash, updated_at)
    VALUES (chain_id_, btrim(rpc_tag_), finalized_height_, lower(finalized_hash_), clock_timestamp())
    ON CONFLICT (chain_id) DO UPDATE
        SET rpc_tag = EXCLUDED.rpc_tag,
            finalized_height = EXCLUDED.finalized_height,
            finalized_hash = EXCLUDED.finalized_hash,
            updated_at = clock_timestamp()
        WHERE EXCLUDED.finalized_height >= chainview.chain_watermark.finalized_height;
END
$watermark$;

-- Scoped auto-bootstrap for charge-exchange streams (manifest_ref = 'nu54-charge-exchange-v3.1').
-- Refuses to touch any existing non-exchange stream or read_target; returns the active generation_id.
CREATE FUNCTION chainview.bootstrap_exchange_stream(
    stream_id_ uuid,
    generation_id_ uuid,
    chain_ref_ text,
    contract_ref_ text,
    anchor_height_ bigint,
    anchor_hash_ text
)
RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $bootstrap$
DECLARE
    manifest_const CONSTANT text := 'nu54-charge-exchange-v3.1';
    abi_const CONSTANT text := 'charge-exchange-v3.1';
    norm_contract text;
    norm_hash text;
    existing_manifest text;
    existing_stream uuid;
    existing_gen uuid;
BEGIN
    IF stream_id_ IS NULL OR generation_id_ IS NULL
       OR chain_ref_ IS NULL OR chain_ref_ !~ '^[0-9]{1,20}$'
       OR contract_ref_ IS NULL OR lower(contract_ref_) !~ '^0x[0-9a-f]{40}$'
       OR anchor_height_ IS NULL OR anchor_height_ < 0
       OR anchor_hash_ IS NULL OR lower(anchor_hash_) !~ '^0x[0-9a-f]{64}$' THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'invalid exchange stream bootstrap arguments';
    END IF;

    norm_contract := lower(contract_ref_);
    norm_hash := lower(anchor_hash_);

    PERFORM pg_advisory_xact_lock(hashtextextended('exchange-bootstrap:' || stream_id_::text, 23));

    -- If caller provided an existing generation (e.g., pre-seeded stream), leave it untouched.
    IF EXISTS (SELECT 1 FROM chainview.generation g WHERE g.id = generation_id_) THEN
        RETURN generation_id_;
    END IF;

    SELECT s.manifest_ref INTO existing_manifest FROM chainview.stream s WHERE s.id = stream_id_;
    IF FOUND THEN
        IF existing_manifest <> manifest_const THEN
            RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'cannot bootstrap non-exchange stream';
        END IF;
        existing_stream := stream_id_;
    ELSE
        SELECT s.id INTO existing_stream
        FROM chainview.stream s
        WHERE s.chain_ref = chain_ref_
          AND s.contract_ref = norm_contract
          AND s.abi_hash = abi_const
          AND s.manifest_ref = manifest_const;
        IF NOT FOUND THEN
            existing_stream := stream_id_;
            INSERT INTO chainview.stream(id, chain_ref, contract_ref, abi_hash, manifest_ref)
            VALUES (existing_stream, chain_ref_, norm_contract, abi_const, manifest_const);
        END IF;
    END IF;

    SELECT t.generation_id INTO existing_gen
    FROM chainview.read_target t
    WHERE t.stream_id = existing_stream;
    IF FOUND THEN
        RETURN existing_gen;
    END IF;

    INSERT INTO chainview.generation(id, stream_id, base_height, fence, state)
    VALUES (generation_id_, existing_stream, anchor_height_, 0, 'building')
    ON CONFLICT (id) DO NOTHING;

    INSERT INTO chainview.block(generation_id, block_hash, height, parent_hash, block_time, canonical)
    VALUES (generation_id_, norm_hash, anchor_height_, norm_hash, clock_timestamp(), true)
    ON CONFLICT (generation_id, block_hash) DO NOTHING;

    UPDATE chainview.generation g
       SET tip_height = anchor_height_,
           tip_hash = norm_hash,
           finalized_height = anchor_height_,
           finalized_hash = norm_hash,
           observed_at = clock_timestamp(),
           observed_finalized_height = anchor_height_,
           state = 'ready'
     WHERE g.id = generation_id_ AND g.finalized_height IS NULL;

    INSERT INTO chainview.read_target(stream_id, generation_id, revision)
    VALUES (existing_stream, generation_id_, 1)
    ON CONFLICT (stream_id) DO NOTHING;

    SELECT t.generation_id INTO existing_gen
    FROM chainview.read_target t
    WHERE t.stream_id = existing_stream;
    RETURN existing_gen;
END
$bootstrap$;

-- Per-chain watermark finality-gated, incident-aware views (backward-compatible with generation.finalized_height
-- when chain_watermark has not yet been populated for a chain).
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
        WHEN d.block_height_8283 IS NOT NULL AND w8283.chain_id IS NOT NULL AND d.block_height_8283 > w8283.finalized_height
        THEN false
        ELSE d.won_paid
    END AS won_paid,
    CASE
        WHEN d.block_height_8283 IS NOT NULL AND w8283.chain_id IS NOT NULL AND d.block_height_8283 > w8283.finalized_height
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
        OR (w.chain_id IS NULL AND d.block_height <= g.finalized_height)
    )
    AND (d.block_height_11155111 IS NULL OR w11155111.chain_id IS NULL OR d.block_height_11155111 <= w11155111.finalized_height)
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
        OR (w.chain_id IS NULL AND r.block_height <= g.finalized_height)
    )
    AND (r.block_height_8283 IS NULL OR w8283.chain_id IS NULL OR r.block_height_8283 <= w8283.finalized_height)
    AND (r.block_height_11155111 IS NULL OR w11155111.chain_id IS NULL OR r.block_height_11155111 <= w11155111.finalized_height)
    AND NOT EXISTS (
        SELECT 1
        FROM chainview.incident i
        JOIN chainview.generation affected ON affected.id = i.generation_id
        WHERE affected.stream_id = t.stream_id AND i.resolved_at IS NULL
    );

REVOKE ALL ON chainview.chain_watermark,
    chainview.active_exchange_summary,
    chainview.active_exchange_redeem_summary FROM PUBLIC;

REVOKE ALL ON FUNCTION chainview.upsert_chain_watermark(bigint, text, bigint, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION chainview.bootstrap_exchange_stream(uuid, uuid, text, text, bigint, text) FROM PUBLIC;

GRANT SELECT ON chainview.chain_watermark TO nu54_p07_ingest, nu54_p07_reconcile, nu54_p07_explorer;
GRANT EXECUTE ON FUNCTION chainview.upsert_chain_watermark(bigint, text, bigint, text) TO nu54_p07_ingest;
GRANT EXECUTE ON FUNCTION chainview.bootstrap_exchange_stream(uuid, uuid, text, text, bigint, text) TO nu54_p07_ingest;

GRANT SELECT ON chainview.active_exchange_summary, chainview.active_exchange_redeem_summary
    TO nu54_p07_reconcile, nu54_p07_explorer;

GRANT SELECT ON chainview.active_exchange_summary, chainview.active_exchange_redeem_summary
    TO nu54_p07_public;
