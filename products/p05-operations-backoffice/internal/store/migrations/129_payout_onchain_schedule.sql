-- SettlementV2 applies a merchant rotation only a day after the governor scheduled it on chain.
-- The worker schedules once the two approvals have set ready_at, so the chain's wait runs alongside
-- the off-chain one, and it freezes issuance only after the chain says the rotation may be applied.
ALTER TABLE ledger.payout_change
    ADD COLUMN schedule_tx_hash bytea CHECK(octet_length(schedule_tx_hash)=32),
    ADD COLUMN schedule_signed_tx bytea CHECK(octet_length(schedule_signed_tx) BETWEEN 100 AND 15000),
    ADD COLUMN schedule_block bytea CHECK(octet_length(schedule_block)=32),
    ADD COLUMN schedule_change_id bytea CHECK(octet_length(schedule_change_id)=32),
    ADD COLUMN chain_ready_at timestamptz CHECK(chain_ready_at IS NULL OR isfinite(chain_ready_at)),
    ADD CONSTRAINT payout_schedule_complete CHECK(
        (schedule_tx_hash IS NULL)=(schedule_signed_tx IS NULL)
        AND (schedule_block IS NULL)=(chain_ready_at IS NULL)
        AND (schedule_block IS NULL)=(schedule_change_id IS NULL)
        AND (schedule_block IS NULL OR schedule_tx_hash IS NOT NULL)
    );
CREATE UNIQUE INDEX payout_schedule_tx_once ON ledger.payout_change(schedule_tx_hash) WHERE schedule_tx_hash IS NOT NULL;

-- Changes scheduled on a payout contract that no approved request of this service scheduled. Each is an
-- alert: the merchant's signer or the governor must cancel it within the day it waits.
CREATE TABLE ledger.payout_unknown_change(
    contract bytea NOT NULL CHECK(octet_length(contract)=20),
    change_id bytea NOT NULL CHECK(octet_length(change_id)=32),
    branch_id uuid NOT NULL REFERENCES ledger.branch,
    kind bytea NOT NULL CHECK(octet_length(kind)=32),
    subject bytea NOT NULL CHECK(octet_length(subject)=32),
    tx_hash bytea NOT NULL CHECK(octet_length(tx_hash)=32),
    ready_at timestamptz NOT NULL CHECK(isfinite(ready_at)),
    seen_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(contract,change_id)
);
CREATE TABLE ledger.payout_watch(
    contract bytea PRIMARY KEY CHECK(octet_length(contract)=20),
    next_block bigint NOT NULL CHECK(next_block>=0)
);
REVOKE ALL ON ledger.payout_unknown_change,ledger.payout_watch FROM PUBLIC;

-- A review request with both approvals and no confirmed schedule, or nothing. Another branch's transaction
-- in flight waits first: all of them come from the one governor account and its nonces.
CREATE FUNCTION ledger.claim_payout_schedule(branch uuid,profile_ bytea)
RETURNS TABLE(request_key uuid,new_address bytea,old_address bytea,old_version bigint,
    tx_hash bytea,signed_tx bytea)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE proposal ledger.payout_change;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('nu54 payout governor',22));
    IF EXISTS (SELECT FROM ledger.payout_change c WHERE c.branch_id<>branch AND
        (c.phase IN ('frozen','signed') OR (c.phase='review' AND c.schedule_tx_hash IS NOT NULL AND c.schedule_block IS NULL))) THEN
        RETURN;
    END IF;
    SELECT * INTO proposal FROM ledger.payout_change c WHERE c.branch_id=branch AND c.phase='review'
      AND c.ready_at IS NOT NULL AND c.schedule_block IS NULL AND c.profile_digest=profile_ FOR UPDATE;
    IF NOT FOUND THEN RETURN; END IF;
    RETURN QUERY SELECT proposal.request_key,proposal.new_address,proposal.old_address,proposal.old_version,
        proposal.schedule_tx_hash,proposal.schedule_signed_tx;
END $$;

CREATE FUNCTION ledger.remember_payout_schedule(branch uuid,key_ uuid,hash_ bytea,raw_ bytea)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    UPDATE ledger.payout_change c SET schedule_tx_hash=hash_,schedule_signed_tx=raw_
      WHERE c.branch_id=branch AND c.request_key=key_ AND c.phase='review' AND c.schedule_tx_hash IS NULL;
    RETURN FOUND;
END $$;

CREATE FUNCTION ledger.confirm_payout_schedule(branch uuid,key_ uuid,hash_ bytea,block_ bytea,change_ bytea,ready_ timestamptz)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    IF ready_ IS NULL OR NOT isfinite(ready_) THEN RETURN false; END IF;
    UPDATE ledger.payout_change c SET schedule_block=block_,schedule_change_id=change_,chain_ready_at=ready_
      WHERE c.branch_id=branch AND c.request_key=key_ AND c.phase='review'
        AND c.schedule_tx_hash=hash_ AND c.schedule_block IS NULL;
    RETURN FOUND;
END $$;

-- A schedule that failed, was cancelled or lapsed is forgotten, so the worker schedules again.
CREATE FUNCTION ledger.forget_payout_schedule(branch uuid,key_ uuid,hash_ bytea)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    UPDATE ledger.payout_change c SET schedule_tx_hash=NULL,schedule_signed_tx=NULL,schedule_block=NULL,
        schedule_change_id=NULL,chain_ready_at=NULL
      WHERE c.branch_id=branch AND c.request_key=key_ AND c.phase='review' AND c.schedule_tx_hash=hash_;
    RETURN FOUND;
END $$;

