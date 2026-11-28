-- +goose Up
-- A character name must show something, as domain.CharacterNameBlank requires:
-- at least one character that is not white space, a control, a format character
-- such as U+200B, a variation selector or another code point that is not drawn.
-- The class lists those code points itself, because [[:space:]] depends on the
-- database's locale. docs/data-checks/blank-character-names.sql uses the same
-- pattern.

-- Refuse with the reason instead of PostgreSQL's constraint error. Nothing is
-- renamed or deleted here: a person has to choose each name.
-- +goose StatementBegin
DO $$
DECLARE
  blank bigint;
BEGIN
  SELECT count(*) INTO blank FROM player_characters
  WHERE name !~ '[^\u0001- \u007F- ­͏؀-؅؜۝܏࢐࢑࣢ᅟᅠ ឴឵᠋-᠏ -‏ -  -⁯　ㅤ︀-️﻿ﾠ￰-￻\U000110BD\U000110CD\U00013430-\U0001343F\U0001BCA0-\U0001BCA3\U0001D173-\U0001D17A\U000E0000-\U000E0FFF]';
  IF blank > 0 THEN
    RAISE EXCEPTION 'cannot add player_characters_name_not_blank: % player character(s) have a blank name. Nothing was changed. List them with docs/data-checks/blank-character-names.sql, rename them and run the migration again.', blank;
  END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE player_characters
  ADD CONSTRAINT player_characters_name_not_blank
  CHECK (name ~ '[^\u0001- \u007F- ­͏؀-؅؜۝܏࢐࢑࣢ᅟᅠ ឴឵᠋-᠏ -‏ -  -⁯　ㅤ︀-️﻿ﾠ￰-￻\U000110BD\U000110CD\U00013430-\U0001343F\U0001BCA0-\U0001BCA3\U0001D173-\U0001D17A\U000E0000-\U000E0FFF]');

-- +goose Down
ALTER TABLE player_characters
  DROP CONSTRAINT player_characters_name_not_blank;
