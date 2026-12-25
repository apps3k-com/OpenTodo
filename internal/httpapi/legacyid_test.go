package httpapi

import (
	"slices"
	"testing"
)

// OpenSpec change legacy-ids, "Legacy IDs in the API".
func TestLegacyIDRoutes(t *testing.T) {
	se := newShareEnv(t)
	alice, bob := se.alice, se.bob
	resp, out := alice.do("POST", "/api/v1/tasks", map[string]any{"title": "Bread", "project_id": se.project, "legacy_id": "WEB-4711"})
	alice.mustStatus(resp, 201, out)
	bread := out["id"]
	if out["legacy_id"] != "WEB-4711" {
		t.Fatalf("legacy_id = %v", out["legacy_id"])
	}
	resp, out = alice.do("GET", "/api/v1/tasks/web-4711", nil)
	alice.mustStatus(resp, 200, out)
	if out["id"] != bread {
		t.Fatalf("read by legacy ID: %v", out)
	}
	// A task without one takes it once; the same value may be sent again.
	resp, out = alice.do("PATCH", "/api/v1/tasks/"+se.task, map[string]any{"legacy_id": "12"})
	alice.mustStatus(resp, 200, out)
	resp, out = alice.do("PATCH", "/api/v1/tasks/12", map[string]any{"legacy_id": "12", "title": "Milk"})
	alice.mustStatus(resp, 200, out)
	for _, v := range []any{"13", nil, "a b", 7} {
		if resp, out = alice.do("PATCH", "/api/v1/tasks/12", map[string]any{"legacy_id": v}); resp.StatusCode != 400 || errCode(out) != "invalid_input" {
			t.Fatalf("%v: %d %v", v, resp.StatusCode, out)
		}
	}

	// Two tasks: refused, with both ids, and nothing changes.
	resp, out = alice.do("POST", "/api/v1/tasks", map[string]any{"title": "Twin", "project_id": se.project, "legacy_id": "12"})
	alice.mustStatus(resp, 201, out)
	twin := out["id"].(string)
	resp, out = alice.do("DELETE", "/api/v1/tasks/12", nil)
	want := []string{se.task, twin}
	slices.Sort(want)
	if msg, _ := out["error"].(map[string]any)["message"].(string); resp.StatusCode != 409 || errCode(out) != "ambiguous_id" || msg != "2 tasks have the legacy ID 12; name one by its id or key: "+want[0]+", "+want[1] {
		t.Fatalf("ambiguous: %d %v", resp.StatusCode, out)
	}
	for _, id := range want {
		resp, out = alice.do("GET", "/api/v1/tasks/"+id, nil)
		alice.mustStatus(resp, 200, out)
	}

	// Bob sees none of them: an unknown id, not an ambiguous one.
	resp, out = bob.do("GET", "/api/v1/tasks/12", nil)
	bob.mustStatus(resp, 404, out)
	// A project's route takes no legacy ID.
	resp, out = alice.do("GET", "/api/v1/projects/12", nil)
	alice.mustStatus(resp, 404, out)
}

// An agent token's writes take a key or a legacy ID like every task route, and
// a task in a project kept away from assistants is neither found nor named.
func TestLegacyIDAgentWrites(t *testing.T) {
	e, _, secret, c := agentReady(t)
	away := e.newProject(map[string]any{"name": "Client X", "key_prefix": "CX"})
	home := e.newProject(map[string]any{"name": "Home", "key_prefix": "HM"})
	secretTask := e.newTask(map[string]any{"title": "Contract", "project_id": away, "legacy_id": "12"})
	shown := e.newTask(map[string]any{"title": "Water plants", "project_id": home, "legacy_id": "12"})
	patch := func(ref, title string) (int, map[string]any) {
		resp, out := c.do("PATCH", "/api/v1/tasks/"+ref, map[string]any{"title": title}, bearer(secret)...)
		return resp.StatusCode, out
	}
	if code, out := patch("12", "x"); code != 409 || errCode(out) != "ambiguous_id" {
		t.Fatalf("ambiguous = %d %v", code, out)
	}
	// A task without one reads as null, and the record read can be sent back.
	plain := e.newTask(map[string]any{"title": "Plain", "project_id": home})
	if v, has := e.task(plain)["legacy_id"]; !has || v != nil {
		t.Fatalf("unset legacy_id = %v %v", v, has)
	}
	for _, id := range []string{plain, shown} {
		resp, out := e.do("PATCH", "/api/v1/tasks/"+id, map[string]any{"title": "Echo", "legacy_id": e.task(id)["legacy_id"]})
		e.mustStatus(resp, 200, out)
	}
	e.keepAway(away, true)
	for _, ref := range []string{"12", "hm-1"} {
		if code, out := patch(ref, "By "+ref); code != 200 || out["id"] != shown || out["title"] != "By "+ref {
			t.Fatalf("%s = %d %v", ref, code, out)
		}
	}
	if code, out := patch("CX-1", "x"); code != 404 || errCode(out) != "not_found" {
		t.Fatalf("kept away = %d %v", code, out)
	}
	if e.task(secretTask)["title"] != "Contract" {
		t.Fatal("a task in a project kept away was changed")
	}
}
