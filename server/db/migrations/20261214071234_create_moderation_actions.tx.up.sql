CREATE TABLE moderation_actions (
    id uuid PRIMARY KEY,
    target_type text NOT NULL,
    target_id uuid NOT NULL,
    action text NOT NULL,
    reason text,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT moderation_actions_target_type_check CHECK (target_type IN ('work')),
    CONSTRAINT moderation_actions_action_check CHECK (action IN ('hide', 'unhide'))
);

CREATE INDEX moderation_actions_target ON moderation_actions (target_type, target_id);
