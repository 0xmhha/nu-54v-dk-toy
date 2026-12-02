-- 020_travel_concierge_and_memories.sql (Additive extension over 001..019)
-- Adds traveler profile, bilingual AI concierge & rapid issue resolution,
-- P05 escalation outbox, travel route & location memories journal, and trip recap.

ALTER TABLE travel_private.policy DROP CONSTRAINT policy_purpose_check;
ALTER TABLE travel_private.policy ADD CONSTRAINT policy_purpose_check
    CHECK (purpose IN (
        'location','voice','transcription','recommendation','review','challenge',
        'profile','concierge','memories','memory_journal'
    ));

ALTER TABLE travel_private.policy DROP CONSTRAINT policy_check;
ALTER TABLE travel_private.policy ADD CONSTRAINT policy_check
    CHECK (max_lifetime_seconds <= CASE purpose
        WHEN 'location' THEN 2592000
        WHEN 'voice' THEN 604800
        WHEN 'transcription' THEN 2592000
        WHEN 'recommendation' THEN 1209600
        WHEN 'profile' THEN 7776000
        WHEN 'concierge' THEN 2592000
        ELSE 31536000 END);

ALTER TABLE travel_erasure.fence DROP CONSTRAINT fence_scope_check;
ALTER TABLE travel_erasure.fence ADD CONSTRAINT fence_scope_check CHECK (
    (kind = 'purpose'
        AND purpose IN ('location','voice','transcription','recommendation','review','challenge','profile','concierge','memories','memory_journal')
        AND through_revision IS NOT NULL AND through_revision > 0
        AND object_kind IS NULL AND object_token IS NULL)
    OR (kind = 'object'
        AND purpose IS NULL AND through_revision IS NULL
        AND object_kind IN ('record','job','review','itinerary','visit-claim','profile','concierge','memory','recap')
        AND object_token IS NOT NULL)
);

ALTER TABLE travel_private.restore_fence DROP CONSTRAINT restore_fence_scope_check;
ALTER TABLE travel_private.restore_fence ADD CONSTRAINT restore_fence_scope_check CHECK (
    (kind = 'purpose'
        AND purpose IN ('location','voice','transcription','recommendation','review','challenge','profile','concierge','memories','memory_journal')
        AND through_revision IS NOT NULL AND through_revision > 0
        AND object_kind IS NULL AND object_token IS NULL)
    OR (kind = 'object'
        AND purpose IS NULL AND through_revision IS NULL
        AND object_kind IN ('record','job','review','itinerary','visit-claim','profile','concierge','memory','recap')
        AND object_token IS NOT NULL)
);

DO $roles$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'nu54_p09_concierge') THEN
        CREATE ROLE nu54_p09_concierge NOLOGIN NOSUPERUSER NOCREATEROLE NOCREATEDB NOBYPASSRLS;
    END IF;
END
$roles$;

CREATE TABLE travel_private.traveler_profile (
    subject_ref uuid PRIMARY KEY,
    consent_revision bigint NOT NULL CHECK (consent_revision > 0),
    travel_style text NOT NULL DEFAULT 'balanced' CHECK (
        travel_style IN ('foodie','culture','shopping','nature','nightlife','family','balanced','trendy','relaxing')
    ),
    trip_purpose text NOT NULL DEFAULT 'leisure' CHECK (
        trip_purpose IN ('leisure','business','medical','transit','study','honeymoon','family','solo')
    ),
    companions text NOT NULL DEFAULT 'solo' CHECK (
        companions IN ('solo','couple','family','friends')
    ),
    budget_tier text NOT NULL DEFAULT 'moderate' CHECK (
        budget_tier IN ('budget','moderate','premium','luxury')
    ),
    daily_budget_won bigint NOT NULL DEFAULT 150000 CHECK (daily_budget_won > 0),
    home_country text NOT NULL DEFAULT 'US' CHECK (home_country ~ '^[A-Z]{2}$'),
    preferred_lang text NOT NULL DEFAULT 'en' CHECK (preferred_lang IN ('ko','en','ja','zh')),
    dietary_tags text[] NOT NULL DEFAULT '{}',
    accessibility_needs text[] NOT NULL DEFAULT '{}',
    stay_region text CHECK (stay_region IS NULL OR stay_region ~ '^[a-z0-9][a-z0-9_-]{0,47}$'),
    accommodation_name text CHECK (accommodation_name IS NULL OR length(accommodation_name) <= 160),
    accommodation_lat double precision CHECK (accommodation_lat IS NULL OR accommodation_lat BETWEEN -90 AND 90),
    accommodation_lng double precision CHECK (accommodation_lng IS NULL OR accommodation_lng BETWEEN -180 AND 180),
    arrival_at timestamptz CHECK (arrival_at IS NULL OR isfinite(arrival_at)),
    departure_at timestamptz CHECK (departure_at IS NULL OR isfinite(departure_at)),
    mobility_notes text NOT NULL DEFAULT '' CHECK (length(mobility_notes) <= 400),
    updated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(updated_at)),
    CHECK ((accommodation_lat IS NULL) = (accommodation_lng IS NULL)),
    CHECK (arrival_at IS NULL OR departure_at IS NULL OR departure_at >= arrival_at)
);

