package sync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/OpenTodoApp/opentodo/internal/ids"
	"github.com/OpenTodoApp/opentodo/internal/store"
	"github.com/OpenTodoApp/opentodo/internal/taskkey"
)

// Task keys (OpenSpec change task-keys). A project may have a key (OT); the
// server then numbers its tasks (OT-12) in the batch that brings them, because
// two offline devices cannot both know the next number (design D1). The tables
// project_prefixes and task_numbers are the truth about who holds what; the op
// fields project.past_prefixes and task.numbers repeat it to the devices.

// ReasonKeyTaken refuses a project key that belongs to another project of the
// server, without saying which (design D5).
const ReasonKeyTaken = "key_taken"

// maxNumberClaim is how far above a project's highest number a device's claim
// may reach (design D6), so one bad client cannot use up the range.
const maxNumberClaim = 10_000

// checkKeyPrefix refuses a project key that breaks the rule or belongs to
// another project.
func (r *resolver) checkKeyPrefix(op Op) (string, error) {
	if IsNull(op.Value) {
		return "", nil
	}
	prefix := StringOf(op.Value)
	if !taskkey.ValidPrefix(prefix) {
		return ReasonInvalid, nil
	}
	owner, err := prefixOwner(r.ctx, r.tx, prefix)
	if err != nil {
		return "", err
	}
	if owner != "" && owner != op.EntityID {
		return ReasonKeyTaken, nil
	}
	return "", nil
}

// prefixOwner is the project a key belongs to, now or from earlier; "" when free.
func prefixOwner(ctx context.Context, q querier, prefix string) (string, error) {
	return scanOr(q.QueryRowContext(ctx, `SELECT project_id FROM project_prefixes WHERE prefix = ?`, prefix), "")
}

// currentPrefix is a project's key, "" when it has none.
func currentPrefix(ctx context.Context, q querier, projectID string) (string, error) {
	return scanOr(q.QueryRowContext(ctx, `SELECT prefix FROM project_prefixes WHERE project_id = ? AND current = 1`, projectID), "")
}

// scanOr scans one value, or returns none when there is no row.
func scanOr[T any](row *sql.Row, none T) (T, error) {
	var v T
	err := row.Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return none, nil
	}
	return v, err
}

// claimKeys turns a device's numbers or past_prefixes into a claim (design D6):
// what is free, or its own already, becomes the entity's; the rest is dropped.
// It returns the entity's list as the server holds it and whether that differs
// from what the device sent. After a restore from a backup this is how the keys
// given since come back.
func (b *applyBatch) claimKeys(op Op) (json.RawMessage, bool, error) {
	var sent []string
	if err := json.Unmarshal(op.Value, &sent); err != nil {
		return nil, false, err
	}
	held := b.heldNumbers
	claim := b.claimNumber
	if op.Field == "past_prefixes" {
		held, claim = b.heldPrefixes, b.claimPrefix
	}
	have, err := held(op.EntityID)
	if err != nil {
		return nil, false, err
	}
	for _, v := range sent {
		if slices.Contains(have, v) {
			continue
		}
		if err := claim(op.EntityID, v); err != nil {
			return nil, false, err
		}
	}
	if have, err = held(op.EntityID); err != nil {
		return nil, false, err
	}
	value := JSONOf(have)
	return value, !SameJSON(value, op.Value), nil
}

func (b *applyBatch) heldNumbers(taskID string) ([]string, error) {
	return store.AppendRows(b.ctx, b.tx, []string{}, func(row store.Scanner) (string, error) {
		var e taskkey.Entry
		err := row.Scan(&e.Project, &e.Number)
		return e.String(), err
	}, `SELECT project_id, number FROM task_numbers WHERE task_id = ? ORDER BY id`, taskID)
}

func (b *applyBatch) heldPrefixes(projectID string) ([]string, error) {
	return store.AppendRows(b.ctx, b.tx, []string{}, store.ScanString,
		`SELECT prefix FROM project_prefixes WHERE project_id = ? AND current = 0 ORDER BY prefix`, projectID)
}

