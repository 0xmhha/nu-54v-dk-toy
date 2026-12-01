-- SettlementV2 lets a merchant's current payout address take unused refund reserve to itself: it asks with
-- requestReserveWithdrawal, and anyone can send it from seven days later for three days. The requester or the governor
-- can stop it with cancelReserveWithdrawal. The payout worker records every request on a watched contract, for every
-- merchant id (an abandoned one keeps its reserve too), and raises an alert at each step. It never cancels: a person
-- decides, and sends the cancel the worker prepares from the governor multisig.
CREATE TABLE ledger.payout_reserve_withdrawal(
    contract bytea NOT NULL CHECK(octet_length(contract)=20),
    tx_hash bytea NOT NULL CHECK(octet_length(tx_hash)=32),
    log_index integer NOT NULL CHECK(log_index>=0),
    block_number bigint NOT NULL CHECK(block_number>=0),
    block_hash bytea NOT NULL CHECK(octet_length(block_hash)=32),
    merchant_id bytea NOT NULL CHECK(octet_length(merchant_id)=32),
    -- NULL when no configured branch uses this merchant id on this contract.
    branch_id uuid REFERENCES ledger.branch,
    recipient bytea NOT NULL CHECK(octet_length(recipient)=20),
    amount numeric NOT NULL CHECK(amount>0 AND amount=trunc(amount)),
    ready_at timestamptz NOT NULL CHECK(isfinite(ready_at)),
    lapses_at timestamptz NOT NULL CHECK(isfinite(lapses_at) AND lapses_at>ready_at),
    -- cancelReserveWithdrawal(merchant_id), for the governor multisig to send.
    cancel_call bytea NOT NULL CHECK(octet_length(cancel_call)=36),
    seen_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    -- waiting: recorded; due: less than a day before anyone can send it; ready: anyone can send it now;
    -- withdrawn: the reserve left; cancelled: the requester or the governor stopped it; replaced: a newer request of the
    -- merchant took its place; lapsed: its window passed unsent; gone: the chain no longer holds it (a reorganisation).
    state text NOT NULL DEFAULT 'waiting'
        CHECK(state IN ('waiting','due','ready','withdrawn','cancelled','replaced','lapsed','gone')),
    closed_by bytea CHECK(octet_length(closed_by)=20),
    closed_tx bytea CHECK(octet_length(closed_tx)=32),
    note text CHECK(length(note) <= 300),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(contract,tx_hash,log_index),
    CHECK(closed_by IS NULL OR state='cancelled'),
    CHECK(closed_tx IS NULL OR state IN ('withdrawn','cancelled'))
);
CREATE INDEX payout_reserve_withdrawal_open ON ledger.payout_reserve_withdrawal(contract,merchant_id)
    WHERE state IN ('waiting','due','ready');
CREATE INDEX payout_reserve_withdrawal_branch ON ledger.payout_reserve_withdrawal(branch_id,seen_at DESC);
REVOKE ALL ON ledger.payout_reserve_withdrawal FROM PUBLIC;

-- Records one ReserveWithdrawalRequested. A request replaces the merchant's earlier open one on the same contract.
-- Returns NULL when the request was already recorded, otherwise how many open requests it replaced.
CREATE FUNCTION ledger.note_reserve_withdrawal(contract_ bytea,hash_ bytea,index_ integer,number_ bigint,block_ bytea,
    merchant_ bytea,branch uuid,recipient_ bytea,amount_ numeric,ready_ timestamptz,lapses_ timestamptz,cancel_ bytea)
RETURNS integer LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE replaced integer;
BEGIN
    INSERT INTO ledger.payout_reserve_withdrawal(contract,tx_hash,log_index,block_number,block_hash,merchant_id,branch_id,
        recipient,amount,ready_at,lapses_at,cancel_call)
      VALUES(contract_,hash_,index_,number_,block_,merchant_,branch,recipient_,amount_,ready_,lapses_,cancel_)
      ON CONFLICT DO NOTHING;
    IF NOT FOUND THEN RETURN NULL; END IF;
    UPDATE ledger.payout_reserve_withdrawal r SET state='replaced',note='a newer request of the merchant replaced it',
        updated_at=clock_timestamp()
      WHERE r.contract=contract_ AND r.merchant_id=merchant_ AND r.state IN ('waiting','due','ready')
        AND (r.block_number,r.log_index)<(number_,index_);
    GET DIAGNOSTICS replaced = ROW_COUNT;
    RETURN replaced;
END $$;

-- Records a ReserveWithdrawalCancelled or RefundReserveWithdrawn: it closes the merchant's open request that came
-- before it. Returns the closed request, or nothing when none was open (already closed on an earlier read).
CREATE FUNCTION ledger.close_reserve_withdrawal(contract_ bytea,merchant_ bytea,state_ text,by_ bytea,hash_ bytea,
    number_ bigint,index_ integer)