CREATE TABLE travel_private.concierge_session (
    subject_ref uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    consent_revision bigint NOT NULL CHECK (consent_revision > 0),
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 160),
    category text NOT NULL DEFAULT 'general' CHECK (
        category IN (
            'general','payment','kiosk','booking','transport','lost_device','emergency',
            'order_delay','pickup_missed','escrow_dispute','tax_refund','board_pin_lock','swap_stuck'
        )
    ),
    severity text NOT NULL DEFAULT 'low' CHECK (severity IN ('low','medium','high','critical')),
    preferred_lang text NOT NULL DEFAULT 'en' CHECK (preferred_lang IN ('ko','en','ja','zh')),
    linked_sale_id uuid,
    linked_branch_id uuid,
    linked_place_id text CHECK (linked_place_id IS NULL OR linked_place_id ~ '^[a-z0-9][a-z0-9_-]{0,47}$'),
    linked_order_ref text CHECK (linked_order_ref IS NULL OR length(linked_order_ref) BETWEEN 1 AND 128),
    linked_booking_ref text CHECK (linked_booking_ref IS NULL OR length(linked_booking_ref) BETWEEN 1 AND 128),
    state text NOT NULL DEFAULT 'active' CHECK (state IN ('active','resolved','escalated','closed')),
    escalation_ticket_id uuid,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(created_at)),
    last_message_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(last_message_at)),
    PRIMARY KEY (subject_ref, id)
);
CREATE INDEX concierge_session_recent_idx ON travel_private.concierge_session(subject_ref, last_message_at DESC);

CREATE TABLE travel_private.concierge_message (
    subject_ref uuid NOT NULL,
    session_id uuid NOT NULL,
    seq integer NOT NULL CHECK (seq > 0),
    role text NOT NULL CHECK (role IN ('user','assistant','system_playbook','operator')),
    body text NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
    structured_actions jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(created_at)),
    PRIMARY KEY (subject_ref, session_id, seq),
    FOREIGN KEY (subject_ref, session_id) REFERENCES travel_private.concierge_session(subject_ref, id) ON DELETE CASCADE
);

CREATE TABLE travel_private.issue_escalation_outbox (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    subject_ref uuid NOT NULL,
    session_id uuid NOT NULL,
    p05_ticket_id uuid,
    category text NOT NULL CHECK (
        category IN ('order_delay','pickup_missed','escrow_dispute','tax_refund','board_pin_lock','swap_stuck','general')
    ),
    severity text NOT NULL CHECK (severity IN ('low','medium','high','critical')),
    context_snapshot jsonb NOT NULL,
    dispatch_state text NOT NULL DEFAULT 'pending' CHECK (dispatch_state IN ('pending','sent','acked','failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_retry_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(next_retry_at)),
    last_error text,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(created_at)),
    FOREIGN KEY (subject_ref, session_id) REFERENCES travel_private.concierge_session(subject_ref, id) ON DELETE CASCADE
);
CREATE INDEX escalation_outbox_retry_idx ON travel_private.issue_escalation_outbox(dispatch_state, next_retry_at);
CREATE INDEX escalation_outbox_session_idx ON travel_private.issue_escalation_outbox(subject_ref, session_id);

CREATE TABLE travel_private.travel_memory (
    subject_ref uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    consent_revision bigint NOT NULL CHECK (consent_revision > 0),
    consent_purpose text NOT NULL DEFAULT 'memories' CHECK (consent_purpose IN ('memories','memory_journal')),
    place_id text CHECK (place_id IS NULL OR place_id ~ '^[a-z0-9][a-z0-9_-]{0,47}$'),
    region text CHECK (region IS NULL OR region ~ '^[a-z0-9][a-z0-9_-]{0,47}$'),
    branch_id uuid,
    sale_id uuid,
    linked_payment_ref text CHECK (linked_payment_ref IS NULL OR length(linked_payment_ref) BETWEEN 1 AND 128),
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 160),
    note text NOT NULL DEFAULT '' CHECK (length(note) <= 2000),
    mood text NOT NULL DEFAULT 'happy' CHECK (mood IN ('happy','amazed','relaxed','hungry','challenged','grateful','inspired')),
    lat double precision CHECK (lat IS NULL OR lat BETWEEN -90 AND 90),
    lng double precision CHECK (lng IS NULL OR lng BETWEEN -180 AND 180),
    visited_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(visited_at)),
    expense_won bigint NOT NULL DEFAULT 0 CHECK (expense_won >= 0),
    tax_saved_won bigint NOT NULL DEFAULT 0 CHECK (tax_saved_won >= 0),
    photo_digest bytea CHECK (photo_digest IS NULL OR octet_length(photo_digest) = 32),
    delete_after timestamptz NOT NULL CHECK (isfinite(delete_after)),
    PRIMARY KEY (subject_ref, id),
    CHECK ((lat IS NULL) = (lng IS NULL))
);
CREATE INDEX travel_memory_timeline_idx ON travel_private.travel_memory(subject_ref, visited_at DESC);

