-- GET /api/tasks?batch_id=... orders by created_at then task_id. The original
-- index only covered batch_id, so SQLite still had to sort the batch.
CREATE INDEX IF NOT EXISTS idx_tasks_batch_created
  ON tasks(batch_id, created_at, task_id);
