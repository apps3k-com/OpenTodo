package agenttools

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
	"github.com/OpenTodoApp/opentodo/internal/taskkey"
)

// Task keys in tools (OpenSpec change task-keys): wherever a tool takes a
// task's id it takes its key (OT-12) too, and a task in a result carries it.

var keyPrefixProp = map[string]any{"type": []string{"string", "null"},
	"description": "The project's key: 2 to 10 letters and digits, a letter first. With OT its tasks are OT-1, OT-2, ... Unique on the server. null for none."}

// keyPrefix reads the key_prefix argument: any case, null clears.
func (a args) keyPrefix() (json.RawMessage, bool, error) {
	v, has := a["key_prefix"]
	if !has || opsync.IsNull(v) {
		return nullRaw, has, nil
	}
	var key string
	if json.Unmarshal(v, &key) == nil {
		key = strings.ToUpper(strings.TrimSpace(key))
	}
	if !taskkey.ValidPrefix(key) {
		return nil, false, argErr("key_prefix: must be null or 2 to 10 letters A-Z and digits, a letter first, and not GH, which GitHub uses itself")
	}
	return raw(key), true, nil
}

// taskRefs are the argument names that can hold a task's id. In a tool where
// one of them names something else, a value shaped like a key names nothing.
var taskRefs = map[string]bool{"id": true, "ids": true, "task_id": true, "parent_id": true, "blocked_by": true}

// legacyRefs are, per tool, the arguments among them that always name a task: any
// text can be a legacy ID (OpenSpec change legacy-ids, design D4), so elsewhere, in
// a project's id or a chosen new one, none is looked up. task_id and blocked_by
// name tasks in every tool.
var legacyRefs = map[string][]string{
	"get_task": {"id"}, "update_tasks": {"id", "parent_id"}, "create_tasks": {"parent_id"},
	"complete_tasks": {"ids"}, "reopen_tasks": {"ids"}, "move_tasks": {"ids"}, "schedule_tasks": {"ids"}, "trash_tasks": {"ids"}, "set_today_focus": {"ids"},
}

// refReader replaces the names of tasks in the arguments of one call.
type refReader struct {
	*Registry
	userID string
	hidden func(opsync.Entity) bool
	// legacy are the arguments where a legacy ID names a task.
	legacy []string
}

// taskArgs parses a call's arguments with every task key and legacy ID replaced
// by the id of the task it names. One that names no task the assistant may see
// stays, so the tool reports it as not found like any unknown id.
func (r *Registry) taskArgs(ctx context.Context, userID, tool string, rawArgs json.RawMessage) (args, error) {
	a, err := parseArgs(rawArgs)
	if err != nil {
		return nil, err
	}
	hidden, err := r.HiddenTasks(ctx, userID)
	if err != nil {
		return nil, err
	}
	rr := refReader{Registry: r, userID: userID, hidden: hidden, legacy: append([]string{"task_id", "blocked_by"}, legacyRefs[tool]...)}
	for name, v := range a {
		if a[name], err = rr.replace(ctx, name, v); err != nil {
			return nil, err
		}
	}
	return a, nil
}

func (rr refReader) replace(ctx context.Context, name string, v json.RawMessage) (json.RawMessage, error) {
	switch {
	case len(v) == 0:
	case v[0] == '"' && taskRefs[name]:
		if id, err := rr.task(ctx, name, opsync.StringOf(v)); err != nil || id != "" {
			return raw(id), err
		}
	case v[0] == '[':
		var list []json.RawMessage
		if json.Unmarshal(v, &list) != nil {
			return v, nil
		}
		if name == "fields" {
			// The ids in it are the fields' own.
			rr.legacy = nil
		}
		for i := range list {
			// The items of a list of objects carry their own names.
			if list[i] != nil && list[i][0] == '{' {
				var item map[string]json.RawMessage
				if json.Unmarshal(list[i], &item) != nil {
					return v, nil
				}
				for f, fv := range item {
					var err error
					if item[f], err = rr.replace(ctx, f, fv); err != nil {
						return nil, err
					}
				}
				list[i] = raw(item)
				continue
			}
			var err error
			if list[i], err = rr.replace(ctx, name, list[i]); err != nil {
				return nil, err
			}
		}
		return raw(list), nil
	}
	return v, nil
}

// task is the id of the task that s names in an argument, "" for none.
func (rr refReader) task(ctx context.Context, name, s string) (string, error) {
	if !slices.Contains(rr.legacy, name) {
		return rr.taskByKey(ctx, rr.userID, s, rr.hidden)
	}
	id, err := rr.sync.ResolveTaskRef(ctx, rr.userID, s, rr.hidden)
	if amb, ok := errors.AsType[*opsync.AmbiguousIDError](err); ok {
		return "", argErr(name + ": " + amb.Error())
	}
	return id, err
}

// HiddenTasks says which tasks lie in projects kept away from the user's
// assistants; nil for none.
func (r *Registry) HiddenTasks(ctx context.Context, userID string) (func(opsync.Entity) bool, error) {
	if r.exclusions == nil {
		return nil, nil
	}
	away, err := r.exclusions.Excluded(ctx, r.sync, userID)
	if err != nil || len(away) == 0 {
		return nil, err
	}
	return func(t opsync.Entity) bool { return slices.Contains(away, t.String("project_id")) }, nil
}

// taskByKey is the id of the live task a key names for an assistant of the
// user: "" when s is no key, or names a task in a project kept away from them.
func (r *Registry) taskByKey(ctx context.Context, userID, s string, hidden func(opsync.Entity) bool) (string, error) {
	id, err := r.sync.ResolveTaskKey(ctx, userID, s)
	if err != nil || id == "" || hidden == nil {
		return id, err
	}
	t, err := r.sync.Get(ctx, userID, "task", id)
	if err != nil || t == nil || hidden(t) {
		return "", err
	}
	return id, nil
}

// tasksNamed ranks the tasks a search names: 0 the one whose key s is, 1 those
// with the legacy ID s.
func (r *Registry) tasksNamed(ctx context.Context, userID, s string) (map[string]int, error) {
	hidden, err := r.HiddenTasks(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	tasks, err := r.sync.TasksByLegacyID(ctx, userID, s, hidden)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		out[t.String("id")] = 1
	}
	id, err := r.taskByKey(ctx, userID, s, hidden)
	if id != "" {
		out[id] = 0
	}
	return out, err
}

// addKeys puts the keys of the tasks a call wrote into its results, so an
// assistant that adds a task can name it at once.
func (r *Registry) addKeys(ctx context.Context, userID string, cs ChangeSet, out map[string]any) error {
	items, _ := out["results"].([]map[string]any)
	var ids []string
	for _, ch := range cs {
		if ch.Entity == "task" {
			ids = append(ids, ch.EntityID)
		}
	}
	if len(items) == 0 || len(ids) == 0 {
		return nil
	}
	projects, err := r.sync.KeyProjects(ctx, userID)
	if err != nil || !slices.ContainsFunc(items, func(it map[string]any) bool { return it["id"] != nil }) {
		return err
	}
	tasks, err := r.sync.ListIDs(ctx, userID, "task", false, ids[:min(len(ids), opsync.MaxListIDs)])
	if err != nil {
		return err
	}
	keys := map[any]string{}
	for _, t := range tasks {
		keys[t.String("id")], _ = opsync.TaskKeys(t, projects)
	}
	for _, it := range items {
		if key := keys[it["id"]]; key != "" {
			it["key"] = key
		}
	}
	return nil
}
