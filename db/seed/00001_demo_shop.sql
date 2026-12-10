-- Local dev only (`make seed`). Login: demo@raj3a.test / demo-raj3a-2026
-- +goose Up
CREATE EXTENSION IF NOT EXISTS pgcrypto;
INSERT INTO shops (slug, name, email, password_hash)
VALUES ('salon-el-houma', 'صالون الحومة', 'demo@raj3a.test', crypt('demo-raj3a-2026', gen_salt('bf', 10)))
ON CONFLICT DO NOTHING;
-- Central Tunis
UPDATE shops SET latitude = 36.8008, longitude = 10.1800 WHERE slug = 'salon-el-houma' AND latitude IS NULL;
