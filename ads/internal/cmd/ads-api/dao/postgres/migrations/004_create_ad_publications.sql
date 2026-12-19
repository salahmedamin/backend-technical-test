-- One row per ad created manually, used to enforce the publication quota.
-- Imported ads are not recorded, and rows outlive their ad: there is no foreign key on purpose.
CREATE TABLE ad_publications (
    ad_id      BIGINT      PRIMARY KEY,
    user_id    UUID        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ad_publications_user_id_created_at_idx ON ad_publications (user_id, created_at DESC);
