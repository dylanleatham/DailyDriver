CREATE TABLE cars (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug              text        NOT NULL UNIQUE,
    brand             text        NOT NULL,
    name              text        NOT NULL,
    summary           text        NOT NULL,
    year_introduced   integer     NOT NULL,
    kind              text        NOT NULL,
    in_production     boolean     NOT NULL DEFAULT false,
    new_price_usd     integer     NULL,
    price_as_of       date        NULL,
    price_source_url  text        NULL,
    photo_key         text        NOT NULL,
    photo_source_url  text        NULL,
    photo_credit      text        NULL,
    photo_license     text        NULL,
    fact_sources      jsonb       NOT NULL DEFAULT '[]',
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE learned_cars (
    car_id     bigint      PRIMARY KEY REFERENCES cars (id),
    learned_at timestamptz NOT NULL,
    is_extra   boolean     NOT NULL DEFAULT false
);

CREATE TABLE today_state (
    id         smallint    PRIMARY KEY CHECK (id = 1),
    car_id     bigint      NULL REFERENCES cars (id),
    offered_at timestamptz NULL
);

INSERT INTO today_state (id, car_id, offered_at) VALUES (1, NULL, NULL);
