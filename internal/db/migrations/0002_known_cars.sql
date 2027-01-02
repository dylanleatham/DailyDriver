ALTER TABLE today_state
    ADD COLUMN known_car_ids bigint[] NOT NULL DEFAULT '{}',
    ADD COLUMN known_for_car_id bigint NULL;
