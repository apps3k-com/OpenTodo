-- Legacy IDs (OpenSpec change legacy-ids, design D4): finds the tasks that had an
-- ID in another tool, in any case of A-Z. Partial, so a task without one costs nothing.
CREATE INDEX IF NOT EXISTS scope_fields_legacy_id ON scope_fields(lower(json_extract(value, '$'))) WHERE entity = 'task' AND field = 'legacy_id';