CREATE TABLE travel_private.trip_recap (
    subject_ref uuid NOT NULL,
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    consent_revision bigint NOT NULL DEFAULT 1 CHECK (consent_revision > 0),
    consent_purpose text NOT NULL DEFAULT 'memories' CHECK (consent_purpose IN ('memories','memory_journal')),
    trip_title text NOT NULL CHECK (length(trip_title) BETWEEN 1 AND 160),
    preferred_lang text NOT NULL DEFAULT 'en' CHECK (preferred_lang IN ('ko','en','ja','zh')),
    start_at timestamptz NOT NULL CHECK (isfinite(start_at)),
    end_at timestamptz NOT NULL CHECK (isfinite(end_at) AND end_at >= start_at),
    total_places integer NOT NULL CHECK (total_places >= 0),
    total_distance_km double precision NOT NULL DEFAULT 0 CHECK (total_distance_km >= 0),
    total_spent_won bigint NOT NULL CHECK (total_spent_won >= 0),
    total_tax_saved_won bigint NOT NULL DEFAULT 0 CHECK (total_tax_saved_won >= 0),
    mood_summary jsonb NOT NULL DEFAULT '{}'::jsonb,
    highlights jsonb NOT NULL DEFAULT '[]'::jsonb,
    narrative_summary text NOT NULL,
    farewell_message text NOT NULL DEFAULT '',
    shareable_markdown text NOT NULL DEFAULT '',
    generated_at timestamptz NOT NULL DEFAULT statement_timestamp() CHECK (isfinite(generated_at)),
    PRIMARY KEY (subject_ref, id)
);
CREATE INDEX trip_recap_recent_idx ON travel_private.trip_recap(subject_ref, generated_at DESC);

-- Profile SECURITY DEFINER accessors
CREATE FUNCTION travel_private.upsert_profile(
    actor_ uuid,
    revision_ bigint,
    travel_style_ text,
    trip_purpose_ text,
    companions_ text,
    budget_tier_ text,
    daily_budget_won_ bigint,
    home_country_ text,
    preferred_lang_ text,
    dietary_tags_ text[],
    accessibility_needs_ text[],
    stay_region_ text,
    accommodation_name_ text,
    accommodation_lat_ double precision,
    accommodation_lng_ double precision,
    arrival_at_ timestamptz,
    departure_at_ timestamptz,
    mobility_notes_ text
) RETURNS timestamptz
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $upsert$
DECLARE
    now_ts timestamptz;
BEGIN
    PERFORM travel_private.require_consent(actor_, 'profile', revision_, 'p09', NULL);
    IF travel_private.fenced(actor_, 'profile', actor_, 'profile', revision_) THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'profile scope unavailable';
    END IF;
    now_ts := clock_timestamp();
    INSERT INTO travel_private.traveler_profile (
        subject_ref, consent_revision, travel_style, trip_purpose, companions, budget_tier,
        daily_budget_won, home_country, preferred_lang, dietary_tags, accessibility_needs,
        stay_region, accommodation_name, accommodation_lat, accommodation_lng,
        arrival_at, departure_at, mobility_notes, updated_at
    ) VALUES (
        actor_, revision_, travel_style_, trip_purpose_, companions_, budget_tier_,
        daily_budget_won_, home_country_, preferred_lang_, coalesce(dietary_tags_, '{}'), coalesce(accessibility_needs_, '{}'),
        stay_region_, accommodation_name_, accommodation_lat_, accommodation_lng_,
        arrival_at_, departure_at_, coalesce(mobility_notes_, ''), now_ts
    )
    ON CONFLICT (subject_ref) DO UPDATE SET
        consent_revision = excluded.consent_revision,
        travel_style = excluded.travel_style,
        trip_purpose = excluded.trip_purpose,
        companions = excluded.companions,
        budget_tier = excluded.budget_tier,
        daily_budget_won = excluded.daily_budget_won,
        home_country = excluded.home_country,
        preferred_lang = excluded.preferred_lang,
        dietary_tags = excluded.dietary_tags,
        accessibility_needs = excluded.accessibility_needs,
        stay_region = excluded.stay_region,
        accommodation_name = excluded.accommodation_name,
        accommodation_lat = excluded.accommodation_lat,
        accommodation_lng = excluded.accommodation_lng,
        arrival_at = excluded.arrival_at,
        departure_at = excluded.departure_at,
        mobility_notes = excluded.mobility_notes,
        updated_at = excluded.updated_at;
    RETURN now_ts;
END
$upsert$;

