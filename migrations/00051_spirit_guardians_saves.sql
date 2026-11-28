-- +goose Up
-- A Spirit Guardians cast is a 10-minute concentration cast. Each creature
-- saves against it at most once per turn: one row per cast, creature and turn.
-- The record column holds the private save (die and modifier included).
ALTER TABLE concentration_casts DROP CONSTRAINT concentration_casts_duration;
ALTER TABLE concentration_casts ADD CONSTRAINT concentration_casts_duration CHECK (
 (spell = 'shield-of-faith' AND expires_at = started_at + 600) OR
 (spell = 'bless' AND expires_at = started_at + 60) OR
 (spell = 'spirit-guardians' AND expires_at = started_at + 600)
);
CREATE TABLE emanation_saves (
 cast_id uuid NOT NULL REFERENCES concentration_casts(id) ON DELETE CASCADE,
 creature_id uuid NOT NULL,
 encounter_id uuid NOT NULL,
 turn_sequence integer NOT NULL CHECK (turn_sequence >= 1),
 round integer NOT NULL CHECK (round >= 1),
 turn_owner_id uuid NOT NULL,
 action_id uuid NOT NULL,
 record jsonb NOT NULL,
 PRIMARY KEY (cast_id, creature_id, encounter_id, turn_sequence)
);
-- +goose Down
DROP TABLE emanation_saves;
DELETE FROM concentration_casts WHERE spell = 'spirit-guardians';
ALTER TABLE concentration_casts DROP CONSTRAINT concentration_casts_duration;
ALTER TABLE concentration_casts ADD CONSTRAINT concentration_casts_duration CHECK (
 (spell = 'shield-of-faith' AND expires_at = started_at + 600) OR
 (spell = 'bless' AND expires_at = started_at + 60)
);
