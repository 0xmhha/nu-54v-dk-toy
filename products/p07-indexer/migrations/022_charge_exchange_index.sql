-- 022_charge_exchange_index.sql (Additive over 001..021)
-- Indexes cross-chain ChargeDeposit / WonPool / WonReturnVault / WonRedeem lifecycle facts
-- with idempotent (chain_id, contract_ref, tx_hash, log_index) uniqueness and finality-gated views.

ALTER TABLE chainview.observed_event
    DROP CONSTRAINT observed_event_kind_check,
    ADD CONSTRAINT observed_event_kind_check CHECK (kind IN (
        'paid', 'refunded', 'invalidated', 'cashout', 'rental',
        'locked', 'delivered', 'disputed', 'released', 'cancelled', 'claim-skipped', 'credited',
        'charge_deposited', 'charge_completed', 'charge_contested', 'charge_refunded', 'charge_spent',
        'won_paid', 'redeem_initiated', 'redeem_completed', 'redeem_refunded', 'usdc_redeemed'
    ));

-- Append-only deduplication log guaranteeing idempotent processing per on-chain log coordinate.
CREATE TABLE chainview.exchange_event_log (
    chain_id bigint NOT NULL CHECK (chain_id > 0),
    contract_ref text NOT NULL CHECK (contract_ref ~ '^0x[0-9a-f]{40}$'),
    tx_hash text NOT NULL CHECK (tx_hash ~ '^0x[0-9a-f]{64}$'),
    log_index integer NOT NULL CHECK (log_index >= 0),
    generation_id uuid NOT NULL REFERENCES chainview.generation,
    event_kind text NOT NULL CHECK (event_kind IN (
        'charge_deposited', 'charge_completed', 'charge_contested', 'charge_refunded', 'charge_spent',
        'won_paid', 'redeem_initiated', 'redeem_completed', 'redeem_refunded', 'usdc_redeemed'
    )),
    subject_id text NOT NULL CHECK (subject_id ~ '^0x[0-9a-f]{64}$'),
    block_height bigint NOT NULL CHECK (block_height >= 0),
    block_hash text NOT NULL CHECK (block_hash ~ '^0x[0-9a-f]{64}$'),
    observed_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(observed_at)),
    PRIMARY KEY (chain_id, contract_ref, tx_hash, log_index)
);
CREATE INDEX exchange_event_log_generation_idx ON chainview.exchange_event_log(generation_id, block_height);
CREATE INDEX exchange_event_log_subject_idx ON chainview.exchange_event_log(subject_id, block_height);

CREATE TABLE chainview.exchange_deposit_fact (
    generation_id uuid NOT NULL REFERENCES chainview.generation,
    deposit_id text NOT NULL CHECK (deposit_id ~ '^0x[0-9a-f]{64}$'),
    chain_id bigint NOT NULL CHECK (chain_id > 0),
    contract_ref text NOT NULL CHECK (contract_ref ~ '^0x[0-9a-f]{40}$'),
    payer_addr text NOT NULL CHECK (payer_addr ~ '^0x[0-9a-f]{40}$'),
    board_addr text NOT NULL CHECK (board_addr ~ '^0x[0-9a-f]{40}$'),
    usdc_amount numeric NOT NULL CHECK (
        usdc_amount > 0 AND usdc_amount = trunc(usdc_amount) AND usdc_amount < power(2::numeric, 256)
    ),
    remaining_usdc numeric NOT NULL CHECK (
        remaining_usdc >= 0 AND remaining_usdc <= usdc_amount AND remaining_usdc = trunc(remaining_usdc)
    ),
    won_amount numeric NOT NULL CHECK (
        won_amount > 0 AND won_amount = trunc(won_amount) AND won_amount < power(2::numeric, 256)
    ),
    rate numeric NOT NULL CHECK (
        rate > 0 AND rate = trunc(rate) AND rate < power(2::numeric, 256)
    ),
    state text NOT NULL CHECK (state IN ('open', 'contested', 'completed', 'refunded', 'spent')),
    contest_until bigint NOT NULL CHECK (contest_until >= 0),
    won_paid boolean NOT NULL DEFAULT false,
    won_paid_tx_hash text CHECK (won_paid_tx_hash IS NULL OR won_paid_tx_hash ~ '^0x[0-9a-f]{64}$'),
    won_block_hash text CHECK (won_block_hash IS NULL OR won_block_hash ~ '^0x[0-9a-f]{64}$'),
    tx_hash text NOT NULL CHECK (tx_hash ~ '^0x[0-9a-f]{64}$'),
    log_index integer NOT NULL CHECK (log_index >= 0),
    block_height bigint NOT NULL CHECK (block_height >= 0),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at)),
    PRIMARY KEY (generation_id, deposit_id),
    UNIQUE (chain_id, contract_ref, tx_hash, log_index)
);
CREATE INDEX exchange_deposit_board_idx ON chainview.exchange_deposit_fact(generation_id, board_addr);
CREATE INDEX exchange_deposit_payer_idx ON chainview.exchange_deposit_fact(generation_id, payer_addr);
CREATE INDEX exchange_deposit_state_idx ON chainview.exchange_deposit_fact(generation_id, state, block_height DESC);
CREATE INDEX exchange_deposit_id_idx ON chainview.exchange_deposit_fact(deposit_id);

