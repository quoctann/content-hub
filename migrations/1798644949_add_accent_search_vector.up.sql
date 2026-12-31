-- Search mixes Vietnamese (title, ocr_text, text_data) with machine-generated
-- English captions. Two vectors keep both searchable:
--   search_vector:        accents stripped, so "di lam" and misread OCR match.
--   search_vector_accent: accents kept, so "ổn" differs from the English "on"
--                         and "cat" from "cắt".
-- Captions have the lowest weight and are also stemmed as English in both.
-- NFC makes composed and decomposed input produce the same lexemes.
ALTER TABLE content ADD COLUMN IF NOT EXISTS search_vector_accent tsvector;

CREATE OR REPLACE FUNCTION public.trg_update_search_vector()
RETURNS trigger AS $$
DECLARE
    v_title     TEXT := normalize(coalesce(NEW.title, ''), NFC);
    v_ocr_text  TEXT := normalize(coalesce(NEW.ocr_text, ''), NFC);
    v_text_data TEXT := normalize(coalesce(NEW.text_data, ''), NFC);
    v_caption   TEXT := normalize(coalesce(NEW.caption, ''), NFC);
BEGIN
    NEW.search_vector :=
        setweight(to_tsvector('simple', public.unaccent(v_title)), 'A') ||
        setweight(to_tsvector('simple', public.unaccent(v_ocr_text)), 'B') ||
        setweight(to_tsvector('simple', public.unaccent(v_text_data)), 'C') ||
        setweight(to_tsvector('simple', public.unaccent(v_caption)), 'D') ||
        setweight(to_tsvector('english', public.unaccent(v_caption)), 'D');
    NEW.search_vector_accent :=
        setweight(to_tsvector('simple', v_title), 'A') ||
        setweight(to_tsvector('simple', v_ocr_text), 'B') ||
        setweight(to_tsvector('simple', v_text_data), 'C') ||
        setweight(to_tsvector('simple', v_caption), 'D') ||
        setweight(to_tsvector('english', v_caption), 'D');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql SET search_path = public;

-- Backfill through the trigger, without marking every row as just updated.
ALTER TABLE content DISABLE TRIGGER trg_content_update_updated_at_bu;
UPDATE content SET updated_at = updated_at;
ALTER TABLE content ENABLE TRIGGER trg_content_update_updated_at_bu;

CREATE INDEX IF NOT EXISTS gin_content__search_vector_accent ON content USING GIN (search_vector_accent);