// claimNumber gives a task a free number a device says it has, in a project
// whose tasks the author may write.
func (b *applyBatch) claimNumber(taskID, entry string) error {
	e, ok := taskkey.ParseEntry(entry)
	if !ok {
		return nil
	}
	if ok, err := b.writesTasksOf(e.Project); err != nil || !ok {
		return err
	}
	highest, err := b.highestNumber(e.Project)
	if err != nil || e.Number > highest+maxNumberClaim {
		return err
	}
	_, err = b.tx.ExecContext(b.ctx, `INSERT INTO task_numbers(project_id, number, task_id) SELECT ?1, ?2, ?3
		WHERE NOT EXISTS (SELECT 1 FROM task_numbers WHERE project_id = ?1 AND number = ?2)`, e.Project, e.Number, taskID)
	return err
}

func (b *applyBatch) claimPrefix(projectID, prefix string) error {
	if !taskkey.ValidPrefix(prefix) {
		return nil
	}
	_, err := b.tx.ExecContext(b.ctx, `INSERT INTO project_prefixes(prefix, project_id) VALUES(?, ?) ON CONFLICT DO NOTHING`, prefix, projectID)
	return err
}

func (b *applyBatch) highestNumber(projectID string) (int64, error) {
	return scanOr(b.tx.QueryRowContext(b.ctx, `SELECT COALESCE(MAX(number), 0) FROM task_numbers WHERE project_id = ?`, projectID), int64(0))
}

// writesTasksOf reports whether the author may write a project's tasks. A
// project the server does not know (yet) counts as theirs.
func (b *applyBatch) writesTasksOf(projectID string) (bool, error) {
	shared, err := b.rs.projectShared(projectID)
	if err != nil {
		return false, err
	}
	if shared {
		return CanWrite(b.acc.roleIn(ProjectScope(projectID)), "task", "project_id"), nil
	}
	return b.rs.claimable("project", projectID)
}

// registerPrefix makes project_prefixes follow the key a project has after a
// key_prefix op was stored (which may have lost to a newer one). An earlier key
// stays the project's.
func (b *applyBatch) registerPrefix(projectID, scope string) error {
	raw, _, err := b.field(scope, "project", projectID, "key_prefix")
	if err != nil {
		return err
	}
	if _, err := b.tx.ExecContext(b.ctx, `UPDATE project_prefixes SET current = 0 WHERE project_id = ?`, projectID); err != nil {
		return err
	}
	prefix := StringOf(raw)
	if prefix == "" {
		return nil
	}
	_, err = b.tx.ExecContext(b.ctx, `INSERT INTO project_prefixes(prefix, project_id, current) VALUES(?, ?, 1)
		ON CONFLICT(prefix) DO UPDATE SET current = 1 WHERE project_id = excluded.project_id`, prefix, projectID)
	return err
}

// field is an entity's stored value and its timestamp, nil and 0 for none.
func (b *applyBatch) field(scope, entity, id, field string) (json.RawMessage, int64, error) {
	var value string
	var ts int64
	err := b.tx.QueryRowContext(b.ctx, `SELECT value, ts FROM scope_fields WHERE scope_id = ? AND entity = ? AND entity_id = ? AND field = ?`,
		scope, entity, id, field).Scan(&value, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, nil
	}
	return json.RawMessage(value), ts, err
}

// numberFields are the task fields whose change can give a task a number.
var numberFields = []string{"project_id", "deleted_at", "series_id", "created_at", "copied_from", "numbers"}

// giveNumbers ends a batch (design D1): every live task it touched that is in a
// project with a key and has no number there gets the next one, in the order
// the tasks reached the server. A project whose key is new gets all its tasks
// numbered, oldest first.
func (b *applyBatch) giveNumbers() error {
	var any bool
	if err := b.tx.QueryRowContext(b.ctx, `SELECT EXISTS (SELECT 1 FROM project_prefixes)`).Scan(&any); err != nil || !any {
		return err
	}
	type touched struct {
		*Change
		restored bool
	}
	var tasks []touched
	for _, key := range slices.Clone(b.tracker.order) {
		c := b.tracker.byKey[key]
		switch c.Entity {
		case "project":
			if err := b.keyProject(c); err != nil {
				return err
			}
		case "task":
			if slices.ContainsFunc(numberFields, func(f string) bool { _, ok := c.Fields[f]; return ok }) {
				d, ok := c.Fields["deleted_at"]
				tasks = append(tasks, touched{c, ok && !IsNull(d.From) && IsNull(d.To)})
			}
		}
	}
	for _, t := range tasks {
		if err := b.numberTask(t.ScopeID, t.EntityID); err != nil {
			return err
		}
		if t.restored {
			if err := b.renumberCopies(t.EntityID); err != nil {
				return err
			}
		}
	}
	return nil
}

