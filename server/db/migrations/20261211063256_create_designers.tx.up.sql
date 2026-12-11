CREATE TABLE designer_applications (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    status text NOT NULL,
    display_name text NOT NULL,
    shop_name text NOT NULL,
    instagram text NOT NULL,
    skills text[] NOT NULL,
    rejection_reason text,
    created_at timestamptz NOT NULL DEFAULT now(),
    reviewed_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT designer_applications_status_check CHECK (status IN ('pending', 'approved', 'rejected')),
    CONSTRAINT designer_applications_rejection_reason_check CHECK ((status = 'rejected') = (rejection_reason IS NOT NULL)),
    CONSTRAINT designer_applications_reviewed_at_check CHECK ((status = 'pending') = (reviewed_at IS NULL))
);

CREATE UNIQUE INDEX designer_applications_one_pending ON designer_applications (user_id) WHERE status = 'pending';

CREATE INDEX designer_applications_user_created ON designer_applications (user_id, created_at DESC);

CREATE TABLE designers (
    user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    application_id uuid NOT NULL REFERENCES designer_applications (id),
    display_name text NOT NULL,
    instagram text,
    skills text[] NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
