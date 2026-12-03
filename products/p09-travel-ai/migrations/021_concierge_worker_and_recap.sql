-- 021_concierge_worker_and_recap.sql (Additive Design v3.1 extension over 001..020)
-- 1. Adds idempotent operator reply sync storage & SECURITY DEFINER functions for P09 <-> P05 concierge escalation.
-- 2. Grants outbox worker & reply sync EXECUTE permissions to nu54_p09_private_user and nu54_p09_concierge.
-- 3. Adds top_mood to travel_private.trip_recap and returns consent_purpose & top_mood from latest_trip_recap.
-- 4. Expands selective object erasure to support v3 scopes ('profile', 'concierge', 'memory', 'recap').

-- 1. Idempotent external message tracking for P05 operator replies.
ALTER TABLE travel_private.concierge_message
    ADD COLUMN IF NOT EXISTS external_message_id text
    CHECK (external_message_id IS NULL OR length(external_message_id) BETWEEN 1 AND 128);

CREATE UNIQUE INDEX IF NOT EXISTS concierge_message_external_uidx
    ON travel_private.concierge_message (subject_ref, session_id, external_message_id)
    WHERE external_message_id IS NOT NULL;

-- 2. Open escalated sessions query & idempotent operator reply insertion.
CREATE OR REPLACE FUNCTION travel_private.open_escalated_sessions(limit_ integer)
RETURNS TABLE(
    subject_ref uuid,
    session_id uuid,
    p05_ticket_id uuid
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $open_esc$
    SELECT s.subject_ref, s.id AS session_id, s.escalation_ticket_id AS p05_ticket_id
    FROM travel_private.concierge_session s
    JOIN travel_private.consent c
      ON c.subject_ref = s.subject_ref AND c.purpose = 'concierge' AND c.revision = s.consent_revision
    JOIN travel_private.consent_decision d
      ON (d.subject_ref, d.purpose, d.revision) = (c.subject_ref, c.purpose, c.revision)
    JOIN travel_private.policy p
      ON (p.purpose, p.version, p.recipient) = (d.purpose, d.policy_version, d.recipient)
    WHERE s.state = 'escalated'
      AND s.escalation_ticket_id IS NOT NULL
      AND d.accepted AND p.active AND d.expires_at > statement_timestamp()
      AND NOT travel_private.fenced(s.subject_ref, 'concierge', s.id, 'concierge', s.consent_revision)
    ORDER BY s.last_message_at DESC, s.id ASC
    LIMIT greatest(1, least(coalesce(limit_, 50), 200))
$open_esc$;

CREATE OR REPLACE FUNCTION travel_private.append_concierge_operator_message(
    subject_ uuid,
    session_id_ uuid,
    external_message_id_ text,
    body_ text,
    created_at_ timestamptz
) RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $opmsg$
DECLARE
    sess travel_private.concierge_session;
    ext_id text;
    clean_body text;
    next_seq integer;
    msg_ts timestamptz;
BEGIN
    ext_id := nullif(btrim(external_message_id_), '');
    clean_body := btrim(coalesce(body_, ''));
    IF subject_ IS NULL OR session_id_ IS NULL OR ext_id IS NULL OR length(ext_id) > 128
       OR length(clean_body) < 1 OR length(clean_body) > 4000 THEN
        RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'invalid operator message';
    END IF;

    PERFORM pg_advisory_xact_lock(hashtextextended(subject_::text || ':concierge:' || session_id_::text, 900018));

    SELECT * INTO sess
      FROM travel_private.concierge_session
     WHERE subject_ref = subject_ AND id = session_id_
       FOR UPDATE;
    IF NOT FOUND
       OR travel_private.fenced(subject_, 'concierge', session_id_, 'concierge', sess.consent_revision) THEN
        RETURN 0;
    END IF;

    IF NOT EXISTS (
        SELECT 1
        FROM travel_private.consent c
        JOIN travel_private.consent_decision d
          ON (d.subject_ref, d.purpose, d.revision) = (c.subject_ref, c.purpose, c.revision)
        JOIN travel_private.policy p
          ON (p.purpose, p.version, p.recipient) = (d.purpose, d.policy_version, d.recipient)
        WHERE c.subject_ref = subject_
          AND c.purpose = 'concierge'
          AND c.revision = sess.consent_revision
          AND d.accepted AND p.active AND d.expires_at > statement_timestamp()
    ) THEN
        RETURN 0;
    END IF;

    IF EXISTS (
        SELECT 1
        FROM travel_private.concierge_message
        WHERE subject_ref = subject_
          AND session_id = session_id_
          AND external_message_id = ext_id
    ) THEN
        RETURN 0;
    END IF;

    SELECT coalesce(max(seq), 0) + 1 INTO next_seq
      FROM travel_private.concierge_message
     WHERE subject_ref = subject_ AND session_id = session_id_;

    msg_ts := coalesce(created_at_, clock_timestamp());
    IF NOT isfinite(msg_ts) THEN
        msg_ts := clock_timestamp();
    END IF;
    INSERT INTO travel_private.concierge_message (
        subject_ref, session_id, seq, role, body, structured_actions, created_at, external_message_id
    ) VALUES (
        subject_, session_id_, next_seq, 'operator', clean_body, '[]'::jsonb, msg_ts, ext_id
    );

    UPDATE travel_private.concierge_session
       SET last_message_at = greatest(last_message_at, msg_ts)
     WHERE subject_ref = subject_ AND id = session_id_;

    RETURN next_seq;
END
$opmsg$;

-- 3. Add top_mood to trip_recap and align save_trip_recap / latest_trip_recap with Go TripRecap DTO.
ALTER TABLE travel_private.trip_recap
    ADD COLUMN IF NOT EXISTS top_mood text NOT NULL DEFAULT 'happy'
    CHECK (top_mood IN ('happy','amazed','relaxed','hungry','challenged','grateful','inspired'));

UPDATE travel_private.trip_recap r
SET top_mood = coalesce((
    SELECT kv.key
    FROM jsonb_each_text(coalesce(r.mood_summary, '{}'::jsonb)) AS kv(key, val)
    WHERE kv.key IN ('happy','amazed','relaxed','hungry','challenged','grateful','inspired')
      AND kv.val ~ '^[0-9]{1,9}$'
    ORDER BY kv.val::integer DESC, kv.key ASC
    LIMIT 1
), 'happy');

CREATE OR REPLACE FUNCTION travel_private.save_trip_recap(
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
    computed_top_mood text;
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

    SELECT kv.key INTO computed_top_mood
    FROM jsonb_each_text(coalesce(mood_summary_, '{}'::jsonb)) AS kv(key, val)
    WHERE kv.key IN ('happy','amazed','relaxed','hungry','challenged','grateful','inspired')
      AND kv.val ~ '^[0-9]{1,9}$'
    ORDER BY kv.val::integer DESC, kv.key ASC
    LIMIT 1;
    computed_top_mood := coalesce(computed_top_mood, 'happy');

    INSERT INTO travel_private.trip_recap (
        subject_ref, id, consent_revision, consent_purpose, trip_title, preferred_lang,
        start_at, end_at, total_places, total_distance_km, total_spent_won, total_tax_saved_won,
        mood_summary, top_mood, highlights, narrative_summary, farewell_message, shareable_markdown
    ) VALUES (
        actor_, rid, revision_, effective_purpose, trip_title_, coalesce(preferred_lang_, 'en'),
        start_at_, end_at_, total_places_, total_distance_km_, total_spent_won_, total_tax_saved_won_,
        coalesce(mood_summary_, '{}'::jsonb), computed_top_mood, coalesce(highlights_, '[]'::jsonb),
        narrative_summary_, coalesce(farewell_message_, ''), coalesce(shareable_markdown_, '')
    )
    ON CONFLICT (subject_ref, id) DO UPDATE SET
        consent_revision = excluded.consent_revision,
        consent_purpose = excluded.consent_purpose,
        trip_title = excluded.trip_title,
        preferred_lang = excluded.preferred_lang,
        start_at = excluded.start_at,
        end_at = excluded.end_at,
        total_places = excluded.total_places,
        total_distance_km = excluded.total_distance_km,
        total_spent_won = excluded.total_spent_won,
        total_tax_saved_won = excluded.total_tax_saved_won,
        mood_summary = excluded.mood_summary,
        top_mood = excluded.top_mood,
        highlights = excluded.highlights,
        narrative_summary = excluded.narrative_summary,
        farewell_message = excluded.farewell_message,
        shareable_markdown = excluded.shareable_markdown,
        generated_at = clock_timestamp();
    RETURN rid;
END
$recap$;

DROP FUNCTION travel_private.latest_trip_recap(uuid);

CREATE FUNCTION travel_private.latest_trip_recap(actor_ uuid)
RETURNS TABLE(
    id uuid,
    consent_revision bigint,
    consent_purpose text,
    trip_title text,
    preferred_lang text,
    start_at timestamptz,
    end_at timestamptz,
    total_places integer,
    total_distance_km double precision,
    total_spent_won bigint,
    total_tax_saved_won bigint,
    mood_summary jsonb,
    top_mood text,
    highlights jsonb,
    narrative_summary text,
    farewell_message text,
    shareable_markdown text,
    generated_at timestamptz
)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $latest$
    SELECT r.id, r.consent_revision, r.consent_purpose, r.trip_title, r.preferred_lang, r.start_at, r.end_at,
           r.total_places, r.total_distance_km, r.total_spent_won, r.total_tax_saved_won,
           r.mood_summary, r.top_mood, r.highlights, r.narrative_summary, r.farewell_message,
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

-- 4. Expand selective erasure targets & worker cleanup across v3 object scopes ('profile', 'concierge', 'memory', 'recap').
ALTER TABLE travel_private.erasure_target DROP CONSTRAINT erasure_target_kind_check;
ALTER TABLE travel_private.erasure_target ADD CONSTRAINT erasure_target_kind_check
    CHECK (kind IN ('record','job','review','visit-claim','profile','concierge','memory','recap'));

CREATE OR REPLACE FUNCTION travel_private.request_v3_object_erasure(
    actor_ uuid,
    key_ uuid,
    object_ uuid,
    kind_ text
) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $v3erase$
DECLARE
    prior travel_private.erasure_request;
    exists_target boolean;
BEGIN
    IF actor_ IS NULL OR key_ IS NULL OR object_ IS NULL
       OR kind_ NOT IN ('profile', 'concierge', 'memory', 'recap') THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'erasure scope unavailable';
    END IF;

    PERFORM pg_advisory_xact_lock(hashtextextended(actor_::text || ':' || kind_, 900018));

    SELECT r.* INTO prior
      FROM travel_private.erasure_request r
     WHERE (r.subject_ref, r.id) = (actor_, key_);
    IF FOUND AND (prior.source_id <> object_ OR NOT EXISTS (
        SELECT 1 FROM travel_private.erasure_target t
         WHERE (t.subject_ref, t.request_id, t.kind, t.target) = (actor_, key_, kind_, object_)
    )) THEN
        RAISE EXCEPTION USING ERRCODE = 'P1801', MESSAGE = 'erasure conflict';
    END IF;

    SELECT r.* INTO prior
      FROM travel_private.erasure_request r
      JOIN travel_private.erasure_target t
        ON (r.subject_ref, r.id) = (t.subject_ref, t.request_id)
     WHERE (r.subject_ref, t.kind, t.target) = (actor_, kind_, object_);
    IF FOUND THEN
        RETURN prior.id;
    END IF;

    IF kind_ = 'profile' THEN
        exists_target := (object_ = actor_) AND EXISTS (
            SELECT 1 FROM travel_private.traveler_profile WHERE subject_ref = actor_
        );
    ELSIF kind_ = 'concierge' THEN
        exists_target := EXISTS (
            SELECT 1 FROM travel_private.concierge_session WHERE subject_ref = actor_ AND id = object_
        );
    ELSIF kind_ = 'memory' THEN
        exists_target := EXISTS (
            SELECT 1 FROM travel_private.travel_memory WHERE subject_ref = actor_ AND id = object_
        );
    ELSIF kind_ = 'recap' THEN
        exists_target := EXISTS (
            SELECT 1 FROM travel_private.trip_recap WHERE subject_ref = actor_ AND id = object_
        );
    ELSE
        exists_target := false;
    END IF;

    IF NOT exists_target THEN
        RAISE EXCEPTION USING ERRCODE = '42501', MESSAGE = 'erasure scope unavailable';
    END IF;

    INSERT INTO travel_private.erasure_request(subject_ref, id, source_id)
    VALUES (actor_, key_, object_);
    INSERT INTO travel_private.erasure_target(subject_ref, request_id, kind, target)
    VALUES (actor_, key_, kind_, object_);
    RETURN key_;
END
$v3erase$;

CREATE OR REPLACE FUNCTION travel_private.finish_v3_object_erasure() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $v3fin$
BEGIN
    DELETE FROM travel_private.traveler_profile p
     USING travel_private.erasure_target t
     WHERE p.subject_ref = t.subject_ref
       AND (t.subject_ref, t.request_id, t.kind) = (NEW.subject_ref, NEW.id, 'profile');

    DELETE FROM travel_private.concierge_session s
     USING travel_private.erasure_target t
     WHERE (s.subject_ref, s.id) = (t.subject_ref, t.target)
       AND (t.subject_ref, t.request_id, t.kind) = (NEW.subject_ref, NEW.id, 'concierge');

    DELETE FROM travel_private.travel_memory m
     USING travel_private.erasure_target t
     WHERE (m.subject_ref, m.id) = (t.subject_ref, t.target)
       AND (t.subject_ref, t.request_id, t.kind) = (NEW.subject_ref, NEW.id, 'memory');

    DELETE FROM travel_private.trip_recap r
     USING travel_private.erasure_target t
     WHERE (r.subject_ref, r.id) = (t.subject_ref, t.target)
       AND (t.subject_ref, t.request_id, t.kind) = (NEW.subject_ref, NEW.id, 'recap');

    RETURN NEW;
END
$v3fin$;

DROP TRIGGER IF EXISTS finish_v3_object_erasure ON travel_private.erasure_request;
CREATE TRIGGER finish_v3_object_erasure AFTER UPDATE OF journaled_at ON travel_private.erasure_request
    FOR EACH ROW WHEN (OLD.journaled_at IS NULL AND NEW.journaled_at IS NOT NULL)
    EXECUTE FUNCTION travel_private.finish_v3_object_erasure();

CREATE OR REPLACE FUNCTION travel_private.selected_erasure_status_v2(actor_ uuid, key_ uuid)
RETURNS TABLE(status text, local_device_ack boolean, provider_pending boolean, backup_expiry timestamptz, local_device_evidence text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $status$
    SELECT s.*, CASE WHEN EXISTS(SELECT FROM travel_private.erasure_target t
                         WHERE (t.subject_ref, t.request_id) = (actor_, key_)
                           AND t.kind IN ('review','visit-claim','profile','concierge','memory','recap')) THEN 'not-applicable'
                    WHEN NOT s.local_device_ack THEN 'none'
                    WHEN e.installation_proof_digest IS NULL THEN 'subject-reported'
                    ELSE 'installation-reported' END
    FROM travel_private.selected_erasure_status(actor_, key_) s
    JOIN travel_private.erasure_request e ON e.subject_ref = actor_ AND e.id = key_
$status$;

-- 5. Least-privilege execution grants (zero direct table access granted).
REVOKE ALL ON FUNCTION
    travel_private.open_escalated_sessions(integer),
    travel_private.append_concierge_operator_message(uuid,uuid,text,text,timestamptz),
    travel_private.latest_trip_recap(uuid),
    travel_private.request_v3_object_erasure(uuid,uuid,uuid,text),
    travel_private.finish_v3_object_erasure()
FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
    travel_private.pending_escalations(integer),
    travel_private.mark_escalation_result(uuid,uuid,text,timestamptz,text),
    travel_private.open_escalated_sessions(integer),
    travel_private.append_concierge_operator_message(uuid,uuid,text,text,timestamptz),
    travel_private.latest_trip_recap(uuid),
    travel_private.request_v3_object_erasure(uuid,uuid,uuid,text)
TO nu54_p09_private_user;

GRANT EXECUTE ON FUNCTION
    travel_private.pending_escalations(integer),
    travel_private.mark_escalation_result(uuid,uuid,text,timestamptz,text),
    travel_private.open_escalated_sessions(integer),
    travel_private.append_concierge_operator_message(uuid,uuid,text,text,timestamptz)
TO nu54_p09_concierge;
