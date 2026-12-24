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

// Bounds on what devices can claim (design D6), so one bad client cannot use up
// a project's numbers, the server's keys or everyone's sync traffic.
const (
	// MaxKeyStart is the highest number a project can start at, and the highest
	// its owner and admins can claim: nine tenths of the numbers stay free above.
	MaxKeyStart = 100_000_000
	// maxNumberClaim is how far an editor's claim may reach above the count of a
	// project's numbers, or above its start number. The count, not the highest:
	// claims cannot climb in steps.
	maxNumberClaim = 10_000
	// maxHeldNumbers is how many numbers a task can claim or inherit: one per
	// project it was in.
	maxHeldNumbers = 100
	// maxHeldPrefixes is how many keys a project can hold, earlier ones included.
	maxHeldPrefixes = 20
)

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
	if owner == "" {
		var held int
		if err := r.tx.QueryRowContext(r.ctx, `SELECT COUNT(*) FROM project_prefixes WHERE project_id = ?`, op.EntityID).Scan(&held); err != nil {
			return "", err
		}
		if held >= maxHeldPrefixes {
			return ReasonInvalid, nil
		}
	}
	return "", nil
}

// checkTaskID refuses a new task whose id reads as a key of a project on the
// server (design D7): a member could name it like someone's task to catch what
// is meant for that one. Ids such as task-1 stay free while no project is TASK.
func (r *resolver) checkTaskID(id string) (string, error) {
	prefix, _, ok := taskkey.Parse(id)
	if !ok {
		return "", nil
	}
	if owner, err := prefixOwner(r.ctx, r.tx, prefix); err != nil || owner == "" {
		return "", err
	}
	_, found, err := r.existingTaskScope(id)
	if err != nil || found {
		return "", err
	}
	return ReasonInvalid, nil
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
	held, claim, most := b.heldNumbers, b.claimNumber, maxHeldNumbers
	if op.Field == "past_prefixes" {
		held, claim, most = b.heldPrefixes, b.claimPrefix, maxHeldPrefixes-1 // beside the current one
	}
	have, err := held(op.EntityID)
	if err != nil {
		return nil, false, err
	}
	sent = slices.DeleteFunc(sent, func(v string) bool { return slices.Contains(have, v) })
	for _, v := range sent[:min(len(sent), max(0, most-len(have)))] {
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
	ceiling, err := b.claimCeiling(e.Project)
	if err != nil || e.Number > ceiling {
		return err
	}
	_, err = b.tx.ExecContext(b.ctx, `INSERT INTO task_numbers(project_id, number, task_id) SELECT ?1, ?2, ?3
		WHERE NOT EXISTS (SELECT 1 FROM task_numbers WHERE project_id = ?1 AND number = ?2)`, e.Project, e.Number, taskID)
	return err
}

// claimCeiling is the highest number the author may claim in a project, 0 for
// none; read once per batch.
func (b *applyBatch) claimCeiling(projectID string) (int64, error) {
	if c, ok := b.ceilings[projectID]; ok {
		return c, nil
	}
	role, err := b.projectRole(projectID)
	if err != nil {
		return 0, err
	}
	ceiling, err := numberCeiling(b.ctx, b.tx, role, projectID)
	if err != nil {
		return 0, err
	}
	if b.ceilings == nil {
		b.ceilings = map[string]int64{}
	}
	b.ceilings[projectID] = ceiling
	return ceiling, nil
}

// numberCeiling is the highest number someone of that role can claim in a project.
func numberCeiling(ctx context.Context, q querier, role, projectID string) (int64, error) {
	if !CanWrite(role, "task", "project_id") {
		return 0, nil
	}
	if CanWrite(role, "project", "key_start") {
		return MaxKeyStart, nil
	}
	var count int64
	if err := q.QueryRowContext(ctx, `SELECT COUNT(DISTINCT number) FROM task_numbers WHERE project_id = ?`, projectID).Scan(&count); err != nil {
		return 0, err
	}
	first, err := firstNumber(ctx, q, ProjectScope(projectID), projectID)
	return max(count, first-1) + maxNumberClaim, err
}

// firstNumber is the number a project starts at: its key_start, or 1.
func firstNumber(ctx context.Context, q querier, scope, projectID string) (int64, error) {
	return scanOr(q.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM scope_fields
		WHERE scope_id = ? AND entity = 'project' AND entity_id = ? AND field = 'key_start' AND value != 'null'`, scope, projectID), int64(1))
}

func (b *applyBatch) claimPrefix(projectID, prefix string) error {
	if !taskkey.ValidPrefix(prefix) {
		return nil
	}
	_, err := b.tx.ExecContext(b.ctx, `INSERT INTO project_prefixes(prefix, project_id) VALUES(?, ?) ON CONFLICT DO NOTHING`, prefix, projectID)
	return err
}

// lastNumber is the number before the project's next one: the highest given, or
// the one before its start number when that is higher (design D3).
func (b *applyBatch) lastNumber(scope, projectID string) (int64, error) {
	highest, err := scanOr(b.tx.QueryRowContext(b.ctx, `SELECT COALESCE(MAX(number), 0) FROM task_numbers WHERE project_id = ?`, projectID), int64(0))
	if err != nil {
		return 0, err
	}
	first, err := firstNumber(b.ctx, b.tx, scope, projectID)
	return max(highest, first-1), err
}

// projectRole is the author's role in a project, "" for none. A project the
// server does not know (yet) counts as theirs.
func (b *applyBatch) projectRole(projectID string) (string, error) {
	shared, err := b.rs.projectShared(projectID)
	if err != nil {
		return "", err
	}
	if shared {
		return b.acc.roleIn(ProjectScope(projectID)), nil
	}
	if ok, err := b.rs.claimable("project", projectID); err != nil || !ok {
		return "", err
	}
	return RoleOwner, nil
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
	last, err := b.lastNumber(scope, projectID)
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
		if err := b.nextNumber(scope, project, id); err != nil {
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
func (b *applyBatch) nextNumber(scope, project, id string) error {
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
	last, err := b.lastNumber(scope, project)
	if err != nil {
		return err
	}
	_, err = b.tx.ExecContext(b.ctx, `INSERT INTO task_numbers(project_id, number, task_id) VALUES(?, ?, ?)`, project, last+1, id)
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
		SELECT project_id, number, ?1 FROM (SELECT * FROM task_numbers WHERE task_id = ?2 AND project_id != ?3 ORDER BY id DESC
			LIMIT MAX(0, ?4 - (SELECT COUNT(*) FROM task_numbers WHERE task_id = ?1)))
		WHERE true ORDER BY id ON CONFLICT DO NOTHING`, to, from, project, maxHeldNumbers)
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
	return b.writeHeldRaw(scope, entity, id, field, JSONOf(held))
}

func (b *applyBatch) writeHeldRaw(scope, entity, id, field string, value json.RawMessage) error {
	stored, ts, err := b.field(scope, entity, id, field)
	if err != nil {
		return err
	}
	if stored == nil && string(value) == "[]" || stored != nil && SameJSON(stored, value) {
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
	// A task from before the project's key may have this very id: it is its own.
	if own, err := s.Get(ctx, userID, "task", key); err != nil || own != nil {
		return "", err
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
	for _, entry := range slices.Backward(entries) {
		e, ok := taskkey.ParseEntry(entry)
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

// KeySpace is what a project's key and numbers leave open to a user, for an
// import that brings tasks with their keys (design D11).
type KeySpace struct {
	// Held maps the numbers given to the task that holds each.
	Held map[int64]KeyHolder
	// Ceiling is the highest number the user can claim, 0 for none.
	Ceiling int64
	// SetsKey: the user may set the project's key.
	SetsKey bool
}

// KeyHolder is the task behind a number. It can be replaced when it is in the
// Trash and has no other number, which the new task would get as well.
type KeyHolder struct {
	Task        string
	Replaceable bool
}

// KeySpace reads it for a project the user sees.
func (s *Service) KeySpace(ctx context.Context, userID, projectID string) (KeySpace, error) {
	acc, err := loadAccess(ctx, s.reader(), userID)
	if err != nil {
		return KeySpace{}, err
	}
	role := RoleOwner
	if err := s.reader().QueryRowContext(ctx, `SELECT 1 FROM project_scopes WHERE project_id = ?`, projectID).Scan(new(int)); err == nil {
		role = acc.roleIn(ProjectScope(projectID))
	} else if !errors.Is(err, sql.ErrNoRows) {
		return KeySpace{}, err
	}
	out := KeySpace{Held: map[int64]KeyHolder{}, SetsKey: CanWrite(role, "project", "key_prefix")}
	if out.Ceiling, err = numberCeiling(ctx, s.reader(), role, projectID); err != nil {
		return KeySpace{}, err
	}
	rows, err := s.reader().QueryContext(ctx, `SELECT n.number, n.task_id,
		EXISTS (SELECT 1 FROM scope_fields d WHERE d.entity = 'task' AND d.entity_id = n.task_id AND d.field = 'deleted_at' AND d.value != 'null')
			AND (SELECT COUNT(*) FROM task_numbers o WHERE o.task_id = n.task_id) = 1
		FROM task_numbers n WHERE n.project_id = ? ORDER BY n.id`, projectID)
	if err != nil {
		return KeySpace{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		var h KeyHolder
		if err := rows.Scan(&n, &h.Task, &h.Replaceable); err != nil {
			return KeySpace{}, err
		}
		if first, ok := out.Held[n]; !ok || first.Replaceable && !h.Replaceable {
			out.Held[n] = h
		}
	}
	return out, rows.Err()
}

func stringList(raw json.RawMessage) []string {
	var out []string
	_ = json.Unmarshal(raw, &out) // a missing or odd value reads as empty
	return out
}
