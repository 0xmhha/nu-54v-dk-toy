-- OrderCredited follows an order's OrderReleased or OrderCancelled when the token refused the transfer and the call
-- went through closeOrCredit: the order is closed and the amount waits in the contract for that account. The fact
-- names the account (recipient_ref) and the amount. It is not money paid out; finance days keep their kinds.
ALTER TABLE chainview.observed_event
    DROP CONSTRAINT observed_event_kind_check,
    ADD CONSTRAINT observed_event_kind_check CHECK (kind IN ('paid','refunded','invalidated','cashout','rental',
        'locked','delivered','disputed','released','cancelled','claim-skipped','credited')),
    DROP CONSTRAINT escrow_event_complete,
    ADD CONSTRAINT escrow_event_complete CHECK (CASE kind
        WHEN 'locked' THEN num_nulls(payer_ref,recipient_ref,confirmer_ref,asset_ref,amount,quote_digest,deliver_by,confirm_window)=0
            AND amount>0 AND deliver_by>0 AND confirm_window>0
            AND num_nonnulls(signer_nonce,payment_mode,payer_generation,claimable_at,resolve_by,reason)=0
        WHEN 'delivered' THEN claimable_at IS NOT NULL AND claimable_at>0
            AND num_nonnulls(payer_ref,recipient_ref,confirmer_ref,asset_ref,amount,deliver_by,confirm_window,resolve_by,reason)=0
        WHEN 'disputed' THEN resolve_by IS NOT NULL AND resolve_by>0
            AND num_nonnulls(payer_ref,recipient_ref,confirmer_ref,asset_ref,amount,deliver_by,confirm_window,claimable_at,reason)=0
        WHEN 'released' THEN num_nulls(recipient_ref,asset_ref,amount,reason)=0 AND amount>0 AND reason BETWEEN 0 AND 3
            AND num_nonnulls(payer_ref,confirmer_ref,deliver_by,confirm_window,claimable_at,resolve_by)=0
        WHEN 'cancelled' THEN num_nulls(payer_ref,asset_ref,amount,reason)=0 AND amount>0 AND reason BETWEEN 0 AND 3
            AND num_nonnulls(recipient_ref,confirmer_ref,deliver_by,confirm_window,claimable_at,resolve_by)=0
        WHEN 'claim-skipped' THEN reason IS NOT NULL AND reason BETWEEN 1 AND 6
            AND num_nonnulls(payer_ref,recipient_ref,confirmer_ref,asset_ref,amount,deliver_by,confirm_window,claimable_at,resolve_by)=0
        WHEN 'credited' THEN num_nulls(recipient_ref,asset_ref,amount)=0 AND amount>0
            AND num_nonnulls(payer_ref,confirmer_ref,deliver_by,confirm_window,claimable_at,resolve_by,reason)=0
        ELSE num_nonnulls(confirmer_ref,deliver_by,confirm_window,claimable_at,resolve_by,reason)=0 END);

ALTER TABLE chainview.evidence
    DROP CONSTRAINT evidence_kind_check,
    ADD CONSTRAINT evidence_kind_check CHECK (kind IN ('paid','refunded','absent','invalidated',
        'locked','delivered','disputed','released','cancelled','claim-skipped','credited'));

-- As in 020, with the credited facts of the order next to its other facts.
CREATE OR REPLACE FUNCTION chainview.escrow_receipt(p_stream uuid, p_merchant text, p_order text)
    RETURNS TABLE(id uuid, kind text, chain_ref text, contract_ref text, abi_hash text, policy_ref text,
        payer_ref text, beneficiary_ref text, confirmer_ref text, amount numeric, quote_digest text,
        deliver_by bigint, confirm_window bigint, claimable_at bigint, resolve_by bigint, reason smallint,
        tx_hash text, inclusion_hash text, block_height bigint, log_index int, included_at timestamptz)
    LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $fn$
#variable_conflict use_column
DECLARE
    wanted uuid[];
BEGIN
    wanted := ARRAY(
            SELECT e.id FROM chainview.evidence e
            WHERE e.generation_id=(SELECT t.generation_id FROM chainview.read_target t WHERE t.stream_id=p_stream)
              AND e.merchant_key=p_merchant AND e.order_key=p_order
              AND e.kind IN ('locked','delivered','disputed','released','cancelled','credited'))
        || ARRAY(
            SELECT e.id FROM chainview.evidence e
            WHERE e.generation_id=(SELECT t.generation_id FROM chainview.read_target t WHERE t.stream_id=p_stream)
              AND e.merchant_key=p_merchant AND e.order_key=p_order AND e.kind='claim-skipped'
            ORDER BY e.anchor_height DESC,e.tx_hash DESC,e.log_index DESC LIMIT 20);
    RETURN QUERY EXECUTE
    'SELECT f.id,f.kind,f.chain_ref,f.contract_ref,f.abi_hash,f.policy_ref,f.payer_ref,f.beneficiary_ref,
        f.confirmer_ref,f.amount,f.quote_digest,f.deliver_by,f.confirm_window,f.claimable_at,f.resolve_by,
        f.reason,f.tx_hash,f.inclusion_hash,f.block_height,f.log_index,f.included_at
    FROM chainview.escrow_fact f
    WHERE f.id = ANY($1)
        AND f.stream_id=$2
        AND EXISTS (SELECT FROM chainview.receipt_scope scope WHERE scope.login_role=session_user
            AND scope.stream_id=$2 AND scope.merchant_key=$3 AND scope.valid_until>statement_timestamp())
    ORDER BY f.block_height,f.log_index'
    USING wanted, p_stream, p_merchant;
END
$fn$;

CREATE OR REPLACE FUNCTION chainview.escrow_transaction(p_stream uuid, p_merchant text, p_tx text)
    RETURNS TABLE(order_ref text, id uuid, kind text, chain_ref text, contract_ref text, abi_hash text, policy_ref text,
        payer_ref text, beneficiary_ref text, confirmer_ref text, amount numeric, quote_digest text,
        deliver_by bigint, confirm_window bigint, claimable_at bigint, resolve_by bigint, reason smallint,
        tx_hash text, inclusion_hash text, block_height bigint, log_index int, included_at timestamptz)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $sql$
    SELECT f.order_key,f.id,f.kind,f.chain_ref,f.contract_ref,f.abi_hash,f.policy_ref,f.payer_ref,f.beneficiary_ref,
        f.confirmer_ref,f.amount,f.quote_digest,f.deliver_by,f.confirm_window,f.claimable_at,f.resolve_by,
        f.reason,f.tx_hash,f.inclusion_hash,f.block_height,f.log_index,f.included_at
    FROM chainview.escrow_fact f
    WHERE f.stream_id=p_stream AND f.merchant_key=p_merchant AND f.tx_hash=p_tx
        AND f.kind IN ('locked','delivered','disputed','released','cancelled','claim-skipped','credited')
        AND EXISTS (SELECT FROM chainview.receipt_scope scope WHERE scope.login_role=session_user
            AND scope.stream_id=p_stream AND scope.merchant_key=p_merchant AND scope.valid_until>statement_timestamp())
    ORDER BY f.block_height,f.log_index
$sql$;
