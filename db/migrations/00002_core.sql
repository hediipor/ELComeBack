-- +goose Up
CREATE TABLE shops (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug             text NOT NULL UNIQUE,
    name             text NOT NULL,
    email            text NOT NULL UNIQUE,
    password_hash    text NOT NULL,
    reward_threshold int  NOT NULL DEFAULT 6 CHECK (reward_threshold > 0),
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE clients (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    shop_id    bigint NOT NULL REFERENCES shops ON DELETE CASCADE,
    name       text NOT NULL,
    phone      text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (shop_id, phone)
);

CREATE TABLE visits (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client_id  bigint NOT NULL REFERENCES clients ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('stamp', 'redeem')),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX visits_client_idx ON visits (client_id, created_at);

CREATE TABLE reminders_sent (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client_id bigint NOT NULL REFERENCES clients ON DELETE CASCADE,
    sent_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX reminders_sent_client_idx ON reminders_sent (client_id, sent_at);

-- +goose Down
DROP TABLE reminders_sent, visits, clients, shops;