// keyProject writes a project's earlier keys after its key changed, and numbers
// its tasks when it had none before.
func (b *applyBatch) keyProject(c *Change) error {
	key, changed := c.Fields["key_prefix"]
	if _, past := c.Fields["past_prefixes"]; !changed && !past {
		return nil
	}
	held, err := b.heldPrefixes(c.EntityID)
	if err != nil {
		return err
	}
	if err := b.writeHeld(c.ScopeID, "project", c.EntityID, "past_prefixes", held); err != nil {
		return err
	}
	if !changed || !IsNull(key.From) || IsNull(key.To) {
		return nil
	}
	return b.numberProject(c.ScopeID, c.EntityID)
}

// numberProject numbers every live task of a project that has no number there,
// oldest first (design D3): one statement for all of them, since a project may
// hold thousands, then one op each.
func (b *applyBatch) numberProject(scope, projectID string) error {
	last, err := b.highestNumber(projectID)
	if err != nil {
		return err
	}
	if _, err := b.tx.ExecContext(b.ctx, `INSERT INTO task_numbers(project_id, number, task_id)
		SELECT ?1, ?2 + ROW_NUMBER() OVER (ORDER BY COALESCE(CAST(c.value AS REAL), 0), p.entity_id), p.entity_id
		FROM scope_fields p
		LEFT JOIN scope_fields c ON c.scope_id = p.scope_id AND c.entity = 'task' AND c.entity_id = p.entity_id AND c.field = 'created_at'
		WHERE p.scope_id = ?3 AND p.entity = 'task' AND p.field = 'project_id' AND p.value = ?4
		AND NOT EXISTS (SELECT 1 FROM scope_fields d WHERE d.scope_id = p.scope_id AND d.entity = 'task' AND d.entity_id = p.entity_id
			AND d.field IN ('deleted_at', 'series_id') AND d.value != 'null')
		AND NOT EXISTS (SELECT 1 FROM task_numbers n WHERE n.task_id = p.entity_id AND n.project_id = ?1)
		ORDER BY 2`, projectID, last, scope, QuoteJSON(projectID)); err != nil {
		return err
	}
	tasks, err := store.AppendRows(b.ctx, b.tx, nil, store.ScanString,
		`SELECT task_id FROM task_numbers WHERE project_id = ? AND number > ? ORDER BY number`, projectID, last)
	if err != nil {
		return err
	}
	for _, id := range tasks {
		held, err := b.heldNumbers(id)
		if err != nil {
			return err
		}
		if err := b.writeHeld(scope, "task", id, "numbers", held); err != nil {
			return err
		}
	}
	return nil
}

