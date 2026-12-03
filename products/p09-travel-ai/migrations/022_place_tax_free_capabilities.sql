-- 022_place_tax_free_capabilities.sql (Additive constraint update over 001..021)
-- Allows tax_free and instant_tax_free capabilities alongside booking and pickup
-- on travel.place without altering any table columns tracked in field-purpose.json.

DO $place_caps$
DECLARE
    cname text;
BEGIN
    FOR cname IN
        SELECT conname
        FROM pg_catalog.pg_constraint
        WHERE conrelid = 'travel.place'::regclass
          AND contype = 'c'
          AND pg_catalog.pg_get_constraintdef(oid) LIKE '%capabilities <@%'
    LOOP
        EXECUTE format('ALTER TABLE travel.place DROP CONSTRAINT %I', cname);
    END LOOP;
END
$place_caps$;

ALTER TABLE travel.place
    ADD CONSTRAINT place_capabilities_check
    CHECK (capabilities <@ ARRAY['booking','pickup','tax_free','instant_tax_free']::text[]);
