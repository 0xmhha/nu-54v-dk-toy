-- SettlementV2 applies a merchant rotation only a day after the governor scheduled it on chain, and the governor
-- seat is a multisig wallet. The server signs neither transaction: it prepares each exact call, shows it to the
-- operators, and confirms by reading the chain. It prepares the schedule once the two approvals have set ready_at,
-- so the chain's wait runs alongside the off-chain one, and freezes issuance only after the chain accepts the cutover.
ALTER TABLE ledger.payout_change
    ADD COLUMN call_target bytea CHECK(octet_length(call_target)=20),
    ADD COLUMN schedule_arguments bytea CHECK(octet_length(schedule_arguments)=96),
    ADD COLUMN schedule_call bytea CHECK(octet_length(schedule_call) BETWEEN 4 AND 1000),
    ADD COLUMN schedule_description text CHECK(length(schedule_description) BETWEEN 1 AND 600),
    ADD COLUMN schedule_change_id bytea CHECK(octet_length(schedule_change_id)=32),
    ADD COLUMN schedule_block bytea CHECK(octet_length(schedule_block)=32),
    ADD COLUMN chain_ready_at timestamptz CHECK(chain_ready_at IS NULL OR isfinite(chain_ready_at)),
    ADD COLUMN cutover_call bytea CHECK(octet_length(cutover_call) BETWEEN 4 AND 20000),
    ADD COLUMN cutover_description text CHECK(length(cutover_description) BETWEEN 1 AND 600),
    ADD CONSTRAINT payout_prepared_calls CHECK(
        (schedule_call IS NULL)=(schedule_arguments IS NULL)
        AND (schedule_call IS NULL)=(schedule_description IS NULL)
        AND (schedule_call IS NULL OR call_target IS NOT NULL)
        AND (schedule_change_id IS NULL)=(chain_ready_at IS NULL)
        AND (schedule_change_id IS NULL)=(schedule_block IS NULL)
        AND (schedule_change_id IS NULL OR schedule_call IS NOT NULL)
        AND (cutover_call IS NULL)=(cutover_description IS NULL)
        AND (cutover_call IS NULL OR schedule_change_id IS NOT NULL)
    );

-- One cutover at a time existed for the one governor account's nonces; the multisig has no such limit.
DROP INDEX ledger.payout_one_inflight;

-- A review request with both approvals whose on-chain schedule is not confirmed yet, or nothing.
CREATE FUNCTION ledger.claim_payout_schedule(branch uuid,profile_ bytea)
RETURNS TABLE(request_key uuid,new_address bytea,old_address bytea,old_version bigint,schedule_call bytea)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE proposal ledger.payout_change;
BEGIN
    SELECT * INTO proposal FROM ledger.payout_change c WHERE c.branch_id=branch AND c.phase='review'
      AND c.ready_at IS NOT NULL AND c.schedule_change_id IS NULL AND c.profile_digest=profile_ FOR UPDATE;
    IF NOT FOUND THEN RETURN; END IF;
    RETURN QUERY SELECT proposal.request_key,proposal.new_address,proposal.old_address,proposal.old_version,
        proposal.schedule_call;
END $$;

CREATE FUNCTION ledger.prepare_payout_schedule(branch uuid,key_ uuid,target_ bytea,arguments_ bytea,call_ bytea,description_ text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    UPDATE ledger.payout_change c SET call_target=target_,schedule_arguments=arguments_,schedule_call=call_,
        schedule_description=description_
      WHERE c.branch_id=branch AND c.request_key=key_ AND c.phase='review' AND c.schedule_call IS NULL;
    RETURN FOUND;
END $$;

CREATE FUNCTION ledger.confirm_payout_schedule(branch uuid,key_ uuid,change_ bytea,block_ bytea,ready_ timestamptz)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    IF ready_ IS NULL OR NOT isfinite(ready_) THEN RETURN false; END IF;
    UPDATE ledger.payout_change c SET schedule_change_id=change_,schedule_block=block_,chain_ready_at=ready_
      WHERE c.branch_id=branch AND c.request_key=key_ AND c.phase='review'
        AND c.schedule_call IS NOT NULL AND c.schedule_change_id IS NULL;
    RETURN FOUND;
END $$;

-- The freeze also waits for the chain. No server account sends anything any more, so another branch's cutover in
-- flight no longer holds this one back. Otherwise as in 018.
CREATE OR REPLACE FUNCTION ledger.claim_payout(branch uuid,profile_ bytea)
RETURNS TABLE(request_key uuid,new_address bytea,old_address bytea,old_version bigint,phase text,
    frozen_hashes bytea[],tx_hash bytea,signed_tx bytea)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE proposal ledger.payout_change;
DECLARE enrolled ledger.issuance_profile;
DECLARE snapshot bytea[];
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended('nu54 payout governor',22));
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

