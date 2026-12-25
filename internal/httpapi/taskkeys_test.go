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
	// An echo of the read record passes.
	resp, out := e.do("PATCH", "/api/v1/tasks/OT-1", map[string]any{"title": "U", "key": task["key"], "past_keys": task["past_keys"], "numbers": task["numbers"]})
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

// A task from another tool is created with the key it had there, or not at all.
func TestTaskKeyOnCreate(t *testing.T) {
	e := registeredEnv(t)
	resp, project := e.do("POST", "/api/v1/projects", map[string]any{"name": "P", "key_prefix": "OT", "key_start": 5000})
	e.mustStatus(resp, 201, project)
	resp, other := e.do("POST", "/api/v1/projects", map[string]any{"name": "Q", "key_prefix": "WEB"})
	e.mustStatus(resp, 201, other)
	if project["key_start"] != 5000.0 || other["key_start"] != nil {
		t.Fatalf("key_start = %v, %v", project["key_start"], other["key_start"])
	}
	create := func(project, key any, headers ...string) (int, map[string]any) {
		resp, out := e.do("POST", "/api/v1/tasks", map[string]any{"title": "T", "project_id": project, "key": key}, headers...)
		return resp.StatusCode, out
	}
	for range 2 { // the second is the replay of the first
		if code, out := create(project["id"], "ot-1234", "Idempotency-Key", "a"); code != 201 && code != 200 || out["key"] != "OT-1234" {
			t.Fatalf("created = %d %v", code, out)
		}
	}
	if code, out := create(project["id"], nil); code != 201 || out["key"] != "OT-5000" {
		t.Fatalf("without a key = %d %v", code, out)
	}
	for _, key := range []string{"OT-1234", "OT-100000001"} {
		if code, out := create(project["id"], key); code != 409 || errCode(out) != "key_taken" {
			t.Fatalf("%s = %d %v", key, code, out)
		}
	}
	for _, c := range [][2]any{{other["id"], "OT-9"}, {nil, "OT-9"}, {"nope", "OT-9"}, {project["id"], "9"}, {project["id"], 9}} {
		if code, out := create(c[0], c[1]); code != 400 || errCode(out) != "invalid_input" {
			t.Fatalf("%v = %d %v", c, code, out)
		}
	}
	resp, list := e.do("GET", "/api/v1/tasks", nil)
	e.mustStatus(resp, 200, list)
	if n := len(list["tasks"].([]any)); n != 2 {
		t.Fatalf("%d tasks after the refusals, want 2", n)
	}
	for _, start := range []any{0, 1.5, "7", 100_000_001} {
		resp, out := e.do("PATCH", "/api/v1/projects/"+project["id"].(string), map[string]any{"key_start": start})
		if resp.StatusCode != 400 {
			t.Fatalf("key_start %v = %d %v", start, resp.StatusCode, out)
		}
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

// An agent token's writes take a key like every task route, but not one of a
// project kept away from assistants.
func TestTaskKeyAgentWrites(t *testing.T) {
	e, _, secret, c := agentReady(t)
	away := e.newProject(map[string]any{"name": "Client X", "key_prefix": "CX"})
	home := e.newProject(map[string]any{"name": "Home", "key_prefix": "HM"})
	hidden := e.newTask(map[string]any{"title": "Contract", "project_id": away})
	shown := e.newTask(map[string]any{"title": "Water plants", "project_id": home})
	e.keepAway(away, true)
	resp, out := c.do("PATCH", "/api/v1/tasks/hm-1", map[string]any{"title": "Water all plants"}, bearer(secret)...)
	if resp.StatusCode != 200 || out["id"] != shown || out["title"] != "Water all plants" {
		t.Fatalf("by key = %d %v", resp.StatusCode, out)
	}
	resp, out = c.do("PATCH", "/api/v1/tasks/CX-1", map[string]any{"title": "x"}, bearer(secret)...)
	if resp.StatusCode != 404 || errCode(out) != "not_found" || e.task(hidden)["title"] != "Contract" {
		t.Fatalf("kept away = %d %v", resp.StatusCode, out)
	}
}
