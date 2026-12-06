-- +goose Up

-- After a round's deadline the service reveals its solution, then its guesses:
-- both get a revealed status.
ALTER TABLE rounds DROP CONSTRAINT rounds_status_check;
ALTER TABLE rounds ADD CONSTRAINT rounds_status_check CHECK (status IN ('pending', 'started', 'revealed'));
ALTER TABLE guesses DROP CONSTRAINT guesses_status_check;
ALTER TABLE guesses ADD CONSTRAINT guesses_status_check CHECK (status IN ('pending', 'committed', 'revealed'));

-- +goose Down
ALTER TABLE guesses DROP CONSTRAINT guesses_status_check;
ALTER TABLE guesses ADD CONSTRAINT guesses_status_check CHECK (status IN ('pending', 'committed'));
ALTER TABLE rounds DROP CONSTRAINT rounds_status_check;
ALTER TABLE rounds ADD CONSTRAINT rounds_status_check CHECK (status IN ('pending', 'started'));
