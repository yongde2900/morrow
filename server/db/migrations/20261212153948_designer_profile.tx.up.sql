ALTER TABLE designers
    ADD COLUMN line_id text,
    ADD COLUMN phone text,
    ADD COLUMN booking_url text,
    ADD COLUMN hidden_at timestamptz;

CREATE TABLE designer_services (
    id uuid PRIMARY KEY,
    designer_id uuid NOT NULL REFERENCES designers (user_id) ON DELETE CASCADE,
    name text NOT NULL,
    duration_minutes integer,
    price integer NOT NULL,
    price_is_starting boolean NOT NULL,
    position integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX designer_services_designer_position ON designer_services (designer_id, position);
