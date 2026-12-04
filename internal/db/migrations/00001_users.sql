-- +goose Up
CREATE TABLE users (
    username      text PRIMARY KEY,
    role          text NOT NULL CHECK (role IN ('player', 'gamemaster')),
    address       text NOT NULL UNIQUE,  -- Ethereum address, 0x-prefixed
    encrypted_key bytea NOT NULL,        -- private key, encrypted by the keystore
    api_key_hash  bytea NOT NULL UNIQUE, -- SHA-256 of the API key
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE users;
