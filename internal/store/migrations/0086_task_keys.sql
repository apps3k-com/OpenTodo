-- Task keys (OpenSpec change task-keys, design D2). project_prefixes holds each
-- project's key (current = 1) and its earlier ones, so a key belongs to one
-- project of the server. task_numbers is the ledger of the numbers given: rows
-- outlive a purged task, so its number is never given again. A task moved to
-- another sharing scope is a copy, which holds the original's numbers too
-- (a second row for the number, after the original's). Both are server data
-- behind the op log's fields project.key_prefix, project.past_prefixes and
-- task.numbers, and are removed with their project.
CREATE TABLE IF NOT EXISTS project_prefixes (
  prefix TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  current INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS project_prefixes_project ON project_prefixes(project_id);
CREATE TABLE IF NOT EXISTS task_numbers (
  id INTEGER PRIMARY KEY,
  project_id TEXT NOT NULL,
  number INTEGER NOT NULL,
  task_id TEXT NOT NULL,
  UNIQUE (project_id, number, task_id)
);
CREATE INDEX IF NOT EXISTS task_numbers_task ON task_numbers(task_id);
