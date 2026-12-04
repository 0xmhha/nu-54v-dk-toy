-- Pay now for travel: the booking deposit is locked in OrderEscrow, the contract that already holds cafe orders.
--
-- Policy: an attraction branch sells through its own escrow merchant, listed in ledger.travel_escrow_branch with the
-- longest lead it accepts (the contract's delivery window must outlast it). A refund is all or nothing. Before the
-- cancellation cutoff the store signs `cancel` and the buyer gets the whole deposit back. After the cutoff a cancel is
-- refused. At the slot start the store signs `deliver` (markDelivered), and an operator claims the money in the finance
-- console afterwards; nothing is claimed automatically. The balance stays payable on site, so an in-app balance leg is
-- refused once the deposit sits in escrow. Only deposit_refund_bps = 10000 is supported.
--
-- The escrow automation of 106 found an order through ledger.pickup, and a booking has none. The sweep now takes the
-- branch from the sale, and it also queues the two travel actions. ledger.order_escrow_refund_guard stays as it is:
-- no ledger refund is ever written for an escrow sale.

CREATE TABLE ledger.travel_escrow_branch (
    branch_id uuid PRIMARY KEY REFERENCES ledger.branch(id),
    max_lead_seconds integer NOT NULL CHECK (max_lead_seconds BETWEEN 3600 AND 5184000)
);
REVOKE ALL ON ledger.travel_escrow_branch FROM PUBLIC;

-- Set when the store, not the customer, ended the booking. cancel_requested_at is set with it, so a booking the store
-- cannot serve reads and frees its seat like a cancelled one, and the sweep cancels the escrow whatever the cutoff.
ALTER TABLE ledger.travel_booking
    ADD COLUMN store_cancelled_at timestamptz CHECK (isfinite(store_cancelled_at)),
    ADD CONSTRAINT travel_store_cancel_requested CHECK (store_cancelled_at IS NULL OR cancel_requested_at IS NOT NULL);

-- The deposit sale of a booking that the escrow holds, with an order not yet settled. Null when there is none.
CREATE FUNCTION ledger.travel_escrow_sale(branch_ uuid, booking_ uuid) RETURNS uuid
LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
    SELECT l.sale_id FROM ledger.travel_booking_leg l JOIN ledger.order_escrow e ON e.sale_id=l.sale_id
    WHERE l.branch_id=branch_ AND l.booking_id=booking_ AND l.kind='deposit' AND NOT e.settled
$$;

REVOKE ALL ON FUNCTION ledger.travel_escrow_sale(uuid,uuid) FROM PUBLIC;

-- True when the sale is the deposit leg of a booking that may be paid into the escrow.
CREATE FUNCTION ledger.travel_escrow_deposit_leg(branch_ uuid, sale_ uuid) RETURNS boolean
LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
    SELECT EXISTS (
        SELECT FROM ledger.travel_booking_leg l
        JOIN ledger.travel_booking b ON (b.branch_id,b.id)=(l.branch_id,l.booking_id)
        JOIN ledger.travel_escrow_branch t ON t.branch_id=b.branch_id
        WHERE l.branch_id=branch_ AND l.sale_id=sale_ AND l.kind='deposit'
          AND b.reserved_at IS NULL AND b.cancel_requested_at IS NULL AND b.released_at IS NULL
          AND b.deposit_refund_bps=10000
          AND b.starts_at<=clock_timestamp()+make_interval(secs=>t.max_lead_seconds))
$$;

REVOKE ALL ON FUNCTION ledger.travel_escrow_deposit_leg(uuid,uuid) FROM PUBLIC;

-- The slots of a branch that a customer can pay now, by what the ledger knows. The server adds what only it knows: the
-- branch is enrolled with an escrow profile of a won token.
CREATE FUNCTION ledger.travel_pay_now_slots(branch_ uuid) RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
    SELECT s.id FROM ledger.travel_slot s JOIN ledger.travel_escrow_branch t ON t.branch_id=s.branch_id
    WHERE s.branch_id=branch_ AND s.enabled AND s.deposit_refund_bps=10000
      AND s.starts_at<=clock_timestamp()+make_interval(secs=>t.max_lead_seconds)
$$;
REVOKE ALL ON FUNCTION ledger.travel_pay_now_slots(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ledger.travel_pay_now_slots(uuid) TO nu54_p05_commerce;

-- 107 definition, plus the deposit leg of a booking that the rule above admits. A balance leg, a reservation, a
-- cancelled or released booking, a refund below the whole deposit and a branch not listed stay refused.
CREATE OR REPLACE FUNCTION ledger.order_escrow_allowed(tenant_ uuid,branch_ uuid,actor_ uuid,sale_ uuid,claim_ bytea)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $allowed$
BEGIN
    PERFORM ledger.commerce_allowed(tenant_,branch_,actor_);
    RETURN NOT EXISTS (SELECT FROM ledger.sale s WHERE s.branch_id=branch_ AND s.id=sale_ AND s.origin<>'menu'
            AND NOT (s.origin='travel' AND ledger.travel_escrow_deposit_leg(branch_,sale_)))
       AND NOT EXISTS (SELECT FROM ledger.travel_pickup_order p WHERE p.sale_id=sale_)
       AND NOT EXISTS (SELECT FROM ledger.checkout_claim cl WHERE cl.branch_id=branch_ AND cl.sale_id=sale_
            AND cl.claim_digest=claim_ AND cl.payer_role<>1);
END
$allowed$;

-- Queues the store's cancel of an escrow order, and withdraws a deliver that is still queued: a cancelled booking is
-- not delivered. A cancel already queued is left alone. The caller holds the booking row.
CREATE FUNCTION ledger.travel_queue_escrow_cancel(branch_ uuid, sale_ uuid, requester_ uuid, key_ uuid) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $queue$
DECLARE open_ record;
BEGIN
    FOR open_ IN SELECT a.id FROM ledger.escrow_action a WHERE a.sale_id=sale_ AND a.kind='deliver' AND a.state='queued' LOOP
        PERFORM ledger.close_escrow_action(open_.id,'superseded');
    END LOOP;
    IF NOT EXISTS (SELECT FROM ledger.escrow_action a WHERE a.sale_id=sale_ AND a.kind='cancel' AND a.state='queued') THEN
        PERFORM ledger.queue_escrow_action(branch_,'cancel',sale_,NULL,NULL,requester_,key_);
    END IF;
END
$queue$;
REVOKE ALL ON FUNCTION ledger.travel_queue_escrow_cancel(uuid,uuid,uuid,uuid) FROM PUBLIC;

-- Whether the sweep may queue another cancel for the sale: after n failed ones it waits 5 minutes * 2^(n-1), at most 6
-- hours, and after 20 failures it stops (the finance escrow list then shows cancelStuck). A cancel is never failed by
-- the worker for its own age, so this only bounds a cancel that keeps failing.
CREATE FUNCTION ledger.travel_cancel_retry_due(sale_ uuid) RETURNS boolean
LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
    SELECT CASE WHEN count(*)=0 THEN true WHEN count(*)>=20 THEN false
        ELSE max(a.closed_at)<=clock_timestamp()-least(interval '5 minutes'*power(2,count(*)-1),interval '6 hours') END
    FROM ledger.escrow_action a WHERE a.sale_id=sale_ AND a.kind='cancel' AND a.state='failed'
$$;
REVOKE ALL ON FUNCTION ledger.travel_cancel_retry_due(uuid) FROM PUBLIC;

-- 106 definition, kept as it was for an order with a pickup (menu). A booking has no pickup, so it was invisible to
-- every query here: the travel orders get their own queries, with the branch taken from the sale, and two actions:
--   deliver: the slot has started, the booking is not cancelled, the contract can still take the mark, and no deliver
--     was ever queued for the order (a failed one means the delivery window passed; the undelivered refund follows).
--   cancel: the booking was cancelled before the cutoff, or by the store, and no cancel is queued or was tried in the
--     backoff window (travel_cancel_retry_due). This covers a deposit that locked after the cancel.
-- The booking row is locked as travel_cancel locks it, so a cancel and a deliver cannot both be queued.
CREATE OR REPLACE FUNCTION ledger.claim_escrow_follow(branches uuid[])
RETURNS TABLE(sale_id uuid,branch_id uuid,quote_cipher bytea,quote_digest bytea,merchant_signer bytea,stream_id uuid)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $follow$
DECLARE chosen uuid; due record;
BEGIN
    FOR due IN SELECT e.sale_id,s.branch_id
        FROM ledger.order_escrow e JOIN ledger.sale s ON s.id=e.sale_id
        JOIN ledger.travel_booking_leg l ON l.sale_id=e.sale_id AND l.kind='deposit'
        JOIN ledger.travel_booking b ON (b.branch_id,b.id)=(l.branch_id,l.booking_id)
        WHERE NOT e.settled AND s.branch_id=ANY(branches) AND s.origin='travel'
          AND b.cancel_requested_at IS NULL AND b.starts_at<=clock_timestamp()
          AND e.deliver_by>extract(epoch FROM clock_timestamp())
          AND NOT EXISTS (SELECT FROM ledger.order_escrow_event v WHERE v.sale_id=e.sale_id AND v.kind='delivered')
          AND NOT EXISTS (SELECT FROM ledger.escrow_action a WHERE a.sale_id=e.sale_id AND a.kind='deliver')
        ORDER BY b.starts_at,e.sale_id LIMIT 20 FOR UPDATE OF b SKIP LOCKED
    LOOP
        PERFORM ledger.queue_escrow_action(due.branch_id,'deliver',due.sale_id,NULL,NULL,NULL,NULL);
    END LOOP;
    FOR due IN SELECT e.sale_id,s.branch_id
        FROM ledger.order_escrow e JOIN ledger.sale s ON s.id=e.sale_id
        JOIN ledger.travel_booking_leg l ON l.sale_id=e.sale_id AND l.kind='deposit'
        JOIN ledger.travel_booking b ON (b.branch_id,b.id)=(l.branch_id,l.booking_id)
        WHERE NOT e.settled AND s.branch_id=ANY(branches) AND s.origin='travel'
          AND b.cancel_requested_at IS NOT NULL
          AND (b.store_cancelled_at IS NOT NULL OR b.cancel_requested_at<b.cancellation_deadline)
          AND NOT EXISTS (SELECT FROM ledger.escrow_action a WHERE a.sale_id=e.sale_id AND a.kind='cancel' AND a.state='queued')
          AND ledger.travel_cancel_retry_due(e.sale_id)
        ORDER BY b.cancel_requested_at,e.sale_id LIMIT 20 FOR UPDATE OF b SKIP LOCKED
    LOOP
        PERFORM ledger.travel_queue_escrow_cancel(due.branch_id,due.sale_id,NULL,NULL);
    END LOOP;
    -- The 106 queries, unchanged: an order that has a pickup (menu).
    FOR due IN SELECT e.sale_id,p.branch_id,CASE WHEN d.due_at IS NULL THEN 'refund-undelivered' ELSE 'refund-dispute' END AS kind
        FROM ledger.order_escrow e JOIN ledger.pickup p ON p.sale_id=e.sale_id
        LEFT JOIN ledger.order_escrow_event d ON d.sale_id=e.sale_id AND d.kind='disputed'
        WHERE NOT e.settled AND p.branch_id=ANY(branches)
          AND (d.due_at<extract(epoch FROM clock_timestamp()) OR (d.due_at IS NULL AND e.deliver_by<extract(epoch FROM clock_timestamp())
              AND NOT EXISTS (SELECT FROM ledger.order_escrow_event v WHERE v.sale_id=e.sale_id AND v.kind='delivered')))
          AND NOT EXISTS (SELECT FROM ledger.escrow_action a WHERE a.sale_id=e.sale_id AND a.state='queued'
              AND a.kind IN ('refund-undelivered','refund-dispute'))
        ORDER BY e.deliver_by LIMIT 20 FOR UPDATE OF e SKIP LOCKED
    LOOP
        PERFORM ledger.queue_escrow_action(due.branch_id,due.kind,due.sale_id,NULL,NULL,NULL,NULL);
    END LOOP;
    -- The same for a travel order, which has no pickup: the branch is the sale's.
    FOR due IN SELECT e.sale_id,p.branch_id,CASE WHEN d.due_at IS NULL THEN 'refund-undelivered' ELSE 'refund-dispute' END AS kind
        FROM ledger.order_escrow e JOIN ledger.sale p ON p.id=e.sale_id AND p.origin='travel'
        LEFT JOIN ledger.order_escrow_event d ON d.sale_id=e.sale_id AND d.kind='disputed'
        WHERE NOT e.settled AND p.branch_id=ANY(branches)
          AND (d.due_at<extract(epoch FROM clock_timestamp()) OR (d.due_at IS NULL AND e.deliver_by<extract(epoch FROM clock_timestamp())
              AND NOT EXISTS (SELECT FROM ledger.order_escrow_event v WHERE v.sale_id=e.sale_id AND v.kind='delivered')))
          AND NOT EXISTS (SELECT FROM ledger.escrow_action a WHERE a.sale_id=e.sale_id AND a.state='queued'
              AND a.kind IN ('refund-undelivered','refund-dispute'))
        ORDER BY e.deliver_by LIMIT 20 FOR UPDATE OF e SKIP LOCKED
    LOOP
        PERFORM ledger.queue_escrow_action(due.branch_id,due.kind,due.sale_id,NULL,NULL,NULL,NULL);
    END LOOP;
    SELECT e.sale_id INTO chosen FROM ledger.order_escrow e JOIN ledger.pickup p ON p.sale_id=e.sale_id
        WHERE NOT e.settled AND e.check_at<=clock_timestamp() AND p.branch_id=ANY(branches)
        ORDER BY e.check_at LIMIT 1 FOR UPDATE OF e SKIP LOCKED;
    IF NOT FOUND THEN
        SELECT e.sale_id INTO chosen FROM ledger.order_escrow e JOIN ledger.sale p ON p.id=e.sale_id AND p.origin='travel'
            WHERE NOT e.settled AND e.check_at<=clock_timestamp() AND p.branch_id=ANY(branches)
            ORDER BY e.check_at LIMIT 1 FOR UPDATE OF e SKIP LOCKED;
        IF NOT FOUND THEN RETURN; END IF;
    END IF;
    -- Orders with a running action are read by that action. A delivered order changes rarely.
    UPDATE ledger.order_escrow e SET check_at=clock_timestamp()+CASE WHEN EXISTS (
        SELECT FROM ledger.order_escrow_event v WHERE v.sale_id=chosen) THEN interval '5 minutes' ELSE interval '1 minute' END
      WHERE e.sale_id=chosen;
    RETURN QUERY SELECT chosen,s.branch_id,q.payload_cipher,q.signed_digest,q.merchant_signer,p.stream_id
        FROM ledger.sale s JOIN ledger.quote_work q ON q.sale_id=s.id JOIN ledger.payment p ON p.sale_id=s.id WHERE s.id=chosen;
END
$follow$;

-- 127 definition, plus one way for a leg to be settled: the escrow returned the deposit of a cancelled booking, or paid
-- it out first (a cancel that lost the race ends superseded; the booking then reads cancelled with nothing refunded).
-- The payment of an escrow sale never records a ledger refund, so the refund amount test cannot see it.
CREATE OR REPLACE FUNCTION ledger.travel_reconcile_slot(branch_ uuid,slot_ uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $reconcile$
DECLARE booking ledger.travel_booking;
BEGIN
    -- Callers hold the slot row. A booking lock excludes new legs and quote issuance.
    FOR booking IN SELECT * FROM ledger.travel_booking b WHERE b.branch_id=branch_ AND b.slot_id=slot_ AND b.released_at IS NULL
      AND (b.cancel_requested_at IS NOT NULL OR b.expires_at<=clock_timestamp()) ORDER BY b.id FOR UPDATE LOOP
        IF booking.issuance_started_at IS NOT NULL AND NOT EXISTS (
            SELECT FROM ledger.travel_booking_leg l WHERE (l.branch_id,l.booking_id)=(branch_,booking.id)
        ) THEN
            CONTINUE;
        END IF;
        IF EXISTS (
          SELECT FROM ledger.travel_booking_leg l
          JOIN ledger.sale s ON (s.branch_id,s.id)=(l.branch_id,l.sale_id)
          LEFT JOIN ledger.quote_work q ON q.sale_id=s.id
          LEFT JOIN ledger.sale_resolution resolution ON resolution.sale_id=s.id
          LEFT JOIN ledger.payment p ON p.sale_id=s.id
          WHERE (l.branch_id,l.booking_id)=(branch_,booking.id)
          AND NOT (
            (s.state='closed' AND p.sale_id IS NULL AND (q.sale_id IS NULL OR resolution.sale_id IS NOT NULL))
            OR (booking.cancel_requested_at IS NOT NULL AND s.state='paid' AND p.sale_id IS NOT NULL
                AND p.reserved=0 AND p.in_flight=0
                AND p.refunded=ledger.travel_refund_due(p.principal,CASE l.kind WHEN 'deposit' THEN booking.deposit_refund_bps
                    ELSE booking.balance_refund_bps END,p.asset_ref))
            OR (booking.cancel_requested_at IS NOT NULL AND s.state='paid' AND p.sale_id IS NOT NULL AND EXISTS (
                SELECT FROM ledger.order_escrow_event ev WHERE ev.sale_id=s.id AND ev.kind IN ('cancelled','released')))
          )
        ) THEN
            CONTINUE;
        END IF;
        UPDATE ledger.travel_booking SET released_at=clock_timestamp() WHERE branch_id=branch_ AND id=booking.id;
    END LOOP;
END
$reconcile$;

-- 134 definition, plus the refusal of a balance leg after the deposit went into escrow: the balance is paid on site.
CREATE OR REPLACE FUNCTION ledger.travel_start_leg(tenant_ uuid,branch_ uuid,actor_ uuid,booking_ uuid,kind_ text)
RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $leg$
DECLARE
    auth ledger.commerce_grant := ledger.commerce_allowed(tenant_,branch_,actor_);
    booking ledger.travel_booking;
    prior uuid;
    sale_ uuid;
    units numeric;
    expires timestamptz;
BEGIN
    IF auth.role_code <> 'customer' OR kind_ NOT IN ('deposit','balance') OR kind_ IS NULL THEN
        RAISE EXCEPTION USING ERRCODE='42501', MESSAGE='booking scope denied';
    END IF;
    SELECT * INTO booking FROM ledger.travel_booking
      WHERE branch_id=branch_ AND id=booking_ AND actor_id=actor_ FOR UPDATE;
    IF NOT FOUND OR booking.reserved_at IS NOT NULL THEN
        RAISE EXCEPTION USING ERRCODE='P0002', MESSAGE='booking unavailable';
    END IF;
    SELECT sale_id INTO prior FROM ledger.travel_booking_leg
      WHERE branch_id=branch_ AND booking_id=booking_ AND kind=kind_;
    IF FOUND THEN RETURN prior; END IF;
    IF booking.cancel_requested_at IS NOT NULL OR booking.released_at IS NOT NULL THEN
        RAISE EXCEPTION USING ERRCODE='P0002', MESSAGE='booking payment unavailable';
    END IF;
    IF kind_ = 'deposit' THEN
        units := booking.deposit;
        expires := booking.expires_at;
    ELSE
        units := booking.balance;
        expires := booking.starts_at;
        IF expires IS NULL THEN
            -- Legacy bookings retained their deadline policy but did not record a service time.
            SELECT starts_at INTO STRICT expires FROM ledger.travel_slot
              WHERE branch_id=branch_ AND id=booking.slot_id;
        END IF;
        IF EXISTS (SELECT FROM ledger.travel_booking_leg l JOIN ledger.order_escrow e ON e.sale_id=l.sale_id
            WHERE l.branch_id=branch_ AND l.booking_id=booking_ AND l.kind='deposit') THEN
            RAISE EXCEPTION USING ERRCODE='P0001', MESSAGE='deposit is held in escrow; the balance is paid on site';
        END IF;
        IF NOT EXISTS (SELECT FROM ledger.travel_booking_leg l JOIN ledger.payment p ON p.sale_id=l.sale_id
            WHERE l.branch_id=branch_ AND l.booking_id=booking_ AND l.kind='deposit'
              AND p.principal=booking.deposit AND p.asset_ref=booking.asset_ref
              AND p.refunded=0 AND p.in_flight=0 AND p.reserved=0) THEN
            RAISE EXCEPTION USING ERRCODE='P0001', MESSAGE='deposit not finalized or being refunded';
        END IF;
    END IF;
    IF units<=0 OR expires<=clock_timestamp() THEN
        RAISE EXCEPTION USING ERRCODE='P0002', MESSAGE='booking payment unavailable';
    END IF;
    -- Persist the fence before checkout can admit a quote signer.
    UPDATE ledger.travel_booking SET issuance_started_at=coalesce(issuance_started_at,clock_timestamp())
      WHERE branch_id=branch_ AND id=booking_;
    INSERT INTO ledger.sale(branch_id,origin,origin_ref,state,asset_ref,amount)
      VALUES(branch_,'travel',gen_random_uuid(),'preview',booking.asset_ref,units) RETURNING id INTO sale_;
    INSERT INTO ledger.order_checkout(sale_id,branch_id,creator,menu_version,expires_at,intent_digest)
      VALUES(sale_,branch_,actor_,NULL,expires,
        sha256(convert_to(jsonb_build_array('travel',booking_,kind_,booking.terms_version,booking.asset_ref,units)::text,'UTF8')));
    INSERT INTO ledger.travel_booking_leg VALUES(branch_,booking_,kind_,sale_);
    RETURN sale_;
END
$leg$;

-- 134 definition, plus the cancel of an escrow deposit: it is queued at once, and the buyer's refund is the contract's
-- `cancel`. The seat is freed by travel_reconcile_slot when the contract's event is recorded. A deposit that locks
-- after this call is cancelled by the sweep.
CREATE OR REPLACE FUNCTION ledger.travel_cancel(tenant_ uuid,branch_ uuid,actor_ uuid,booking_ uuid)
RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $cancel$
DECLARE
    auth ledger.commerce_grant := ledger.commerce_allowed(tenant_,branch_,actor_);
    booking ledger.travel_booking;
    escrow_sale uuid;
BEGIN
    IF auth.role_code <> 'customer' THEN
        RAISE EXCEPTION USING ERRCODE='42501', MESSAGE='booking scope denied';
    END IF;
    SELECT * INTO booking FROM ledger.travel_booking
      WHERE branch_id=branch_ AND id=booking_ AND actor_id=actor_ FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION USING ERRCODE='P0002', MESSAGE='booking unavailable';
    END IF;
    IF booking.cancel_requested_at IS NOT NULL THEN RETURN booking_; END IF;
    IF booking.released_at IS NOT NULL OR
       (CASE WHEN booking.reserved_at IS NULL THEN booking.cancellation_deadline ELSE booking.expires_at END)<=clock_timestamp() THEN
        RAISE EXCEPTION USING ERRCODE='P0002', MESSAGE='booking cancellation unavailable';
    END IF;
    UPDATE ledger.travel_booking b SET cancel_requested_at=clock_timestamp(),
        released_at=CASE WHEN booking.reserved_at IS NULL THEN NULL ELSE clock_timestamp() END
      WHERE b.branch_id=branch_ AND b.id=booking_;
    escrow_sale := ledger.travel_escrow_sale(branch_,booking_);
    IF escrow_sale IS NOT NULL THEN
        PERFORM ledger.travel_queue_escrow_cancel(branch_,escrow_sale,NULL,NULL);
    END IF;
    RETURN booking_;
END
$cancel$;

-- 127 definition, with the refund of an escrow leg read from the contract's events: the whole deposit is returned when
-- the `cancelled` event is recorded, and the payment row shows no refund of its own.
CREATE OR REPLACE FUNCTION ledger.travel_legs_with_refunds(tenant_ uuid,branch_ uuid,actor_ uuid,booking_ uuid)
RETURNS TABLE(kind text,sale_id uuid,state text,amount text,receipt_ref uuid,refunded text,
              refund_expected text,refund_state text)
LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $progress$
    SELECT leg.kind,leg.sale_id,leg.state,leg.amount,leg.receipt_ref,
        CASE WHEN held.sale_id IS NOT NULL AND returned.sale_id IS NOT NULL THEN paid.principal::text ELSE leg.refunded END,
        expected.amount::text,
        CASE WHEN booking.cancel_requested_at IS NULL THEN 'not-requested'
             WHEN held.sale_id IS NOT NULL AND returned.sale_id IS NOT NULL THEN 'settled'
             WHEN held.sale_id IS NOT NULL AND paid_out.sale_id IS NOT NULL THEN 'not-due'
             WHEN held.sale_id IS NOT NULL THEN 'waiting-refund'
             WHEN leg.state='closed' AND paid.sale_id IS NULL THEN 'not-due'
             WHEN expected.amount IS NULL THEN 'waiting-payment'
             WHEN expected.amount=0 THEN 'not-due'
             WHEN paid.refunded=expected.amount THEN 'settled'
             ELSE 'waiting-refund' END
    FROM ledger.travel_legs(tenant_,branch_,actor_,booking_) leg
    JOIN ledger.travel_booking booking ON booking.branch_id=branch_ AND booking.id=booking_ AND booking.actor_id=actor_
    LEFT JOIN ledger.payment paid ON paid.sale_id=leg.sale_id
    LEFT JOIN ledger.order_escrow held ON held.sale_id=leg.sale_id
    LEFT JOIN ledger.order_escrow_event returned ON returned.sale_id=leg.sale_id AND returned.kind='cancelled'
    LEFT JOIN ledger.order_escrow_event paid_out ON paid_out.sale_id=leg.sale_id AND paid_out.kind='released'
    CROSS JOIN LATERAL (SELECT CASE WHEN booking.cancel_requested_at IS NOT NULL THEN
        ledger.travel_refund_due(paid.principal,CASE leg.kind WHEN 'deposit' THEN booking.deposit_refund_bps
            ELSE booking.balance_refund_bps END,paid.asset_ref)
    END AS amount) expected
    ORDER BY CASE leg.kind WHEN 'deposit' THEN 0 ELSE 1 END
$progress$;

-- "The store cannot serve": ends a booking from the finance console. The booking reads as cancelling, no deliver is
-- sent for it, and the escrow `cancel` returns the whole deposit whatever the cutoff. It needs the capability that
-- decides where escrow money goes. An order the escrow already paid out or returned, or has a claim, receipt or resolve under way, is refused (P1070, a
-- conflict); a booking that is already over is refused with P1001.
-- A repeat of the call changes nothing. A reservation has no payment: it is only released.
CREATE FUNCTION ledger.finance_travel_store_cancel(tenant uuid,branch uuid,actor uuid,key_ uuid,booking_ uuid)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $store$
DECLARE booking ledger.travel_booking; sale_ uuid; held ledger.order_escrow;
BEGIN
    PERFORM ledger.require_finance(tenant,branch,actor,'escrow_claim');
    SELECT * INTO booking FROM ledger.travel_booking b WHERE b.branch_id=branch AND b.id=booking_ FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'cancel scope denied' USING ERRCODE='42501'; END IF;
    IF booking.store_cancelled_at IS NULL THEN
        IF booking.released_at IS NOT NULL THEN
            RAISE EXCEPTION 'booking is already over' USING ERRCODE='P1001';
        END IF;
        SELECT l.sale_id INTO sale_ FROM ledger.travel_booking_leg l JOIN ledger.order_escrow e ON e.sale_id=l.sale_id
            WHERE l.branch_id=branch AND l.booking_id=booking_ AND l.kind='deposit';
        IF sale_ IS NOT NULL THEN
            SELECT * INTO STRICT held FROM ledger.order_escrow e WHERE e.sale_id=sale_ FOR UPDATE;
            -- Refused (P1070, a conflict): the money is paid out or on its way out, and a cancel would only fail.
            IF held.settled OR EXISTS (SELECT FROM ledger.order_escrow_event v WHERE v.sale_id=sale_ AND v.kind='released')
               OR EXISTS (SELECT FROM ledger.escrow_action a WHERE a.sale_id=sale_ AND a.state='queued' AND a.kind IN ('receipt','resolve','withdraw'))
               OR EXISTS (SELECT FROM ledger.escrow_claim_order c JOIN ledger.escrow_action a ON a.id=c.action_id
                   WHERE c.sale_id=sale_ AND (a.state='queued' OR c.outcome='paid')) THEN
                RAISE EXCEPTION 'order is being paid out or already settled' USING ERRCODE='P1070';
            END IF;
        END IF;
        UPDATE ledger.travel_booking b SET store_cancelled_at=clock_timestamp(),
            cancel_requested_at=coalesce(b.cancel_requested_at,clock_timestamp()),
            released_at=CASE WHEN b.reserved_at IS NOT NULL THEN clock_timestamp() ELSE b.released_at END
          WHERE b.branch_id=branch AND b.id=booking_ RETURNING * INTO booking;
        IF sale_ IS NOT NULL THEN
            PERFORM ledger.travel_queue_escrow_cancel(branch,sale_,actor,key_);
        END IF;
    END IF;
    RETURN jsonb_build_object('bookingId',booking_,'state',CASE WHEN booking.released_at IS NULL THEN 'cancelling' ELSE 'cancelled' END);
END
$store$;
REVOKE ALL ON FUNCTION ledger.finance_travel_store_cancel(uuid,uuid,uuid,uuid,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ledger.finance_travel_store_cancel(uuid,uuid,uuid,uuid,uuid) TO nu54_p05_finance;

-- The finance escrow list marks an order whose cancel failed 20 times. The current body (106, 107, 114) is patched, as 114
-- patched it, so that nothing else in it is restated here.
DO $patch$
DECLARE
    body text := pg_get_functiondef('ledger.escrow_order_page(uuid,uuid,text,uuid,uuid)'::regprocedure);
    key_ constant text := '''items'',CASE WHEN o.status=''disputed''';
BEGIN
    IF (length(body)-length(replace(body,key_,'')))<>length(key_) THEN RAISE EXCEPTION 'order items not found in escrow_order_page'; END IF;
    EXECUTE replace(body,key_,'''cancelStuck'',CASE WHEN o.kind IS NULL AND (SELECT count(*) FROM ledger.escrow_action a '
        'WHERE a.sale_id=o.sale_id AND a.kind=''cancel'' AND a.state=''failed'')>=20 THEN true END,'||key_);
END
$patch$;
