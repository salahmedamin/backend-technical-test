-- One row per bulk import sent with an idempotency key, so that a retry returns the ads it already created.
CREATE TABLE ad_imports (
    user_id         UUID        NOT NULL,
    idempotency_key TEXT        NOT NULL,
    fingerprint     TEXT        NOT NULL,
    ad_ids          JSONB       NOT NULL DEFAULT '[]',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, idempotency_key)
);
