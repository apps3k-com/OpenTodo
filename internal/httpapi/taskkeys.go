package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
	"github.com/OpenTodoApp/opentodo/internal/taskkey"
)

// Task keys on the API (OpenSpec change task-keys): OT-12 stands for a task's id
// in the path of every task route, and a task's representation carries its key
// and earlier keys, read from its numbers and the projects the caller sees.

// resolveTaskPath replaces a task key in the path of a task route by the id of
// the task it names for the caller. A key that names nothing they can see stays
// as it is, so the route answers as for any unknown id.
func (s *Server) resolveTaskPath(r *http.Request) error {
	ref := r.PathValue("id")
	if ref == "" || !strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") {
		return nil
	}
	id, err := s.sync.ResolveTaskKey(r.Context(), userFrom(r.Context()).ID, ref)
	if id != "" {
		r.SetPathValue("id", id)
	}
	return err
}

// presentKeys gives every task representation key (null: none) and past_keys.
func (s *Server) presentKeys(ctx context.Context, tasks ...opsync.Entity) error {
	var projects map[string]opsync.Entity
	for _, e := range tasks {
		if e == nil {
			continue
		}
		if projects == nil && len(e["numbers"]) > 0 {
			var err error
			if projects, err = s.sync.KeyProjects(ctx, userFrom(ctx).ID); err != nil {
				return err
			}
		}
		key, past := opsync.TaskKeys(e, projects)
		e["key"], e["past_keys"] = json.RawMessage("null"), opsync.JSONOf(past)
		if key != "" {
			e["key"] = opsync.JSONOf(key)
		}
	}
	return nil
}

// readOnlyKeys are the fields the server alone writes, per entity.
var readOnlyKeys = map[string][]string{"task": {"key", "past_keys", "numbers"}, "project": {"past_prefixes"}}

// taskKeysOK checks what a body says about keys. The server's own fields may
// only repeat what existing (as read, nil for a create) holds, like an echo of a
// read record, and are dropped. A project's key is taken in any case, "" and
// null clear it.
func taskKeysOK(w http.ResponseWriter, entity string, body map[string]json.RawMessage, existing opsync.Entity) bool {
	for _, f := range readOnlyKeys[entity] {
		v, has := body[f]
		if !has {
			continue
		}
		if !opsync.SameJSON(existing[f], v) && (len(existing[f]) > 0 || string(v) != "[]") {
			writeError(w, http.StatusBadRequest, "invalid_input", entity+"."+f+" is given by the server and cannot be written")
			return false
		}
		delete(body, f)
	}
	raw, has := body["key_prefix"]
	if entity != "project" || !has || opsync.IsNull(raw) {
		return true
	}
	var key string
	if json.Unmarshal(raw, &key) == nil {
		if key = strings.ToUpper(strings.TrimSpace(key)); key == "" {
			body["key_prefix"] = json.RawMessage("null")
			return true
		}
	}
	if !taskkey.ValidPrefix(key) {
		writeError(w, http.StatusBadRequest, "invalid_input", "project.key_prefix must be null or 2 to 10 letters A-Z and digits, a letter first, and not GH, which GitHub uses itself")
		return false
	}
	body["key_prefix"] = opsync.JSONOf(key)
	return true
}

// patchKeysOK is taskKeysOK for a patch: existing carries key and past_keys too.
func (s *Server) patchKeysOK(w http.ResponseWriter, r *http.Request, entity string, body map[string]json.RawMessage, existing opsync.Entity) bool {
	if entity == "task" && (len(body["key"]) > 0 || len(body["past_keys"]) > 0) {
		if err := s.presentKeys(r.Context(), existing); err != nil {
			s.internal(w, err)
			return false
		}
	}
	return taskKeysOK(w, entity, body, existing)
}
