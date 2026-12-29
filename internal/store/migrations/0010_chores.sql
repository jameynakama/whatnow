-- A chore repeats every every_days or is a one-off due on due_on. A repeating one's level is how
-- clean it was on level_on; how clean it is now is worked out from there.
CREATE TABLE rooms (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT
);

CREATE TABLE chores (
    id INTEGER PRIMARY KEY,
    room_id INTEGER NOT NULL REFERENCES rooms(id),
    title TEXT NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    effort TEXT NOT NULL,
    mess_factor INTEGER NOT NULL,
    every_days INTEGER,
    due_on TEXT,
    level REAL NOT NULL DEFAULT 0,
    level_on TEXT,
    last_done_on TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT
);
CREATE INDEX chores_room ON chores(room_id);

-- Set on a task that brings a chore into today.
ALTER TABLE tasks ADD COLUMN chore_id INTEGER REFERENCES chores(id);
CREATE INDEX tasks_chore ON tasks(chore_id);
