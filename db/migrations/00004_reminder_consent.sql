-- Reminders are advertising: the client has to ask for them, so nobody is opted in by default.
-- +goose Up
ALTER TABLE clients ADD COLUMN reminders_ok boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE clients DROP COLUMN reminders_ok;
