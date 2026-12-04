-- Pay on site: a reservation that takes a seat and no in-app payment.
--
-- A reserved booking is an ordinary booking row that keeps its seat until the slot starts (expires_at is the slot start
-- instead of ten minutes) and never opens a payment leg. deposit and balance still hold the amounts due on site, so the
-- positive-deposit checks stay as they are. Because expires_at is the slot start, the capacity predicate
-- "released_at IS NULL AND (expires_at>now OR issuance_started_at IS NOT NULL)" in travel_slots, travel_hold,
-- public_travel_options and travel_reserve already counts a reservation, and travel_reconcile_slot already frees it
-- when the slot has started; none of them change.

ALTER TABLE ledger.travel_booking
    ADD COLUMN reserved_at timestamptz CHECK (isfinite(reserved_at)),
    ADD CONSTRAINT travel_reserved_unpaid CHECK (reserved_at IS NULL OR issuance_started_at IS NULL);

CREATE FUNCTION ledger.travel_reserve(tenant_ uuid, branch_ uuid, actor_ uuid, request_ uuid,
    slot_ uuid, party_ integer, terms_ bigint, deposit_ text, balance_ text, asset_ text)
RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE auth ledger.commerce_grant := ledger.commerce_allowed(tenant_,branch_,actor_);
    slot ledger.travel_slot;
    prior ledger.travel_booking;
    result uuid;
BEGIN
    IF auth.role_code <> 'customer' THEN
        RAISE EXCEPTION USING ERRCODE='42501', MESSAGE='booking scope denied';
    END IF;
    IF party_ IS NULL OR party_ NOT BETWEEN 1 AND 20 THEN
        RAISE EXCEPTION USING ERRCODE='23514', MESSAGE='invalid party size';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended(branch_::text||actor_::text||request_::text, 17));
    SELECT * INTO prior FROM ledger.travel_booking WHERE branch_id=branch_ AND actor_id=actor_ AND request_key=request_;
    IF FOUND THEN
        IF prior.reserved_at IS NULL OR prior.slot_id IS DISTINCT FROM slot_ OR prior.party_size IS DISTINCT FROM party_
            OR prior.terms_version IS DISTINCT FROM terms_
            OR prior.deposit::text IS DISTINCT FROM deposit_ OR prior.balance::text IS DISTINCT FROM balance_
            OR prior.asset_ref IS DISTINCT FROM asset_ THEN
            RAISE EXCEPTION USING ERRCODE='P0001', MESSAGE='booking request conflict';
        END IF;
        RETURN prior.id;
    END IF;
    SELECT * INTO slot FROM ledger.travel_slot WHERE branch_id=branch_ AND id=slot_ AND enabled FOR UPDATE;
    IF NOT FOUND OR slot.starts_at<=clock_timestamp() THEN
        RAISE EXCEPTION USING ERRCODE='P0002', MESSAGE='booking slot unavailable';
    END IF;
    IF slot.terms_version IS DISTINCT FROM terms_ OR (slot.deposit*party_)::text IS DISTINCT FROM deposit_
        OR (slot.balance*party_)::text IS DISTINCT FROM balance_ OR slot.asset_ref IS DISTINCT FROM asset_ THEN
        RAISE EXCEPTION USING ERRCODE='P0003', MESSAGE='booking terms changed';
    END IF;
    PERFORM ledger.travel_reconcile_slot(branch_,slot_);
    IF (SELECT coalesce(sum(b.party_size),0) FROM ledger.travel_booking b
        WHERE b.branch_id=branch_ AND b.slot_id=slot_ AND b.released_at IS NULL AND
            (b.expires_at>clock_timestamp() OR b.issuance_started_at IS NOT NULL)) + party_ > slot.capacity THEN
        RAISE EXCEPTION USING ERRCODE='P0004', MESSAGE='booking sold out';
    END IF;
    INSERT INTO ledger.travel_booking(branch_id,actor_id,request_key,slot_id,party_size,expires_at,terms_version,
        cancellation_terms,asset_ref,deposit,balance,cancellation_deadline,deposit_refund_bps,balance_refund_bps,
        price_version,no_show_terms,chain_id,starts_at,reserved_at)
    VALUES(branch_,actor_,request_,slot_,party_,slot.starts_at,
        slot.terms_version,slot.cancellation_terms,slot.asset_ref,slot.deposit*party_,slot.balance*party_,
        slot.starts_at-make_interval(secs=>slot.cancellation_cutoff_seconds),slot.deposit_refund_bps,slot.balance_refund_bps,
        slot.price_version,slot.no_show_terms,slot.chain_id,slot.starts_at,clock_timestamp())
    RETURNING id INTO result;
    RETURN result;
