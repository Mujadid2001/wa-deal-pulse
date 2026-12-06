-- +goose Up
ALTER TABLE whatsapp_numbers ADD COLUMN owner_last_inbound_at timestamptz;
ALTER TABLE clients ADD COLUMN last_brief_on date;

-- +goose Down
ALTER TABLE clients DROP COLUMN last_brief_on;
ALTER TABLE whatsapp_numbers DROP COLUMN owner_last_inbound_at;
