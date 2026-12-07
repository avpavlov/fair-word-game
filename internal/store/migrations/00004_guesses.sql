-- +goose Up

-- Each player's guess in a round: at most one.
CREATE TABLE guesses (
    round_id        bigint NOT NULL REFERENCES rounds (id),
    username        text NOT NULL REFERENCES users (username),
    encrypted_guess bytea NOT NULL, -- salt and word, encrypted by the keystore
    status          text NOT NULL CHECK (status IN ('pending', 'committed', 'revealed')),
    tx_hash         text,           -- the commitGuess transaction, once mined
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (round_id, username)
);

-- +goose Down
DROP TABLE guesses;
