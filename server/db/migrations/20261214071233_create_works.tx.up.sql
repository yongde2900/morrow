CREATE TABLE style_categories (
    id text PRIMARY KEY,
    name text NOT NULL,
    position integer NOT NULL
);

INSERT INTO style_categories (id, name, position) VALUES ('hair', '美髮', 0);

CREATE TABLE style_tags (
    id uuid PRIMARY KEY,
    category_id text NOT NULL REFERENCES style_categories (id),
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX style_tags_category_name ON style_tags (category_id, name);

INSERT INTO style_tags (id, category_id, name)
SELECT gen_random_uuid(), 'hair', name
FROM unnest(ARRAY[
    '層次剪', '鎖骨髮', '奶茶棕', '霧感', '挑染', '羊毛捲', '韓系', '空氣瀏海',
    '漸層染', '漂髮', '燙髮', '護髮', '短髮', '長髮', '編髮', '八字瀏海'
]) AS name;

CREATE TABLE works (
    id uuid PRIMARY KEY,
    designer_id uuid NOT NULL REFERENCES designers (user_id),
    video_id text NOT NULL UNIQUE,
    status text NOT NULL,
    description text NOT NULL DEFAULT '',
    service_id uuid REFERENCES designer_services (id) ON DELETE SET NULL,
    cover_time_ms integer NOT NULL,
    duration_ms integer,
    width integer,
    height integer,
    failure_reason text,
    hidden_reason text,
    owner_hidden_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    CONSTRAINT works_status_check CHECK (status IN ('processing', 'failed', 'published', 'hidden')),
    CONSTRAINT works_failure_reason_check CHECK (failure_reason IN ('transcode_failed', 'upload_expired', 'not_vertical', 'too_long'))
);

CREATE INDEX works_designer_created ON works (designer_id, created_at DESC, id DESC);

CREATE INDEX works_service_id ON works (service_id);

CREATE INDEX works_status_created ON works (status, created_at);

CREATE TABLE work_style_tags (
    work_id uuid NOT NULL REFERENCES works (id) ON DELETE CASCADE,
    tag_id uuid NOT NULL REFERENCES style_tags (id),
    position integer NOT NULL,
    PRIMARY KEY (work_id, tag_id)
);

CREATE INDEX work_style_tags_tag_id ON work_style_tags (tag_id);
