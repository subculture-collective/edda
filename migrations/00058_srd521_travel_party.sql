-- +goose Up
CREATE TABLE srd521_travel_parties (
    campaign_id UUID PRIMARY KEY REFERENCES campaigns(id) ON DELETE CASCADE,
    location_id UUID NOT NULL REFERENCES locations(id) ON DELETE CASCADE,
    revision UUID NOT NULL,
    member_ids UUID[] NOT NULL CHECK (cardinality(member_ids) BETWEEN 1 AND 12)
);
-- +goose Down
DROP TABLE srd521_travel_parties;
