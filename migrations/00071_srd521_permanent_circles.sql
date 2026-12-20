-- +goose Up
CREATE TABLE srd521_circle_floors (
    id uuid PRIMARY KEY,
    campaign_id uuid NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    scene_id uuid NOT NULL,
    plane text NOT NULL CHECK (length(plane) BETWEEN 1 AND 80),
    east integer NOT NULL CHECK (east BETWEEN -1000000 AND 1000000),
    north integer NOT NULL CHECK (north BETWEEN -1000000 AND 1000000),
    elevation integer NOT NULL CHECK (elevation BETWEEN -1000000 AND 1000000),
    author_id uuid NOT NULL REFERENCES users(id),
    recorded_at integer NOT NULL CHECK (recorded_at >= 0),
    sigil text CHECK (length(sigil) BETWEEN 1 AND 120),
    permanent_at integer CHECK (permanent_at >= recorded_at),
    provenance text CHECK (provenance IN ('preexisting-gm-attested', 'consecutive-paid-casts')),
    CHECK ((sigil IS NULL AND permanent_at IS NULL AND provenance IS NULL) OR
           (sigil IS NOT NULL AND permanent_at IS NOT NULL AND provenance IS NOT NULL)),
    FOREIGN KEY (scene_id, campaign_id) REFERENCES locations(id, campaign_id) ON DELETE CASCADE,
    UNIQUE (campaign_id, id),
    UNIQUE (campaign_id, scene_id, plane, east, north, elevation),
    UNIQUE (campaign_id, sigil)
);
CREATE TABLE srd521_circle_paid_days (
    campaign_id uuid NOT NULL,
    floor_id uuid NOT NULL,
    caster_id uuid NOT NULL,
    cast_id uuid NOT NULL UNIQUE,
    completed_at integer NOT NULL CHECK (completed_at >= 0),
    completed_day integer GENERATED ALWAYS AS (completed_at / 86400) STORED,
    streak integer NOT NULL CHECK (streak BETWEEN 1 AND 365),
    FOREIGN KEY (campaign_id, floor_id) REFERENCES srd521_circle_floors(campaign_id, id) ON DELETE CASCADE,
    FOREIGN KEY (caster_id, campaign_id) REFERENCES player_characters(id, campaign_id) ON DELETE CASCADE,
    PRIMARY KEY (campaign_id, floor_id, caster_id, completed_day)
);

-- +goose Down
DROP TABLE srd521_circle_paid_days;
DROP TABLE srd521_circle_floors;