CREATE FUNCTION travel_private.get_profile(actor_ uuid)
RETURNS TABLE(
    consent_revision bigint,
    travel_style text,
    trip_purpose text,
    companions text,
    budget_tier text,
    daily_budget_won bigint,
    home_country text,
    preferred_lang text,
    dietary_tags text[],
    accessibility_needs text[],
    stay_region text,
    accommodation_name text,
    accommodation_lat double precision,
    accommodation_lng double precision,
    arrival_at timestamptz,
    departure_at timestamptz,
    mobility_notes text,
    updated_at timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $read$
    SELECT tp.consent_revision, tp.travel_style, tp.trip_purpose, tp.companions, tp.budget_tier,
           tp.daily_budget_won, tp.home_country, tp.preferred_lang, tp.dietary_tags, tp.accessibility_needs,
           tp.stay_region, tp.accommodation_name, tp.accommodation_lat, tp.accommodation_lng,
           tp.arrival_at, tp.departure_at, tp.mobility_notes, tp.updated_at
    FROM travel_private.traveler_profile tp
    JOIN travel_private.consent c
      ON c.subject_ref = tp.subject_ref AND c.purpose = 'profile' AND c.revision = tp.consent_revision
    JOIN travel_private.consent_decision d
      ON (d.subject_ref, d.purpose, d.revision) = (c.subject_ref, c.purpose, c.revision)
    JOIN travel_private.policy p ON (p.purpose, p.version, p.recipient) = (d.purpose, d.policy_version, d.recipient)
    WHERE tp.subject_ref = actor_
      AND d.accepted AND p.active AND d.expires_at > statement_timestamp()
      AND NOT travel_private.fenced(actor_, 'profile', actor_, 'profile', tp.consent_revision)
$read$;

-- Concierge SECURITY DEFINER accessors
CREATE FUNCTION travel_private.open_concierge_session(
    actor_ uuid,
    id_ uuid,
    revision_ bigint,
    title_ text,
    category_ text,
    severity_ text,
    lang_ text,
    sale_id_ uuid,
    branch_id_ uuid,
    place_id_ text,
    order_ref_ text,
    booking_ref_ text
) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $open$
DECLARE
    sid uuid;
BEGIN
    PERFORM travel_private.require_consent(actor_, 'concierge', revision_, 'p09', NULL);
    sid := coalesce(id_, gen_random_uuid());
    IF travel_private.fenced(actor_, 'concierge', sid, 'concierge', revision_) THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'concierge scope unavailable';
    END IF;
    INSERT INTO travel_private.concierge_session (
        subject_ref, id, consent_revision, title, category, severity, preferred_lang,
        linked_sale_id, linked_branch_id, linked_place_id, linked_order_ref, linked_booking_ref
    ) VALUES (
        actor_, sid, revision_, title_, category_, severity_, lang_,
        sale_id_, branch_id_, place_id_, order_ref_, booking_ref_
    )
    ON CONFLICT (subject_ref, id) DO NOTHING;
    RETURN sid;
END
$open$;

CREATE FUNCTION travel_private.append_concierge_message(
    actor_ uuid,
    session_id_ uuid,
    revision_ bigint,
    role_ text,
    body_ text,
    actions_ jsonb
) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $msg$
DECLARE
    sess travel_private.concierge_session;
    next_seq integer;
BEGIN
    PERFORM travel_private.require_consent(actor_, 'concierge', revision_, 'p09', NULL);
    PERFORM pg_advisory_xact_lock(hashtextextended(actor_::text || ':concierge:' || session_id_::text, 900018));
    SELECT * INTO sess FROM travel_private.concierge_session
     WHERE subject_ref = actor_ AND id = session_id_ FOR UPDATE;
    IF NOT FOUND OR sess.consent_revision <> revision_
       OR travel_private.fenced(actor_, 'concierge', session_id_, 'concierge', sess.consent_revision) THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'concierge scope unavailable';
    END IF;
    SELECT coalesce(max(seq), 0) + 1 INTO next_seq
      FROM travel_private.concierge_message
     WHERE subject_ref = actor_ AND session_id = session_id_;
    INSERT INTO travel_private.concierge_message (subject_ref, session_id, seq, role, body, structured_actions)
    VALUES (actor_, session_id_, next_seq, role_, body_, coalesce(actions_, '[]'::jsonb));
    UPDATE travel_private.concierge_session
       SET last_message_at = clock_timestamp()
     WHERE subject_ref = actor_ AND id = session_id_;
    RETURN next_seq;
END
$msg$;

CREATE FUNCTION travel_private.get_concierge_session(actor_ uuid, session_id_ uuid)
RETURNS TABLE(
    id uuid,
    consent_revision bigint,
    title text,
    category text,
    severity text,
    preferred_lang text,
    linked_sale_id uuid,
    linked_branch_id uuid,
    linked_place_id text,
    linked_order_ref text,
    linked_booking_ref text,
    state text,
    escalation_ticket_id uuid,
    created_at timestamptz,
    last_message_at timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $get$
    SELECT s.id, s.consent_revision, s.title, s.category, s.severity, s.preferred_lang,
           s.linked_sale_id, s.linked_branch_id, s.linked_place_id, s.linked_order_ref, s.linked_booking_ref,
           s.state, s.escalation_ticket_id, s.created_at, s.last_message_at
    FROM travel_private.concierge_session s
    JOIN travel_private.consent c
      ON c.subject_ref = s.subject_ref AND c.purpose = 'concierge' AND c.revision = s.consent_revision
    JOIN travel_private.consent_decision d
      ON (d.subject_ref, d.purpose, d.revision) = (c.subject_ref, c.purpose, c.revision)
    JOIN travel_private.policy p ON (p.purpose, p.version, p.recipient) = (d.purpose, d.policy_version, d.recipient)
    WHERE s.subject_ref = actor_ AND s.id = session_id_
      AND d.accepted AND p.active AND d.expires_at > statement_timestamp()
      AND NOT travel_private.fenced(actor_, 'concierge', s.id, 'concierge', s.consent_revision)
$get$;

CREATE FUNCTION travel_private.list_concierge_messages(actor_ uuid, session_id_ uuid)
RETURNS TABLE(
    seq integer,
    role text,
    body text,
    structured_actions jsonb,
    created_at timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $msgs$
    SELECT m.seq, m.role, m.body, m.structured_actions, m.created_at
    FROM travel_private.concierge_message m
    JOIN travel_private.get_concierge_session(actor_, session_id_) s ON s.id = m.session_id
    WHERE m.subject_ref = actor_ AND m.session_id = session_id_
    ORDER BY m.seq ASC
    LIMIT 200
$msgs$;

CREATE FUNCTION travel_private.enqueue_escalation(
    actor_ uuid,
    session_id_ uuid,
    outbox_id_ uuid,
    revision_ bigint,
    category_ text,
    severity_ text,
    snapshot_ jsonb
) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $esc$
DECLARE
    sess travel_private.concierge_session;
    oid uuid;
BEGIN
    PERFORM travel_private.require_consent(actor_, 'concierge', revision_, 'p09', NULL);
    SELECT * INTO sess FROM travel_private.concierge_session
     WHERE subject_ref = actor_ AND id = session_id_ FOR UPDATE;
    IF NOT FOUND OR sess.consent_revision <> revision_
       OR travel_private.fenced(actor_, 'concierge', session_id_, 'concierge', sess.consent_revision) THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'concierge scope unavailable';
    END IF;
    oid := coalesce(outbox_id_, gen_random_uuid());
    INSERT INTO travel_private.issue_escalation_outbox (
        id, subject_ref, session_id, category, severity, context_snapshot
    ) VALUES (
        oid, actor_, session_id_, category_, severity_, snapshot_
    )
    ON CONFLICT (id) DO NOTHING;
    UPDATE travel_private.concierge_session
       SET state = 'escalated', severity = severity_, last_message_at = clock_timestamp()
     WHERE subject_ref = actor_ AND id = session_id_;
    RETURN oid;
END
$esc$;

CREATE FUNCTION travel_private.mark_own_escalation_result(
    actor_ uuid,
    outbox_id_ uuid,
    ticket_id_ uuid,
    state_ text,
    next_retry_ timestamptz,
    err_ text
) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $markown$
DECLARE
    item travel_private.issue_escalation_outbox;
BEGIN
    SELECT * INTO item FROM travel_private.issue_escalation_outbox
     WHERE id = outbox_id_ AND subject_ref = actor_ FOR UPDATE;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    UPDATE travel_private.issue_escalation_outbox
       SET p05_ticket_id = coalesce(ticket_id_, p05_ticket_id),
           dispatch_state = state_,
           attempts = attempts + 1,
           next_retry_at = coalesce(next_retry_, next_retry_at),
           last_error = err_
     WHERE id = outbox_id_ AND subject_ref = actor_;
    IF ticket_id_ IS NOT NULL THEN
        UPDATE travel_private.concierge_session
           SET escalation_ticket_id = ticket_id_, state = 'escalated'
         WHERE subject_ref = actor_ AND id = item.session_id;
    END IF;
    RETURN true;
END
$markown$;

CREATE FUNCTION travel_private.mark_escalation_result(
    outbox_id_ uuid,
    ticket_id_ uuid,
    state_ text,
    next_retry_ timestamptz,
    err_ text
) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $mark$
DECLARE
    item travel_private.issue_escalation_outbox;
BEGIN
    SELECT * INTO item FROM travel_private.issue_escalation_outbox WHERE id = outbox_id_ FOR UPDATE;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    UPDATE travel_private.issue_escalation_outbox
       SET p05_ticket_id = coalesce(ticket_id_, p05_ticket_id),
           dispatch_state = state_,
           attempts = attempts + 1,
           next_retry_at = coalesce(next_retry_, next_retry_at),
           last_error = err_
     WHERE id = outbox_id_;
    IF ticket_id_ IS NOT NULL THEN
        UPDATE travel_private.concierge_session
           SET escalation_ticket_id = ticket_id_, state = 'escalated'
         WHERE subject_ref = item.subject_ref AND id = item.session_id;
    END IF;
    RETURN true;
END
$mark$;

CREATE FUNCTION travel_private.pending_escalations(limit_ integer)
RETURNS TABLE(
    id uuid,
    subject_ref uuid,
    session_id uuid,
    category text,
    severity text,
    context_snapshot jsonb,
    attempts integer
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $pend$
    SELECT o.id, o.subject_ref, o.session_id, o.category, o.severity, o.context_snapshot, o.attempts
    FROM travel_private.issue_escalation_outbox o
    WHERE o.dispatch_state IN ('pending', 'failed')
      AND o.next_retry_at <= clock_timestamp()
      AND o.attempts < 10
    ORDER BY o.next_retry_at ASC, o.created_at ASC
    LIMIT greatest(1, least(coalesce(limit_, 20), 100))
$pend$;

-- Travel memories & Trip Recap SECURITY DEFINER accessors
CREATE FUNCTION travel_private.add_travel_memory(
    actor_ uuid,
    id_ uuid,
    revision_ bigint,
    purpose_ text,
    place_id_ text,
    region_ text,
    branch_id_ uuid,
    sale_id_ uuid,
    payment_ref_ text,
    title_ text,
    note_ text,
    mood_ text,
    lat_ double precision,
    lng_ double precision,
    visited_at_ timestamptz,
    expense_won_ bigint,
    tax_saved_won_ bigint,
    photo_digest_ bytea,
    delete_after_ timestamptz
) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $mem$
DECLARE
    expiry timestamptz;
    mid uuid;
    effective_purpose text;
BEGIN
    effective_purpose := coalesce(nullif(purpose_, ''), 'memories');
    IF effective_purpose NOT IN ('memories', 'memory_journal') THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'memory scope unavailable';
    END IF;
    expiry := travel_private.require_consent(actor_, effective_purpose, revision_, 'p09', NULL);
    mid := coalesce(id_, gen_random_uuid());
    IF delete_after_ IS NULL OR delete_after_ <= clock_timestamp() OR delete_after_ > expiry
       OR travel_private.fenced(actor_, 'memory', mid, effective_purpose, revision_) THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'memory scope unavailable';
    END IF;
    INSERT INTO travel_private.travel_memory (
        subject_ref, id, consent_revision, consent_purpose, place_id, region, branch_id, sale_id,
        linked_payment_ref, title, note, mood, lat, lng, visited_at, expense_won, tax_saved_won,
        photo_digest, delete_after
    ) VALUES (
        actor_, mid, revision_, effective_purpose, place_id_, region_, branch_id_, sale_id_,
        payment_ref_, title_, coalesce(note_, ''), mood_, lat_, lng_,
        coalesce(visited_at_, clock_timestamp()), coalesce(expense_won_, 0), coalesce(tax_saved_won_, 0),
        photo_digest_, delete_after_
    )
    ON CONFLICT (subject_ref, id) DO UPDATE SET
        title = excluded.title,
        note = excluded.note,
        mood = excluded.mood,
        expense_won = excluded.expense_won,
        tax_saved_won = excluded.tax_saved_won
    WHERE travel_private.travel_memory.consent_revision <= excluded.consent_revision;
    RETURN mid;
END
$mem$;

CREATE FUNCTION travel_private.list_travel_memories(actor_ uuid)
RETURNS TABLE(
    id uuid,
    consent_revision bigint,
    consent_purpose text,
    place_id text,
    region text,
    branch_id uuid,
    sale_id uuid,
    linked_payment_ref text,
    title text,
    note text,
    mood text,
    lat double precision,
    lng double precision,
    visited_at timestamptz,
    expense_won bigint,
    tax_saved_won bigint,
    photo_digest bytea,
    delete_after timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $list$
    SELECT m.id, m.consent_revision, m.consent_purpose, m.place_id, m.region, m.branch_id, m.sale_id,
           m.linked_payment_ref, m.title, m.note, m.mood, m.lat, m.lng, m.visited_at,
           m.expense_won, m.tax_saved_won, m.photo_digest, m.delete_after
    FROM travel_private.travel_memory m
    JOIN travel_private.consent c
      ON c.subject_ref = m.subject_ref AND c.purpose = m.consent_purpose AND c.revision = m.consent_revision
    JOIN travel_private.consent_decision d
      ON (d.subject_ref, d.purpose, d.revision) = (c.subject_ref, c.purpose, c.revision)
    JOIN travel_private.policy p ON (p.purpose, p.version, p.recipient) = (d.purpose, d.policy_version, d.recipient)
    WHERE m.subject_ref = actor_
      AND d.accepted AND p.active AND d.expires_at > statement_timestamp()
      AND m.delete_after > statement_timestamp()
      AND NOT travel_private.fenced(actor_, 'memory', m.id, m.consent_purpose, m.consent_revision)
    ORDER BY m.visited_at ASC, m.id ASC
    LIMIT 500
$list$;

CREATE FUNCTION travel_private.save_trip_recap(
    actor_ uuid,
    id_ uuid,
    revision_ bigint,
    purpose_ text,
    trip_title_ text,
    preferred_lang_ text,
    start_at_ timestamptz,
    end_at_ timestamptz,
    total_places_ integer,
    total_distance_km_ double precision,
    total_spent_won_ bigint,
    total_tax_saved_won_ bigint,
    mood_summary_ jsonb,
    highlights_ jsonb,
    narrative_summary_ text,
    farewell_message_ text,
    shareable_markdown_ text
) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $recap$
DECLARE
    rid uuid;
    effective_purpose text;
BEGIN
    effective_purpose := coalesce(nullif(purpose_, ''), 'memories');
    IF effective_purpose NOT IN ('memories', 'memory_journal') THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'recap scope unavailable';
    END IF;
    PERFORM travel_private.require_consent(actor_, effective_purpose, revision_, 'p09', NULL);
    rid := coalesce(id_, gen_random_uuid());
    IF travel_private.fenced(actor_, 'recap', rid, effective_purpose, revision_) THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'recap scope unavailable';
    END IF;
    INSERT INTO travel_private.trip_recap (
        subject_ref, id, consent_revision, consent_purpose, trip_title, preferred_lang,
        start_at, end_at, total_places, total_distance_km, total_spent_won, total_tax_saved_won,
        mood_summary, highlights, narrative_summary, farewell_message, shareable_markdown
    ) VALUES (
        actor_, rid, revision_, effective_purpose, trip_title_, coalesce(preferred_lang_, 'en'),
        start_at_, end_at_, total_places_, total_distance_km_, total_spent_won_, total_tax_saved_won_,
        coalesce(mood_summary_, '{}'::jsonb), coalesce(highlights_, '[]'::jsonb),
        narrative_summary_, coalesce(farewell_message_, ''), coalesce(shareable_markdown_, '')
    )
    ON CONFLICT (subject_ref, id) DO UPDATE SET
        trip_title = excluded.trip_title,
        preferred_lang = excluded.preferred_lang,
        start_at = excluded.start_at,
        end_at = excluded.end_at,
        total_places = excluded.total_places,
        total_distance_km = excluded.total_distance_km,
        total_spent_won = excluded.total_spent_won,
        total_tax_saved_won = excluded.total_tax_saved_won,
        mood_summary = excluded.mood_summary,
        highlights = excluded.highlights,
        narrative_summary = excluded.narrative_summary,
        farewell_message = excluded.farewell_message,
        shareable_markdown = excluded.shareable_markdown,
        generated_at = clock_timestamp();
    RETURN rid;
END
$recap$;

CREATE FUNCTION travel_private.latest_trip_recap(actor_ uuid)
RETURNS TABLE(
    id uuid,
    consent_revision bigint,
    trip_title text,
    preferred_lang text,
    start_at timestamptz,
    end_at timestamptz,
    total_places integer,
    total_distance_km double precision,
    total_spent_won bigint,
    total_tax_saved_won bigint,
    mood_summary jsonb,
    highlights jsonb,
    narrative_summary text,
    farewell_message text,
    shareable_markdown text,
    generated_at timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $latest$
    SELECT r.id, r.consent_revision, r.trip_title, r.preferred_lang, r.start_at, r.end_at,
           r.total_places, r.total_distance_km, r.total_spent_won, r.total_tax_saved_won,
           r.mood_summary, r.highlights, r.narrative_summary, r.farewell_message,
           r.shareable_markdown, r.generated_at
    FROM travel_private.trip_recap r
    JOIN travel_private.consent c
      ON c.subject_ref = r.subject_ref AND c.purpose = r.consent_purpose AND c.revision = r.consent_revision
    JOIN travel_private.consent_decision d
      ON (d.subject_ref, d.purpose, d.revision) = (c.subject_ref, c.purpose, c.revision)
    JOIN travel_private.policy p ON (p.purpose, p.version, p.recipient) = (d.purpose, d.policy_version, d.recipient)
    WHERE r.subject_ref = actor_
      AND d.accepted AND p.active AND d.expires_at > statement_timestamp()
      AND NOT travel_private.fenced(actor_, 'recap', r.id, r.consent_purpose, r.consent_revision)
    ORDER BY r.generated_at DESC, r.id DESC
    LIMIT 1
$latest$;

-- Restore fence cleanup trigger for v3 tables
CREATE FUNCTION travel_private.restore_v3_travel_fence() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $fence$
BEGIN
    IF NEW.kind = 'purpose' THEN
        IF NEW.purpose = 'profile' THEN
            DELETE FROM travel_private.traveler_profile
             WHERE subject_ref = NEW.subject_ref AND consent_revision <= NEW.through_revision;
        ELSIF NEW.purpose = 'concierge' THEN
            DELETE FROM travel_private.concierge_session
             WHERE subject_ref = NEW.subject_ref AND consent_revision <= NEW.through_revision;
        ELSIF NEW.purpose IN ('memories', 'memory_journal') THEN
            DELETE FROM travel_private.travel_memory
             WHERE subject_ref = NEW.subject_ref AND consent_purpose = NEW.purpose AND consent_revision <= NEW.through_revision;
            DELETE FROM travel_private.trip_recap
             WHERE subject_ref = NEW.subject_ref AND consent_purpose = NEW.purpose AND consent_revision <= NEW.through_revision;
        END IF;
    ELSIF NEW.kind = 'object' THEN
        IF NEW.object_kind = 'profile' THEN
            DELETE FROM travel_private.traveler_profile WHERE subject_ref = NEW.subject_ref;
        ELSIF NEW.object_kind = 'concierge' THEN
            DELETE FROM travel_private.concierge_session WHERE subject_ref = NEW.subject_ref AND id = NEW.object_token;
        ELSIF NEW.object_kind = 'memory' THEN
            DELETE FROM travel_private.travel_memory WHERE subject_ref = NEW.subject_ref AND id = NEW.object_token;
        ELSIF NEW.object_kind = 'recap' THEN
            DELETE FROM travel_private.trip_recap WHERE subject_ref = NEW.subject_ref AND id = NEW.object_token;
        END IF;
    END IF;
    RETURN NEW;
END
$fence$;

CREATE TRIGGER restore_v3_travel_fence AFTER INSERT ON travel_private.restore_fence
    FOR EACH ROW EXECUTE FUNCTION travel_private.restore_v3_travel_fence();

-- Least-privilege execution grants
REVOKE ALL ON FUNCTION
    travel_private.upsert_profile(uuid,bigint,text,text,text,text,bigint,text,text,text[],text[],text,text,double precision,double precision,timestamptz,timestamptz,text),
    travel_private.get_profile(uuid),
    travel_private.open_concierge_session(uuid,uuid,bigint,text,text,text,text,uuid,uuid,text,text,text),
    travel_private.append_concierge_message(uuid,uuid,bigint,text,text,jsonb),
    travel_private.get_concierge_session(uuid,uuid),
    travel_private.list_concierge_messages(uuid,uuid),
    travel_private.enqueue_escalation(uuid,uuid,uuid,bigint,text,text,jsonb),
    travel_private.mark_own_escalation_result(uuid,uuid,uuid,text,timestamptz,text),
    travel_private.mark_escalation_result(uuid,uuid,text,timestamptz,text),
    travel_private.pending_escalations(integer),
    travel_private.add_travel_memory(uuid,uuid,bigint,text,text,text,uuid,uuid,text,text,text,text,double precision,double precision,timestamptz,bigint,bigint,bytea,timestamptz),
    travel_private.list_travel_memories(uuid),
    travel_private.save_trip_recap(uuid,uuid,bigint,text,text,text,timestamptz,timestamptz,integer,double precision,bigint,bigint,jsonb,jsonb,text,text,text),
    travel_private.latest_trip_recap(uuid),
    travel_private.restore_v3_travel_fence()
FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
    travel_private.upsert_profile(uuid,bigint,text,text,text,text,bigint,text,text,text[],text[],text,text,double precision,double precision,timestamptz,timestamptz,text),
    travel_private.get_profile(uuid),
    travel_private.open_concierge_session(uuid,uuid,bigint,text,text,text,text,uuid,uuid,text,text,text),
    travel_private.append_concierge_message(uuid,uuid,bigint,text,text,jsonb),
    travel_private.get_concierge_session(uuid,uuid),
    travel_private.list_concierge_messages(uuid,uuid),
    travel_private.enqueue_escalation(uuid,uuid,uuid,bigint,text,text,jsonb),
    travel_private.mark_own_escalation_result(uuid,uuid,uuid,text,timestamptz,text),
    travel_private.add_travel_memory(uuid,uuid,bigint,text,text,text,uuid,uuid,text,text,text,text,double precision,double precision,timestamptz,bigint,bigint,bytea,timestamptz),
    travel_private.list_travel_memories(uuid),
    travel_private.save_trip_recap(uuid,uuid,bigint,text,text,text,timestamptz,timestamptz,integer,double precision,bigint,bigint,jsonb,jsonb,text,text,text),
    travel_private.latest_trip_recap(uuid)
TO nu54_p09_private_user;

GRANT USAGE ON SCHEMA travel_private TO nu54_p09_concierge;
GRANT EXECUTE ON FUNCTION
    travel_private.pending_escalations(integer),
    travel_private.mark_escalation_result(uuid,uuid,text,timestamptz,text)
TO nu54_p09_concierge;