// numberTask gives one task the numbers of the task it replaces, a new number
// when it needs one, and writes its numbers field when that changed.
func (b *applyBatch) numberTask(scope, id string) error {
	fields := map[string]json.RawMessage{}
	rows, err := b.tx.QueryContext(b.ctx, `SELECT field, value FROM scope_fields WHERE scope_id = ? AND entity = 'task' AND entity_id = ?
		AND field IN ('project_id','deleted_at','series_id','copied_from')`, scope, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var field, value string
		if err := rows.Scan(&field, &value); err != nil {
			return err
		}
		fields[field] = json.RawMessage(value)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	project := StringOf(fields["project_id"])
	if from := StringOf(fields["copied_from"]); from != "" && from != id {
		if err := b.inheritNumbers(from, id, project); err != nil {
			return err
		}
	}
	if project != "" && IsNull(fields["deleted_at"]) && StringOf(fields["series_id"]) == "" {
		if err := b.nextNumber(project, id); err != nil {
			return err
		}
	}
	held, err := b.heldNumbers(id)
	if err != nil {
		return err
	}
	return b.writeHeld(scope, "task", id, "numbers", held)
}

// nextNumber gives the task the project's next number, unless the project has
// no key or the task holds a number there that no live task had before it.
func (b *applyBatch) nextNumber(project, id string) error {
	prefix, err := currentPrefix(b.ctx, b.tx, project)
	if err != nil || prefix == "" {
		return err
	}
	var row, number int64
	err = b.tx.QueryRowContext(b.ctx, `SELECT id, number FROM task_numbers WHERE task_id = ? AND project_id = ? ORDER BY id DESC LIMIT 1`, id, project).Scan(&row, &number)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		taken, err := b.liveHolder(project, number, row)
		if err != nil || !taken {
			return err
		}
	}
	_, err = b.tx.ExecContext(b.ctx, `INSERT INTO task_numbers(project_id, number, task_id)
		SELECT ?1, COALESCE(MAX(number), 0) + 1, ?2 FROM task_numbers WHERE project_id = ?1`, project, id)
	return err
}

// liveHolder reports whether a live task held the number before row did.
func (b *applyBatch) liveHolder(project string, number, row int64) (bool, error) {
	earlier, err := store.AppendRows(b.ctx, b.tx, nil, store.ScanString,
		`SELECT task_id FROM task_numbers WHERE project_id = ? AND number = ? AND id < ? ORDER BY id`, project, number, row)
	if err != nil {
		return false, err
	}
	for _, id := range earlier {
		if live, err := taskLive(b.ctx, b.tx, id); err != nil || live {
			return live, err
		}
	}
	return false, nil
}

