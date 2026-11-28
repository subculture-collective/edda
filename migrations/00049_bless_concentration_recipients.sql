-- +goose Up
-- One cast identity now owns one to three recipient links (Bless), and each
-- cast records its spell so its fixed duration stays checked.
ALTER TABLE concentration_casts ADD COLUMN spell text NOT NULL DEFAULT 'shield-of-faith';
ALTER TABLE concentration_casts DROP CONSTRAINT concentration_casts_check;
ALTER TABLE concentration_casts ADD CONSTRAINT concentration_casts_duration CHECK (
 (spell = 'shield-of-faith' AND expires_at = started_at + 600) OR
 (spell = 'bless' AND expires_at = started_at + 60)
);
ALTER TABLE concentration_recipients DROP CONSTRAINT concentration_recipients_pkey;
ALTER TABLE concentration_recipients ADD PRIMARY KEY (cast_id, recipient_id);
-- +goose Down
DELETE FROM concentration_casts WHERE spell <> 'shield-of-faith';
ALTER TABLE concentration_recipients DROP CONSTRAINT concentration_recipients_pkey;
ALTER TABLE concentration_recipients ADD PRIMARY KEY (cast_id);
ALTER TABLE concentration_casts DROP CONSTRAINT concentration_casts_duration;
ALTER TABLE concentration_casts ADD CONSTRAINT concentration_casts_check CHECK (expires_at = started_at + 600);
ALTER TABLE concentration_casts DROP COLUMN spell;
