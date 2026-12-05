CREATE TABLE IF NOT EXISTS tasks (
  task_id     TEXT PRIMARY KEY,
  batch_id    TEXT NOT NULL,
  filename    TEXT NOT NULL,
  filter      TEXT NOT NULL,
  status      TEXT NOT NULL,
  worker_id   TEXT,
  duration_ms INTEGER,
  error       TEXT,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_tasks_batch_id ON tasks(batch_id);
CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);
CREATE INDEX IF NOT EXISTS idx_tasks_created_at ON tasks(created_at);