CREATE TABLE chainview.exchange_redeem_fact (
    generation_id uuid NOT NULL REFERENCES chainview.generation,
    redeem_id text NOT NULL CHECK (redeem_id ~ '^0x[0-9a-f]{64}$'),
    chain_id bigint NOT NULL CHECK (chain_id > 0),
    contract_ref text NOT NULL CHECK (contract_ref ~ '^0x[0-9a-f]{40}$'),
    origin_deposit_id text CHECK (origin_deposit_id IS NULL OR origin_deposit_id ~ '^0x[0-9a-f]{64}$'),
    board_addr text NOT NULL CHECK (board_addr ~ '^0x[0-9a-f]{40}$'),
    beneficiary_addr text NOT NULL CHECK (beneficiary_addr ~ '^0x[0-9a-f]{40}$'),
    won_amount numeric NOT NULL CHECK (
        won_amount > 0 AND won_amount = trunc(won_amount) AND won_amount < power(2::numeric, 256)
    ),
    asset_amount numeric NOT NULL CHECK (
        asset_amount > 0 AND asset_amount = trunc(asset_amount) AND asset_amount < power(2::numeric, 256)
    ),
    usdc_amount numeric NOT NULL CHECK (
        usdc_amount > 0 AND usdc_amount = trunc(usdc_amount) AND usdc_amount < power(2::numeric, 256)
    ),
    rate numeric NOT NULL CHECK (
        rate > 0 AND rate = trunc(rate) AND rate < power(2::numeric, 256)
    ),
    quote_expiry bigint NOT NULL DEFAULT 0 CHECK (quote_expiry >= 0),
    state text NOT NULL CHECK (
        state IN ('initiated_8283', 'attested', 'redeemed_11155111', 'completed_8283', 'refunded_8283')
    ),
    tx_hash text NOT NULL CHECK (tx_hash ~ '^0x[0-9a-f]{64}$'),
    log_index integer NOT NULL CHECK (log_index >= 0),
    tx_hash_8283 text CHECK (tx_hash_8283 IS NULL OR tx_hash_8283 ~ '^0x[0-9a-f]{64}$'),
    tx_hash_11155111 text CHECK (tx_hash_11155111 IS NULL OR tx_hash_11155111 ~ '^0x[0-9a-f]{64}$'),
    source_block_hash text CHECK (source_block_hash IS NULL OR source_block_hash ~ '^0x[0-9a-f]{64}$'),
    block_height bigint NOT NULL CHECK (block_height >= 0),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at)),
    PRIMARY KEY (generation_id, redeem_id),
    UNIQUE (chain_id, contract_ref, tx_hash, log_index)
);
CREATE INDEX exchange_redeem_board_idx ON chainview.exchange_redeem_fact(generation_id, board_addr);
CREATE INDEX exchange_redeem_beneficiary_idx ON chainview.exchange_redeem_fact(generation_id, beneficiary_addr);
CREATE INDEX exchange_redeem_origin_idx ON chainview.exchange_redeem_fact(origin_deposit_id)
    WHERE origin_deposit_id IS NOT NULL;
CREATE INDEX exchange_redeem_state_idx ON chainview.exchange_redeem_fact(generation_id, state, block_height DESC);
CREATE INDEX exchange_redeem_id_idx ON chainview.exchange_redeem_fact(redeem_id);

-- Finality-gated, incident-aware projections for public explorer, operations explorer, and reconcilers.
CREATE VIEW chainview.active_exchange_summary WITH (security_barrier = true) AS
SELECT
    s.chain_ref,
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
    d.won_paid,
    d.won_paid_tx_hash,
    d.won_block_hash,
    d.tx_hash,
    d.log_index,
    d.block_height
FROM chainview.exchange_deposit_fact d
JOIN chainview.read_target t ON t.generation_id = d.generation_id
JOIN chainview.generation g ON g.id = d.generation_id
JOIN chainview.stream s ON s.id = t.stream_id
WHERE g.state = 'ready'
    AND d.block_height <= g.finalized_height
    AND NOT EXISTS (
        SELECT 1
        FROM chainview.incident i
        JOIN chainview.generation affected ON affected.id = i.generation_id
        WHERE affected.stream_id = t.stream_id AND i.resolved_at IS NULL
    );

CREATE VIEW chainview.active_exchange_redeem_summary WITH (security_barrier = true) AS
SELECT
    s.chain_ref,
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
    r.block_height
FROM chainview.exchange_redeem_fact r
JOIN chainview.read_target t ON t.generation_id = r.generation_id
JOIN chainview.generation g ON g.id = r.generation_id
JOIN chainview.stream s ON s.id = t.stream_id
WHERE g.state = 'ready'
    AND r.block_height <= g.finalized_height
    AND NOT EXISTS (
        SELECT 1
        FROM chainview.incident i
        JOIN chainview.generation affected ON affected.id = i.generation_id
        WHERE affected.stream_id = t.stream_id AND i.resolved_at IS NULL
    );

REVOKE ALL ON chainview.exchange_event_log, chainview.exchange_deposit_fact, chainview.exchange_redeem_fact,
    chainview.active_exchange_summary, chainview.active_exchange_redeem_summary FROM PUBLIC;

GRANT SELECT, INSERT ON chainview.exchange_event_log TO nu54_p07_ingest;
GRANT SELECT, INSERT, UPDATE ON chainview.exchange_deposit_fact, chainview.exchange_redeem_fact TO nu54_p07_ingest;

GRANT SELECT ON chainview.exchange_deposit_fact, chainview.exchange_redeem_fact,
    chainview.active_exchange_summary, chainview.active_exchange_redeem_summary
    TO nu54_p07_reconcile, nu54_p07_explorer;

GRANT SELECT ON chainview.active_exchange_summary, chainview.active_exchange_redeem_summary
    TO nu54_p07_public;