// taskLive reports whether a task exists and is not deleted, in any scope.
func taskLive(ctx context.Context, q querier, id string) (bool, error) {
	var live bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM scope_fields WHERE entity = 'task' AND entity_id = ?1)
		AND NOT EXISTS (SELECT 1 FROM scope_fields WHERE entity = 'task' AND entity_id = ?1 AND field = 'deleted_at' AND value != 'null')`, id).Scan(&live)
	return live, err
}

// inheritNumbers gives a task moved into another sharing scope (a copy) the
// numbers of the original, behind the original's own claim to them (design D4).
// Only someone who may delete the original can move it. The number of the
// copy's own project comes along once the original is deleted: until then it
// would show the original's key.
func (b *applyBatch) inheritNumbers(from, to, project string) error {
	scope, found, err := b.rs.existingTaskScope(from)
	if err != nil || !found || scope == "" || !CanWrite(b.acc.roleIn(scope), "task", "deleted_at") {
		return err
	}
	live, err := taskLive(b.ctx, b.tx, from)
	if err != nil {
		return err
	}
	if !live {
		project = ""
	}
	_, err = b.tx.ExecContext(b.ctx, `INSERT INTO task_numbers(project_id, number, task_id)
		SELECT project_id, number, ? FROM task_numbers WHERE task_id = ? AND project_id != ? ORDER BY id ON CONFLICT DO NOTHING`, to, from, project)
	return err
}

// renumberCopies gives the copies of a task that came back from the Trash a
// number of their own where they showed its number.
func (b *applyBatch) renumberCopies(id string) error {
	copies, err := store.AppendRows(b.ctx, b.tx, nil, store.ScanString, `SELECT DISTINCT c.task_id FROM task_numbers t
		JOIN task_numbers c ON c.project_id = t.project_id AND c.number = t.number AND c.id > t.id WHERE t.task_id = ? ORDER BY c.task_id`, id)
	if err != nil {
		return err
	}
	for _, c := range copies {
		scope, found, err := b.rs.existingTaskScope(c)
		if err != nil {
			return err
		}
		if !found || scope == "" {
			continue
		}
		if err := b.numberTask(scope, c); err != nil {
			return err
		}
	}
	return nil
}

// writeHeld writes a server-kept list field when it differs from what the
// entity shows. An entity the batch did not change otherwise is not reported as
// changed: numbering a whole project is no news about each of its tasks.
func (b *applyBatch) writeHeld(scope, entity, id, field string, held []string) error {
	stored, ts, err := b.field(scope, entity, id, field)
	if err != nil {
		return err
	}
	value := JSONOf(held)
	if stored == nil && len(held) == 0 || stored != nil && SameJSON(stored, value) {
		return nil
	}
	op := Op{ID: ids.New(), Entity: entity, EntityID: id, Field: field, Value: value,
		TS: b.s.ServerTSAt(max(b.nowMs, ts+1)), Device: ServerDevice}
	tracker := b.tracker
	change := tracker.byKey[scope+"\x00"+entity+"\x00"+id]
	if change == nil {
		tracker = newChangeTracker(b.userID)
	} else {
		defer func(origin string) { change.Origin = origin }(change.Origin)
	}
	if _, err := writeOp(b.ctx, b.tx, b.userID, op, scope, b.nowMs, tracker); err != nil {
		return err
	}
	b.newestTS = max(b.newestTS, op.TS)
	b.touched[scope] = true
	return nil
}

// ResolveTaskKey finds the task a key names for the user: current or past key,
// in any case. Several tasks can hold a number after moves between sharing
// scopes; the first live one the user can see answers, else the first they can
// see. "" when s is no key or names nothing they can see (design D7).
func (s *Service) ResolveTaskKey(ctx context.Context, userID, key string) (string, error) {
	prefix, number, ok := taskkey.Parse(key)
	if !ok {
		return "", nil
	}
	holders, err := store.AppendRows(ctx, s.reader(), nil, store.ScanString, `SELECT n.task_id FROM project_prefixes p
		JOIN task_numbers n ON n.project_id = p.project_id WHERE p.prefix = ? AND n.number = ? ORDER BY n.id`, prefix, number)
	if err != nil {
		return "", err
	}
	deleted := ""
	for _, id := range holders {
		e, err := s.Get(ctx, userID, "task", id)
		if err != nil {
			return "", err
		}
		if e == nil {
			continue
		}
		if !e.deleted() {
			return id, nil
		}
		if deleted == "" {
			deleted = id
		}
	}
	return deleted, nil
}

// TaskKeys reads the key and the earlier keys of a task from its numbers and
// the projects its reader can see, newest first (design D2). key is "" while
// the task has none.
func TaskKeys(task Entity, projects map[string]Entity) (key string, past []string) {
	past = []string{}
	current := task.String("project_id")
	entries := stringList(task["numbers"])
	for i := len(entries) - 1; i >= 0; i-- {
		e, ok := taskkey.ParseEntry(entries[i])
		p := projects[e.Project]
		if !ok || p == nil {
			continue
		}
		if prefix := p.String("key_prefix"); prefix != "" {
			if k := taskkey.Format(prefix, e.Number); key == "" && e.Project == current {
				key = k
			} else {
				past = append(past, k)
			}
		}
		for _, prefix := range stringList(p["past_prefixes"]) {
			past = append(past, taskkey.Format(prefix, e.Number))
		}
	}
	return key, past
}

// KeyProjects are the user's projects with their keys, as TaskKeys reads them:
// only the two key fields, so naming a task never reads whole projects.
func (s *Service) KeyProjects(ctx context.Context, userID string) (map[string]Entity, error) {
	values, err := s.FieldValues(ctx, userID, "project", []string{"key_prefix", "past_prefixes"})
	if err != nil {
		return nil, err
	}
	out := map[string]Entity{}
	for _, v := range values {
		if out[v.EntityID] == nil {
			out[v.EntityID] = Entity{}
		}
		out[v.EntityID][v.Field] = v.Value
	}
	return out, nil
}

// ProjectKeys maps every project key of the server, earlier ones included, to
// its project.
func (s *Service) ProjectKeys(ctx context.Context) (map[string]string, error) {
	rows, err := s.reader().QueryContext(ctx, `SELECT prefix, project_id FROM project_prefixes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var prefix, project string
		if err := rows.Scan(&prefix, &project); err != nil {
			return nil, err
		}
		out[prefix] = project
	}
	return out, rows.Err()
}

func stringList(raw json.RawMessage) []string {
	var out []string
	_ = json.Unmarshal(raw, &out) // a missing or odd value reads as empty
	return out
}
