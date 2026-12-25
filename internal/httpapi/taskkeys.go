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

// resolveTaskPath replaces a task key or a legacy ID in the path of a task route
// by the id of the task it names for the caller. One that names nothing they can
// see stays as it is, so the route answers as for any unknown id. Tasks that
// hidden reports (nil: none) are neither found nor named in a refusal. It
// answers a legacy ID of several tasks itself; false means it has answered.
func (s *Server) resolveTaskPath(w http.ResponseWriter, r *http.Request, hidden func(opsync.Entity) bool) bool {
	ref := r.PathValue("id")
	if ref == "" || !strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") {
		return true
	}
	id, err := s.sync.ResolveTaskRef(r.Context(), userFrom(r.Context()).ID, ref, hidden)
	switch {
	case opsync.IsAmbiguousID(err):
		writeError(w, http.StatusConflict, "ambiguous_id", err.Error())
	case err != nil:
		s.internal(w, err)
	case id != "":
		r.SetPathValue("id", id)
	}
	return err == nil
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
		if !has || f == "key" && existing == nil { // a create may name it (takeCreateKey)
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

// takeCreateKey turns the key a create names for its task, the one it had in
// another tool (task-keys D12), into the number the server is to give it.
func (s *Server) takeCreateKey(ctx context.Context, w http.ResponseWriter, body map[string]json.RawMessage) bool {
	v := body["key"]
	delete(body, "key")
	if opsync.IsNull(v) {
		return true
	}
	prefix, number, ok := taskkey.Parse(opsync.StringOf(v))
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_input", "task.key must be the project's key, a hyphen and a number, such as OT-12")
		return false
	}
	project := opsync.StringOf(body["project_id"])
	e, err := s.sync.Get(ctx, userFrom(ctx).ID, "project", project)
	if err != nil {
		s.internal(w, err)
		return false
	}
	if e == nil || e.String("key_prefix") != prefix {
		writeError(w, http.StatusBadRequest, "invalid_input", "task.key: the task's project does not have the key "+prefix)
		return false
	}
	body["numbers"] = opsync.JSONOf([]string{taskkey.Entry{Project: project, Number: number}.String()})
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