RETURNS TABLE(tx_hash bytea,branch_id uuid,amount numeric)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    IF state_ NOT IN ('withdrawn','cancelled') THEN RAISE EXCEPTION 'not a closing state'; END IF;
    RETURN QUERY UPDATE ledger.payout_reserve_withdrawal r SET state=state_,closed_by=by_,closed_tx=hash_,
        note=CASE state_ WHEN 'withdrawn' THEN 'the reserve was sent to the recipient' ELSE 'cancelled on chain' END,
        updated_at=clock_timestamp()
      WHERE r.contract=contract_ AND r.merchant_id=merchant_ AND r.state IN ('waiting','due','ready')
        AND (r.block_number,r.log_index)<(number_,index_)
      RETURNING r.tx_hash,r.branch_id,r.amount;
END $$;

CREATE FUNCTION ledger.open_reserve_withdrawals(contract_ bytea)
RETURNS TABLE(tx_hash bytea,log_index integer,block_number bigint,block_hash bytea,merchant_id bytea,branch_id uuid,
    recipient bytea,amount numeric,ready_at timestamptz,lapses_at timestamptz,state text)
LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
    SELECT r.tx_hash,r.log_index,r.block_number,r.block_hash,r.merchant_id,r.branch_id,r.recipient,r.amount,r.ready_at,
        r.lapses_at,r.state
      FROM ledger.payout_reserve_withdrawal r
      WHERE r.contract=contract_ AND r.state IN ('waiting','due','ready')
      ORDER BY r.block_number,r.log_index;
$$;

-- One step of a waiting request, as the chain shows it now. Only an open request moves.
CREATE FUNCTION ledger.update_reserve_withdrawal(contract_ bytea,hash_ bytea,index_ integer,state_ text,note_ text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    IF state_ NOT IN ('due','ready','lapsed','gone') THEN RAISE EXCEPTION 'not a watched state'; END IF;
    UPDATE ledger.payout_reserve_withdrawal r SET state=state_,note=note_,updated_at=clock_timestamp()
      WHERE r.contract=contract_ AND r.tx_hash=hash_ AND r.log_index=index_ AND r.state IN ('waiting','due','ready')
        AND r.state<>state_;
    RETURN FOUND;
END $$;

-- The operators see the branch's recent requests next to its payout change, with the cancel call while one waits.
ALTER FUNCTION ledger.payout_state(uuid,uuid,uuid,uuid) RENAME TO payout_state_schedule;
CREATE FUNCTION ledger.payout_state(tenant uuid,branch uuid,actor uuid,key_ uuid)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE base jsonb;
DECLARE reserves jsonb;
BEGIN
    base := ledger.payout_state_schedule(tenant,branch,actor,key_); -- checks the actor's scope first
    SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
            'contract','0x'||encode(r.contract,'hex'),'merchantId','0x'||encode(r.merchant_id,'hex'),
            'recipient','0x'||encode(r.recipient,'hex'),'amount',r.amount::text,'readyAt',r.ready_at,
            'lapsesAt',r.lapses_at,'state',r.state,'txHash','0x'||encode(r.tx_hash,'hex'),'seenAt',r.seen_at,
            'note',r.note,
            'cancel',CASE WHEN r.state IN ('waiting','due','ready') THEN jsonb_build_object(
                'to','0x'||encode(r.contract,'hex'),'data','0x'||encode(r.cancel_call,'hex'),'value','0',
                'chainId',8283,'description','cancelReserveWithdrawal: stops this refund reserve withdrawal') END
        )) ORDER BY r.seen_at DESC,r.tx_hash,r.log_index) INTO reserves
      FROM (SELECT * FROM ledger.payout_reserve_withdrawal x WHERE x.branch_id=branch
            ORDER BY x.seen_at DESC,x.tx_hash,x.log_index LIMIT 20) r;
    IF reserves IS NULL THEN RETURN base; END IF;
    RETURN coalesce(base,'{}'::jsonb) || jsonb_build_object('reserveWithdrawals',reserves);
END $$;
REVOKE ALL ON FUNCTION ledger.payout_state(uuid,uuid,uuid,uuid),ledger.payout_state_schedule(uuid,uuid,uuid,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ledger.payout_state(uuid,uuid,uuid,uuid) TO nu54_p05_commerce;

REVOKE ALL ON FUNCTION ledger.note_reserve_withdrawal(bytea,bytea,integer,bigint,bytea,bytea,uuid,bytea,numeric,timestamptz,timestamptz,bytea),
    ledger.close_reserve_withdrawal(bytea,bytea,text,bytea,bytea,bigint,integer),ledger.open_reserve_withdrawals(bytea),
    ledger.update_reserve_withdrawal(bytea,bytea,integer,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ledger.note_reserve_withdrawal(bytea,bytea,integer,bigint,bytea,bytea,uuid,bytea,numeric,timestamptz,timestamptz,bytea),
    ledger.close_reserve_withdrawal(bytea,bytea,text,bytea,bytea,bigint,integer),ledger.open_reserve_withdrawals(bytea),
    ledger.update_reserve_withdrawal(bytea,bytea,integer,text,text) TO nu54_p05_payout_worker;