-- What the worker needs of a frozen or signed request beyond claim_payout's columns.
CREATE FUNCTION ledger.payout_chain_work(branch uuid,key_ uuid)
RETURNS TABLE(cutover_call bytea,schedule_change_id bytea,schedule_block bytea)
LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
    SELECT c.cutover_call,c.schedule_change_id,c.schedule_block FROM ledger.payout_change c
      WHERE c.branch_id=branch AND c.request_key=key_;
$$;

CREATE FUNCTION ledger.prepare_payout_cutover(branch uuid,key_ uuid,call_ bytea,description_ text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    UPDATE ledger.payout_change c SET cutover_call=call_,cutover_description=description_
      WHERE c.branch_id=branch AND c.request_key=key_ AND c.phase='frozen' AND c.cutover_call IS NULL;
    RETURN FOUND;
END $$;

-- The multisig sent the cutover; the worker found the transaction that applied it on the chain.
CREATE FUNCTION ledger.record_payout_cutover(branch uuid,key_ uuid,hash_ bytea)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    UPDATE ledger.payout_change c SET phase='signed',chain_tx_hash=hash_
      WHERE c.branch_id=branch AND c.request_key=key_ AND c.phase='frozen' AND c.cutover_call IS NOT NULL;
    RETURN FOUND;
END $$;

-- The operators read the prepared calls with the rest of the request.
ALTER FUNCTION ledger.payout_state(uuid,uuid,uuid,uuid) RENAME TO payout_state_registry;
CREATE FUNCTION ledger.payout_state(tenant uuid,branch uuid,actor uuid,key_ uuid)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE base jsonb;
DECLARE proposal ledger.payout_change;
BEGIN
    base := ledger.payout_state_registry(tenant,branch,actor,key_);
    SELECT c.* INTO proposal FROM ledger.payout_change c
      WHERE c.branch_id=branch AND (key_ IS NULL OR c.request_key=key_)
      ORDER BY c.created_at DESC,c.request_key DESC LIMIT 1;
    IF NOT FOUND OR proposal.schedule_call IS NULL THEN RETURN base; END IF;
    RETURN base || jsonb_build_object('onChain',jsonb_strip_nulls(jsonb_build_object(
        'schedule',jsonb_strip_nulls(jsonb_build_object('to','0x'||encode(proposal.call_target,'hex'),
            'data','0x'||encode(proposal.schedule_call,'hex'),'value','0','chainId',8283,
            'description',proposal.schedule_description,'readyAt',proposal.chain_ready_at)),
        'cutover',CASE WHEN proposal.cutover_call IS NOT NULL THEN jsonb_build_object('to','0x'||encode(proposal.call_target,'hex'),
            'data','0x'||encode(proposal.cutover_call,'hex'),'value','0','chainId',8283,
            'description',proposal.cutover_description) END
    )));
END $$;
REVOKE ALL ON FUNCTION ledger.payout_state(uuid,uuid,uuid,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ledger.payout_state(uuid,uuid,uuid,uuid) TO nu54_p05_commerce;

-- Changes scheduled on a payout contract for a watched merchant or for the governor seat that no approved request
-- prepared. The worker cancels a merchant's one with that merchant's current signer and records every step.
CREATE TABLE ledger.payout_unknown_change(
    contract bytea NOT NULL CHECK(octet_length(contract)=20),
    change_id bytea NOT NULL CHECK(octet_length(change_id)=32),
    branch_id uuid NOT NULL REFERENCES ledger.branch,
    kind bytea NOT NULL CHECK(octet_length(kind)=32),
    subject bytea NOT NULL CHECK(octet_length(subject)=32),
    arguments bytea NOT NULL CHECK(octet_length(arguments) BETWEEN 0 AND 20000),
    tx_hash bytea NOT NULL CHECK(octet_length(tx_hash)=32),
    ready_at timestamptz NOT NULL CHECK(isfinite(ready_at)),
    lapses_at timestamptz NOT NULL CHECK(isfinite(lapses_at)),
    seen_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    -- alert: seen, nothing sent yet; cancelling: a cancel is signed and may be in flight; cancelled: our cancel
    -- landed; gone: someone else stopped it; lapsed: its window passed; applied: it took effect; failed: no more
    -- tries; governor: a change of the governor seat, which no merchant can cancel.
    state text NOT NULL DEFAULT 'alert' CHECK(state IN ('alert','cancelling','cancelled','gone','lapsed','applied','failed','governor')),
    attempts integer NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 5),
    cancel_tx_hash bytea CHECK(octet_length(cancel_tx_hash)=32),
    cancel_signed_tx bytea CHECK(octet_length(cancel_signed_tx) BETWEEN 100 AND 15000),
    note text CHECK(length(note) <= 300),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(contract,change_id),
    CHECK((cancel_tx_hash IS NULL)=(cancel_signed_tx IS NULL))
);
CREATE TABLE ledger.payout_watch(
    contract bytea PRIMARY KEY CHECK(octet_length(contract)=20),
    next_block bigint NOT NULL CHECK(next_block>=0)
);
REVOKE ALL ON ledger.payout_unknown_change,ledger.payout_watch FROM PUBLIC;

-- Records a scheduled change unless an approved request prepared exactly it (the rotation kind and its arguments).
-- Returns true when the change was new and unknown.
CREATE FUNCTION ledger.note_unknown_payout_change(branch uuid,contract_ bytea,change_ bytea,kind_ bytea,subject_ bytea,
    arguments_ bytea,hash_ bytea,ready_ timestamptz,lapses_ timestamptz,rotation_kind bytea)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    IF kind_=rotation_kind AND EXISTS (SELECT FROM ledger.payout_change c WHERE c.branch_id=branch
        AND c.call_target=contract_ AND c.schedule_arguments=arguments_ AND c.phase IN ('review','frozen','signed')) THEN
        RETURN false;
    END IF;
    INSERT INTO ledger.payout_unknown_change(contract,change_id,branch_id,kind,subject,arguments,tx_hash,ready_at,lapses_at,state)
      VALUES(contract_,change_,branch,kind_,subject_,arguments_,hash_,ready_,lapses_,
             CASE WHEN subject_='\x0000000000000000000000000000000000000000000000000000000000000000'::bytea
                  THEN 'governor' ELSE 'alert' END)
      ON CONFLICT DO NOTHING;
    RETURN FOUND;
END $$;

CREATE FUNCTION ledger.open_unknown_payout_changes(branch uuid,contract_ bytea)
RETURNS TABLE(change_id bytea,kind bytea,subject bytea,arguments bytea,ready_at timestamptz,lapses_at timestamptz,state text,
    attempts integer,cancel_tx_hash bytea,cancel_signed_tx bytea)
LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
    SELECT u.change_id,u.kind,u.subject,u.arguments,u.ready_at,u.lapses_at,u.state,u.attempts,u.cancel_tx_hash,u.cancel_signed_tx
      FROM ledger.payout_unknown_change u
      WHERE u.branch_id=branch AND u.contract=contract_ AND u.state IN ('alert','cancelling')
      ORDER BY u.seen_at,u.change_id;
$$;

-- One step of an automatic cancel: the state, the attempts and the signed transaction it now has.
CREATE FUNCTION ledger.update_unknown_payout_change(contract_ bytea,change_ bytea,state_ text,attempts_ integer,
    hash_ bytea,raw_ bytea,note_ text)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
    UPDATE ledger.payout_unknown_change u SET state=state_,attempts=attempts_,cancel_tx_hash=hash_,cancel_signed_tx=raw_,
        note=note_,updated_at=clock_timestamp()
      WHERE u.contract=contract_ AND u.change_id=change_ AND u.state IN ('alert','cancelling');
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

REVOKE ALL ON FUNCTION ledger.claim_payout_schedule(uuid,bytea),
    ledger.prepare_payout_schedule(uuid,uuid,bytea,bytea,bytea,text),
    ledger.confirm_payout_schedule(uuid,uuid,bytea,bytea,timestamptz),
    ledger.payout_chain_work(uuid,uuid),ledger.prepare_payout_cutover(uuid,uuid,bytea,text),
    ledger.record_payout_cutover(uuid,uuid,bytea),
    ledger.note_unknown_payout_change(uuid,bytea,bytea,bytea,bytea,bytea,bytea,timestamptz,timestamptz,bytea),
    ledger.open_unknown_payout_changes(uuid,bytea),ledger.update_unknown_payout_change(bytea,bytea,text,integer,bytea,bytea,text),
    ledger.payout_watch_from(bytea),ledger.advance_payout_watch(bytea,bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ledger.claim_payout_schedule(uuid,bytea),
    ledger.prepare_payout_schedule(uuid,uuid,bytea,bytea,bytea,text),
    ledger.confirm_payout_schedule(uuid,uuid,bytea,bytea,timestamptz),
    ledger.payout_chain_work(uuid,uuid),ledger.prepare_payout_cutover(uuid,uuid,bytea,text),
    ledger.record_payout_cutover(uuid,uuid,bytea),
    ledger.note_unknown_payout_change(uuid,bytea,bytea,bytea,bytea,bytea,bytea,timestamptz,timestamptz,bytea),
    ledger.open_unknown_payout_changes(uuid,bytea),ledger.update_unknown_payout_change(bytea,bytea,text,integer,bytea,bytea,text),
    ledger.payout_watch_from(bytea),ledger.advance_payout_watch(bytea,bigint) TO nu54_p05_payout_worker;
