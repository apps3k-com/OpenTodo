package httpapi

import (
	"reflect"
	"testing"
)

// OpenSpec change task-keys, "Task keys on the API".

func TestTaskKeyRoutes(t *testing.T) {
	se := newShareEnv(t)
	alice, bob := se.alice, se.bob
	resp, out := alice.do("PATCH", "/api/v1/projects/"+se.project, map[string]any{"key_prefix": " ot "})
	alice.mustStatus(resp, 200, out)
	if out["key_prefix"] != "OT" {
		t.Fatalf("key_prefix = %v", out["key_prefix"])
	}
	resp, out = alice.do("GET", "/api/v1/tasks/ot-1", nil)
	alice.mustStatus(resp, 200, out)
	if out["id"] != se.task || out["key"] != "OT-1" || !reflect.DeepEqual(out["past_keys"], []any{}) {
		t.Fatalf("read by key: %v", out)
	}
	resp, out = alice.do("POST", "/api/v1/tasks", map[string]any{"title": "Bread", "project_id": se.project})
	alice.mustStatus(resp, 201, out)
	if out["key"] != "OT-2" {
		t.Fatalf("created key = %v", out["key"])
	}

	// Other task routes take it too.
	resp, out = alice.do("PATCH", "/api/v1/tasks/OT-2", map[string]any{"title": "Rye bread"})
	alice.mustStatus(resp, 200, out)
	resp, out = alice.do("POST", "/api/v1/tasks/OT-2/comments", map[string]any{"body": "two"})
	alice.mustStatus(resp, 201, out)
	resp, out = alice.do("GET", "/api/v1/tasks/OT-2/activity", nil)
	alice.mustStatus(resp, 200, out)

	// Bob: a hidden key and one that does not exist answer alike; no session: 401.
	resp, hidden := bob.do("GET", "/api/v1/tasks/OT-1", nil)
	bob.mustStatus(resp, 404, hidden)
	resp, unknown := bob.do("GET", "/api/v1/tasks/OT-999", nil)
	bob.mustStatus(resp, 404, unknown)
	if !reflect.DeepEqual(hidden, unknown) {
		t.Fatalf("hidden %v, unknown %v", hidden, unknown)
	}
	resp, out = bob.do("POST", "/api/v1/projects", map[string]any{"name": "Mine", "key_prefix": "OT"})
	if resp.StatusCode != 409 || errCode(out) != "key_taken" {
		t.Fatalf("taken = %d %v", resp.StatusCode, out)
	}

	// Shared, Bob reads it; an editor does not set the key.
	se.share(alice, "bob@example.com", "editor")
	resp, out = bob.do("GET", "/api/v1/tasks/OT-1", nil)
	bob.mustStatus(resp, 200, out)
	resp, out = bob.do("PATCH", "/api/v1/projects/"+se.project, map[string]any{"key_prefix": "NEW"})
	bob.mustStatus(resp, 403, out)

	// A changed key shows as an earlier one and still opens the task.
	resp, out = alice.do("PATCH", "/api/v1/projects/"+se.project, map[string]any{"key_prefix": "OPEN"})
	alice.mustStatus(resp, 200, out)
	resp, out = alice.do("GET", "/api/v1/tasks/OT-1", nil)
	alice.mustStatus(resp, 200, out)
	if out["key"] != "OPEN-1" || !reflect.DeepEqual(out["past_keys"], []any{"OT-1"}) {
		t.Fatalf("after the change: %v %v", out["key"], out["past_keys"])
	}
}

func TestTaskKeyFieldsAreReadOnly(t *testing.T) {
	e := registeredEnv(t)
	resp, project := e.do("POST", "/api/v1/projects", map[string]any{"name": "P", "key_prefix": "ot"})
	e.mustStatus(resp, 201, project)
	resp, task := e.do("POST", "/api/v1/tasks", map[string]any{"title": "T", "project_id": project["id"]})
	e.mustStatus(resp, 201, task)
	for _, body := range []map[string]any{{"key": "OT-9"}, {"past_keys": []any{"X-1"}}, {"numbers": []any{"p:9"}}, {"key": nil}} {
		resp, out := e.do("PATCH", "/api/v1/tasks/OT-1", body)
		if resp.StatusCode != 400 || errCode(out) != "invalid_input" {
			t.Fatalf("%v = %d %v", body, resp.StatusCode, out)
		}
	}
	resp, out := e.do("POST", "/api/v1/tasks", map[string]any{"title": "T", "key": "OT-9"})
	if resp.StatusCode != 400 {
		t.Fatalf("create with a key = %d %v", resp.StatusCode, out)
	}
	// An echo of the read record passes.
	resp, out = e.do("PATCH", "/api/v1/tasks/OT-1", map[string]any{"title": "U", "key": task["key"], "past_keys": task["past_keys"], "numbers": task["numbers"]})
	e.mustStatus(resp, 200, out)
	for _, key := range []any{"O", "1OT", "O-T", "GH", "ABCDEFGHIJK", 7} {
		resp, out := e.do("PATCH", "/api/v1/projects/"+project["id"].(string), map[string]any{"key_prefix": key})
		if resp.StatusCode != 400 || errCode(out) != "invalid_input" {
			t.Fatalf("key %v = %d %v", key, resp.StatusCode, out)
		}
	}
	resp, out = e.do("PATCH", "/api/v1/projects/"+project["id"].(string), map[string]any{"key_prefix": ""})
	e.mustStatus(resp, 200, out)
	if v, has := out["key_prefix"]; !has || v != nil {
		t.Fatalf("cleared key = %v", v)
	}
}

// A token limited to a workspace is told nothing about keys of the others.
func TestTaskKeyWithALimitedToken(t *testing.T) {
	e := registeredEnv(t)
	resp, ws := e.do("POST", "/api/v1/workspaces", map[string]any{"name": "Work"})
	e.mustStatus(resp, 201, ws)
	for name, body := range map[string]map[string]any{
		"HOME": {"name": "Home", "key_prefix": "HOME"},
		"WORK": {"name": "Work", "key_prefix": "WORK", "workspace_id": ws["id"]},
	} {
		resp, p := e.do("POST", "/api/v1/projects", body)
		e.mustStatus(resp, 201, p)
		resp, out := e.do("POST", "/api/v1/tasks", map[string]any{"title": name, "project_id": p["id"]})
		e.mustStatus(resp, 201, out)
	}
	resp, tok := e.do("POST", "/api/v1/tokens", map[string]any{"name": "Work only", "scope": "full", "workspaces": []any{ws["id"]}})
	e.mustStatus(resp, 201, tok)
	get := func(path string) (int, map[string]any) {
		resp, out := e.bearerClient().do("GET", path, nil, "Authorization", "Bearer "+tok["secret"].(string))
		return resp.StatusCode, out
	}
	if code, out := get("/api/v1/tasks/WORK-1"); code != 200 || out["key"] != "WORK-1" {
		t.Fatalf("own workspace = %d %v", code, out)
	}
	code, other := get("/api/v1/tasks/HOME-1")
	missing, none := get("/api/v1/tasks/HOME-9")
	if code != 404 || missing != 404 || !reflect.DeepEqual(other, none) {
		t.Fatalf("another workspace = %d %v, unknown = %d %v", code, other, missing, none)
	}
}
