-- +goose Up

-- After a round's reveal window the service finalizes it: the contract mints
-- the medals, or voids the round if its solution was never revealed.
ALTER TABLE rounds DROP CONSTRAINT rounds_status_check;
ALTER TABLE rounds ADD CONSTRAINT rounds_status_check CHECK (status IN ('pending', 'started', 'revealed', 'finalized'));

-- Medals minted on chain, as read from the contract's MedalAwarded events.
CREATE TABLE medals (
    token_id bigint PRIMARY KEY,                      -- round id x 10 + rank
    round_id bigint NOT NULL REFERENCES rounds (id),
    rank     smallint NOT NULL CHECK (rank BETWEEN 1 AND 3), -- 1 gold, 2 silver, 3 bronze
    winner   text NOT NULL REFERENCES users (username),
    holder   text NOT NULL REFERENCES users (username) -- who holds it now
);

-- +goose Down
DROP TABLE medals;
ALTER TABLE rounds DROP CONSTRAINT rounds_status_check;
ALTER TABLE rounds ADD CONSTRAINT rounds_status_check CHECK (status IN ('pending', 'started', 'revealed'));
