CREATE TABLE staff_groups (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    archived_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX staff_groups_name_idx ON staff_groups (lower(name)) WHERE archived_at IS NULL;

CREATE TABLE staff_group_permissions (
    group_id   TEXT NOT NULL REFERENCES staff_groups (id),
    permission TEXT NOT NULL,
    PRIMARY KEY (group_id, permission)
);

CREATE TABLE staff_group_members (
    group_id TEXT NOT NULL REFERENCES staff_groups (id),
    user_id  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    added_by TEXT NOT NULL,
    added_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (group_id, user_id)
);

CREATE INDEX staff_group_members_user_id_idx ON staff_group_members (user_id);