-- The freeze now also waits for the chain: only a request whose on-chain schedule is confirmed and ready
-- is frozen. Otherwise as in 018.
CREATE OR REPLACE FUNCTION ledger.claim_payout(branch uuid,profile_ bytea)
RETURNS TABLE(request_key uuid,new_address bytea,old_address bytea,old_version bigint,phase text,
    frozen_hashes bytea[],tx_hash bytea,signed_tx bytea)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE proposal ledger.payout_change;
DECLARE enrolled ledger.issuance_profile;
DECLARE snapshot bytea[];
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('nu54 payout governor',22));
    IF EXISTS (SELECT FROM ledger.payout_change c WHERE c.branch_id<>branch AND
        (c.phase IN ('frozen','signed') OR (c.phase='review' AND c.schedule_tx_hash IS NOT NULL AND c.schedule_block IS NULL))) THEN
        RETURN;
    END IF;
    SELECT * INTO proposal FROM ledger.payout_change c WHERE c.branch_id=branch AND c.phase IN ('review','frozen','signed')
      AND c.ready_at<=clock_timestamp() AND c.notified_at IS NOT NULL AND c.profile_digest=profile_
      AND c.chain_ready_at<=clock_timestamp() FOR UPDATE;
    IF NOT FOUND THEN RETURN; END IF;
    IF proposal.phase='review' THEN
        IF NOT EXISTS (SELECT FROM ledger.finance_grant g WHERE g.branch_id=branch AND g.actor_id=proposal.proposed_by
                  AND g.capability='payout_propose' AND g.valid_until>clock_timestamp())
           OR NOT EXISTS (SELECT FROM ledger.finance_grant g WHERE g.branch_id=branch AND g.actor_id=proposal.notified_by
                  AND g.capability='payout_notice' AND g.valid_until>clock_timestamp())
           OR 2<>(SELECT count(*) FROM ledger.payout_approval a JOIN ledger.finance_grant g
                  ON g.branch_id=a.branch_id AND g.actor_id=a.actor_id AND g.capability='payout_approve'
                  WHERE a.branch_id=branch AND a.request_key=proposal.request_key AND g.valid_until>clock_timestamp()) THEN
            RETURN;
        END IF;
        SELECT * INTO enrolled FROM ledger.issuance_profile p WHERE p.branch_id=branch FOR UPDATE;
        IF enrolled.authorized_digest IS DISTINCT FROM profile_ OR NOT enrolled.enabled THEN
            RETURN;
        END IF;
        SELECT coalesce(array_agg(q.signed_digest ORDER BY q.signed_digest),ARRAY[]::bytea[]) INTO snapshot
          FROM ledger.sale s JOIN ledger.quote_work q ON q.sale_id=s.id
          WHERE s.branch_id=branch AND s.state IN ('issued','checking') AND q.signed_digest IS NOT NULL
            AND q.consumed_at IS NULL AND q.expires_at>clock_timestamp();
        IF cardinality(snapshot)>256 THEN RETURN; END IF;
        UPDATE ledger.issuance_profile p SET enabled=false WHERE p.branch_id=branch;
        UPDATE ledger.payout_change c SET phase='frozen',frozen_hashes=snapshot WHERE c.branch_id=branch
          AND c.request_key=proposal.request_key RETURNING c.* INTO proposal;
    END IF;
    RETURN QUERY SELECT proposal.request_key,proposal.new_address,proposal.old_address,proposal.old_version,proposal.phase,
       proposal.frozen_hashes,proposal.chain_tx_hash,proposal.signed_transaction;
END $$;

-- Returns true when the change was new.
CREATE FUNCTION ledger.note_unknown_payout_change(branch uuid,contract_ bytea,change_ bytea,kind_ bytea,subject_ bytea,
    hash_ bytea,ready_ timestamptz)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    IF EXISTS (SELECT FROM ledger.payout_change c WHERE c.schedule_tx_hash=hash_) THEN RETURN false; END IF;
    INSERT INTO ledger.payout_unknown_change(contract,change_id,branch_id,kind,subject,tx_hash,ready_at)
      VALUES(contract_,change_,branch,kind_,subject_,hash_,ready_) ON CONFLICT DO NOTHING;
    RETURN FOUND;
END $$;

CREATE FUNCTION ledger.payout_watch_from(contract_ bytea)
RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
    SELECT coalesce((SELECT w.next_block FROM ledger.payout_watch w WHERE w.contract=contract_),0);
$$;

CREATE FUNCTION ledger.advance_payout_watch(contract_ bytea,next_ bigint)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
    INSERT INTO ledger.payout_watch(contract,next_block) VALUES(contract_,next_)
      ON CONFLICT(contract) DO UPDATE SET next_block=greatest(ledger.payout_watch.next_block,excluded.next_block);
$$;

REVOKE ALL ON FUNCTION ledger.claim_payout_schedule(uuid,bytea),ledger.remember_payout_schedule(uuid,uuid,bytea,bytea),
    ledger.confirm_payout_schedule(uuid,uuid,bytea,bytea,bytea,timestamptz),ledger.forget_payout_schedule(uuid,uuid,bytea),
    ledger.note_unknown_payout_change(uuid,bytea,bytea,bytea,bytea,bytea,timestamptz),
    ledger.payout_watch_from(bytea),ledger.advance_payout_watch(bytea,bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ledger.claim_payout_schedule(uuid,bytea),ledger.remember_payout_schedule(uuid,uuid,bytea,bytea),
    ledger.confirm_payout_schedule(uuid,uuid,bytea,bytea,bytea,timestamptz),ledger.forget_payout_schedule(uuid,uuid,bytea),
    ledger.note_unknown_payout_change(uuid,bytea,bytea,bytea,bytea,bytea,timestamptz),
    ledger.payout_watch_from(bytea),ledger.advance_payout_watch(bytea,bigint) TO nu54_p05_payout_worker;
