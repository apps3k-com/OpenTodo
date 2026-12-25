package agenttools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
)

// OpenSpec change task-keys, "Task keys in tools".

func TestTaskKeyTools(t *testing.T) {
	f := newFixture(t)
	c := agent("u1")
	f.put("u1", "project", "p1", map[string]any{"name": "App", "created_at": 1})
	f.put("u1", "project", "p2", map[string]any{"name": "Web", "created_at": 1})
	f.mustCall(c, "update_project", map[string]any{"id": "p1", "key_prefix": "ot"})
	made := f.mustCall(c, "create_tasks", map[string]any{"items": []any{map[string]any{"title": "Fix sync", "project_id": "p1"}, map[string]any{"title": "Mention OT-1", "project_id": "p1"}}})
	first, second := made["results"].([]map[string]any)[0], made["results"].([]map[string]any)[1]
	if first["key"] != "OT-1" || second["key"] != "OT-2" {
		t.Fatalf("created keys: %v, %v", first["key"], second["key"])
	}

	got := f.mustCall(c, "get_task", map[string]any{"id": "ot-1"})
	if task := got["task"].(taskOut); task.ID != first["id"] || task.Key != "OT-1" {
		t.Fatalf("get_task by key: %+v", task)
	}
	// Lists, objects in lists and references inside them take keys.
	f.mustCall(c, "update_tasks", map[string]any{"updates": []any{map[string]any{"id": "OT-2", "blocked_by": []any{"OT-1"}}}})
	if got := string(f.get("u1", second["id"].(string))["blocked_by"]); !strings.Contains(got, first["id"].(string)) {
		t.Fatalf("blocked_by = %s", got)
	}
	f.mustCall(c, "add_comment", map[string]any{"task_id": "OT-1", "body": "Done in #12"})
	f.mustCall(c, "complete_tasks", map[string]any{"ids": []any{"OT-1"}})

	// The completed task comes first when its key is asked for.
	tasks := f.mustCall(c, "search_tasks", map[string]any{"query": "OT-1"})["tasks"].([]taskOut)
	if len(tasks) != 2 || tasks[0].Key != "OT-1" || tasks[1].Key != "OT-2" {
		t.Fatalf("search: %+v", tasks)
	}

	projects, _ := json.Marshal(f.mustCall(c, "list_projects", nil))
	if !strings.Contains(string(projects), `"key_prefix":"OT"`) {
		t.Fatalf("list_projects: %s", projects)
	}
	if _, err := f.call(c, "update_project", map[string]any{"id": "p2", "key_prefix": "OT"}); toolCode(err) != opsync.ReasonKeyTaken {
		t.Fatalf("taken: %v", err)
	}
	if _, err := f.call(c, "update_project", map[string]any{"id": "p2", "key_prefix": "GH"}); !isArgErr(err) {
		t.Fatalf("GH: %v", err)
	}
	f.mustCall(c, "update_project", map[string]any{"id": "p1", "key_prefix": nil})
	if task := f.mustCall(c, "get_task", map[string]any{"id": "OT-1"})["task"].(taskOut); task.Key != "" {
		t.Fatalf("cleared key shows %q", task.Key)
	}
}

func TestTaskKeyOutOfReach(t *testing.T) {
	f := newFixture(t)
	f.put("u1", "project", "p1", map[string]any{"name": "App", "created_at": 1, "key_prefix": "OT"})
	f.task("u1", "t1", "Secret", map[string]any{"project_id": "p1"})
	// Everyone gets the answer of a key that does not exist, with the key as given.
	unknown := func(ctx context.Context, uid string) {
		t.Helper()
		for _, key := range []string{"OT-1", "OT-99"} {
			_, err := f.reg.Call(ctx, agent(uid), "get_task", json.RawMessage(`{"id":"`+key+`"}`))
			if err == nil || strings.Contains(err.Error(), "t1") || strings.Replace(err.Error(), key, "", 1) != strings.Replace(errText(f, ctx, uid), "NO-1", "", 1) {
				t.Fatalf("%s: %v", key, err)
			}
		}
	}
	unknown(context.Background(), "u2")
	unknown(opsync.WithReach(context.Background(), []string{"elsewhere"}), "u1")
	f.reg.exclusions = NewExclusions(f.db)
	if err := f.reg.exclusions.Set(context.Background(), "u1", "p1", true, f.rec); err != nil {
		t.Fatal(err)
	}
	unknown(context.Background(), "u1")
}

func errText(f *fixture, ctx context.Context, uid string) string {
	_, err := f.reg.Call(ctx, agent(uid), "get_task", json.RawMessage(`{"id":"NO-1"}`))
	return err.Error()
}