END $$;

REVOKE ALL ON FUNCTION ledger.travel_reserve(uuid,uuid,uuid,uuid,uuid,integer,bigint,text,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ledger.travel_reserve(uuid,uuid,uuid,uuid,uuid,integer,bigint,text,text,text)
    TO nu54_p05_commerce;

-- A request key already used by a reservation is a conflict for a hold, as a mismatched prior row is. The rest is the
-- 060 definition.
CREATE OR REPLACE FUNCTION ledger.travel_hold(tenant_ uuid, branch_ uuid, actor_ uuid, request_ uuid,
    slot_ uuid, party_ integer, terms_ bigint, deposit_ text, balance_ text, asset_ text)
RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE auth ledger.commerce_grant := ledger.commerce_allowed(tenant_,branch_,actor_);
    slot ledger.travel_slot;
    prior ledger.travel_booking;
    result uuid;
BEGIN
    IF auth.role_code <> 'customer' THEN
        RAISE EXCEPTION USING ERRCODE='42501', MESSAGE='booking scope denied';
    END IF;
    IF party_ IS NULL OR party_ NOT BETWEEN 1 AND 20 THEN
        RAISE EXCEPTION USING ERRCODE='23514', MESSAGE='invalid party size';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended(branch_::text||actor_::text||request_::text, 17));
    SELECT * INTO prior FROM ledger.travel_booking WHERE branch_id=branch_ AND actor_id=actor_ AND request_key=request_;
    IF FOUND THEN
        IF prior.reserved_at IS NOT NULL OR prior.slot_id IS DISTINCT FROM slot_ OR prior.party_size IS DISTINCT FROM party_ OR prior.terms_version IS DISTINCT FROM terms_
            OR prior.deposit::text IS DISTINCT FROM deposit_ OR prior.balance::text IS DISTINCT FROM balance_
            OR prior.asset_ref IS DISTINCT FROM asset_ THEN
            RAISE EXCEPTION USING ERRCODE='P0001', MESSAGE='booking request conflict';
        END IF;
        RETURN prior.id;
    END IF;
    SELECT * INTO slot FROM ledger.travel_slot WHERE branch_id=branch_ AND id=slot_ AND enabled FOR UPDATE;
    IF NOT FOUND OR slot.starts_at<=clock_timestamp() THEN
        RAISE EXCEPTION USING ERRCODE='P0002', MESSAGE='booking slot unavailable';
    END IF;
    IF slot.terms_version IS DISTINCT FROM terms_ OR (slot.deposit*party_)::text IS DISTINCT FROM deposit_
        OR (slot.balance*party_)::text IS DISTINCT FROM balance_ OR slot.asset_ref IS DISTINCT FROM asset_ THEN
        RAISE EXCEPTION USING ERRCODE='P0003', MESSAGE='booking terms changed';
    END IF;
    PERFORM ledger.travel_reconcile_slot(branch_,slot_);
    IF (SELECT coalesce(sum(b.party_size),0) FROM ledger.travel_booking b
        WHERE b.branch_id=branch_ AND b.slot_id=slot_ AND b.released_at IS NULL AND
            (b.expires_at>clock_timestamp() OR b.issuance_started_at IS NOT NULL)) + party_ > slot.capacity THEN
        RAISE EXCEPTION USING ERRCODE='P0004', MESSAGE='booking sold out';
    END IF;
    INSERT INTO ledger.travel_booking(branch_id,actor_id,request_key,slot_id,party_size,expires_at,terms_version,
        cancellation_terms,asset_ref,deposit,balance,cancellation_deadline,deposit_refund_bps,balance_refund_bps,
        price_version,no_show_terms,chain_id,starts_at)
    VALUES(branch_,actor_,request_,slot_,party_,least(clock_timestamp()+interval '10 minutes',slot.starts_at),
        slot.terms_version,slot.cancellation_terms,slot.asset_ref,slot.deposit*party_,slot.balance*party_,
        slot.starts_at-make_interval(secs=>slot.cancellation_cutoff_seconds),slot.deposit_refund_bps,slot.balance_refund_bps,
        slot.price_version,slot.no_show_terms,slot.chain_id,slot.starts_at)
    RETURNING id INTO result;
    RETURN result;
END $$;


