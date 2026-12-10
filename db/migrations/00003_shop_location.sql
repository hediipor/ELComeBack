-- +goose Up
ALTER TABLE shops
    ADD COLUMN latitude  double precision CHECK (latitude BETWEEN -90 AND 90),
    ADD COLUMN longitude double precision CHECK (longitude BETWEEN -180 AND 180),
    ADD CONSTRAINT shops_location_complete CHECK ((latitude IS NULL) = (longitude IS NULL));

-- +goose Down
ALTER TABLE shops DROP COLUMN latitude, DROP COLUMN longitude;
