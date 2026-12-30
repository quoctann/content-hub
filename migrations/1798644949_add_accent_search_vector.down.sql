CREATE OR REPLACE FUNCTION public.trg_update_search_vector()
RETURNS trigger AS $$
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('simple', public.unaccent(coalesce(NEW.caption, ''))), 'A') ||
        setweight(to_tsvector('simple', public.unaccent(coalesce(NEW.ocr_text, ''))), 'B') ||
        setweight(to_tsvector('simple', public.unaccent(coalesce(NEW.text_data, ''))), 'C') ||
        setweight(to_tsvector('simple', public.unaccent(coalesce(NEW.title, ''))), 'D');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SET search_path = public;

ALTER TABLE content DISABLE TRIGGER trg_content_update_updated_at_bu;
UPDATE content SET updated_at = updated_at;
ALTER TABLE content ENABLE TRIGGER trg_content_update_updated_at_bu;

DROP INDEX IF EXISTS gin_content__search_vector_accent;

ALTER TABLE content DROP COLUMN IF EXISTS search_vector_accent;