-- A reservation stays 'reserved' for as long as it is not cancelled, also after its slot starts and reconcile frees the
-- seat: it is not a lapsed unpaid hold. Cancel states win.
CREATE OR REPLACE FUNCTION ledger.travel_owned(tenant_ uuid, branch_ uuid, actor_ uuid, booking_ uuid, request_ uuid)
RETURNS TABLE(id uuid, slot_id uuid, party_size integer, expires_at timestamptz, terms_version bigint, cancellation_terms text,
              asset_ref text, deposit text, balance text, state text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE auth ledger.commerce_grant := ledger.commerce_allowed(tenant_,branch_,actor_);
BEGIN
    IF auth.role_code <> 'customer' THEN
        RAISE EXCEPTION USING ERRCODE='42501', MESSAGE='booking scope denied';
    END IF;
    RETURN QUERY SELECT b.id,b.slot_id,b.party_size,b.expires_at,b.terms_version,b.cancellation_terms,b.asset_ref,b.deposit::text,
        b.balance::text,CASE WHEN b.cancel_requested_at IS NOT NULL AND b.released_at IS NOT NULL THEN 'cancelled'
            WHEN b.cancel_requested_at IS NOT NULL THEN 'cancelling'
            WHEN b.reserved_at IS NOT NULL THEN 'reserved'
            WHEN b.released_at IS NOT NULL THEN 'expired'
            WHEN b.issuance_started_at IS NOT NULL THEN 'pending_payment'
            WHEN b.expires_at<=statement_timestamp() THEN 'expired' ELSE 'held' END
        FROM ledger.travel_booking b WHERE b.branch_id=branch_ AND b.actor_id=actor_
            AND (booking_ IS NULL OR b.id=booking_) AND (request_ IS NULL OR b.request_key=request_)
        ORDER BY b.expires_at DESC,b.id LIMIT 50;
END $$;

-- A reservation is paid on site: no deposit or balance checkout opens for it.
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

-- Cancelling a reservation frees the seat at once: it has no payment to settle first. It is open until the slot
-- starts, not until the cancellation cutoff, because nothing is refunded.
CREATE OR REPLACE FUNCTION ledger.travel_cancel(tenant_ uuid,branch_ uuid,actor_ uuid,booking_ uuid)
RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $cancel$
DECLARE
    auth ledger.commerce_grant := ledger.commerce_allowed(tenant_,branch_,actor_);
    booking ledger.travel_booking;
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
    RETURN booking_;
END
$cancel$;

-- A reservation has nothing paid: a cancellation refunds 0 and lists no leg. Its window closes at the slot start.
CREATE OR REPLACE FUNCTION ledger.travel_cancellation_preview(tenant_ uuid,branch_ uuid,actor_ uuid,booking_ uuid)
RETURNS jsonb LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $preview$
DECLARE
    auth ledger.commerce_grant := ledger.commerce_allowed(tenant_,branch_,actor_);
    booking ledger.travel_booking;
    can_cancel boolean;
    deadline timestamptz;
    legs jsonb;
BEGIN
    IF auth.role_code <> 'customer' THEN
        RAISE EXCEPTION USING ERRCODE='P0002', MESSAGE='booking unavailable';
    END IF;
    SELECT * INTO booking FROM ledger.travel_booking
      WHERE branch_id=branch_ AND actor_id=actor_ AND id=booking_;
    IF NOT FOUND THEN
        RAISE EXCEPTION USING ERRCODE='P0002', MESSAGE='booking unavailable';
    END IF;
    deadline := CASE WHEN booking.reserved_at IS NULL THEN booking.cancellation_deadline ELSE booking.expires_at END;
    can_cancel := booking.cancel_requested_at IS NULL AND booking.released_at IS NULL
        AND deadline > clock_timestamp();
    SELECT coalesce(jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
        'kind',l.kind,'saleRef',l.sale_id,'paymentState',s.state,
        'refundExpected',CASE WHEN can_cancel AND s.state='paid' THEN
          ledger.travel_refund_due(p.principal,CASE l.kind WHEN 'deposit' THEN booking.deposit_refund_bps
             ELSE booking.balance_refund_bps END,p.asset_ref)::text END))
        ORDER BY CASE l.kind WHEN 'deposit' THEN 0 ELSE 1 END), '[]'::jsonb)
      INTO legs
      FROM ledger.travel_booking_leg l JOIN ledger.sale s ON (s.branch_id,s.id)=(l.branch_id,l.sale_id)
      LEFT JOIN ledger.payment p ON p.sale_id=l.sale_id
      WHERE (l.branch_id,l.booking_id)=(branch_,booking_);
    RETURN jsonb_build_object('canCancel',can_cancel,'cancellationDeadline',deadline,'legs',legs);
END
$preview$;
