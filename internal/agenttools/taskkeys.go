package agenttools

import (
	"context"
	"encoding/json"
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

// taskArgs parses a call's arguments with every task key replaced by the id of
// the task it names. A key that names no task the assistant may see stays, so the
// tool reports it as not found like any unknown id.
func (r *Registry) taskArgs(ctx context.Context, userID string, rawArgs json.RawMessage) (args, error) {
	a, err := parseArgs(rawArgs)
	if err != nil {
		return nil, err
	}
	for name, v := range a {
		if a[name], err = r.replaceKeys(ctx, userID, name, v); err != nil {
			return nil, err
		}
	}
	return a, nil
}

func (r *Registry) replaceKeys(ctx context.Context, userID, name string, v json.RawMessage) (json.RawMessage, error) {
	switch {
	case len(v) == 0:
	case v[0] == '"' && taskRefs[name]:
		if id, err := r.TaskByKey(ctx, userID, opsync.StringOf(v)); err != nil || id != "" {
			return raw(id), err
		}
	case v[0] == '[':
		var list []json.RawMessage
		if json.Unmarshal(v, &list) != nil {
			return v, nil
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
					if item[f], err = r.replaceKeys(ctx, userID, f, fv); err != nil {
						return nil, err
					}
				}
				list[i] = raw(item)
				continue
			}
			var err error
			if list[i], err = r.replaceKeys(ctx, userID, name, list[i]); err != nil {
				return nil, err
			}
		}
		return raw(list), nil
	}
	return v, nil
}

// TaskByKey is the id of the live task a key names for an assistant of the
// user: "" when s is no key, or names a task in a project kept away from them.
func (r *Registry) TaskByKey(ctx context.Context, userID, s string) (string, error) {
	id, err := r.sync.ResolveTaskKey(ctx, userID, s)
	if err != nil || id == "" || r.exclusions == nil {
		return id, err
	}
	away, err := r.exclusions.Excluded(ctx, r.sync, userID)
	if err != nil || len(away) == 0 {
		return id, err
	}
	t, err := r.sync.Get(ctx, userID, "task", id)
	if err != nil || t == nil || slices.Contains(away, t.String("project_id")) {
		return "", err
	}
	return id, nil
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
