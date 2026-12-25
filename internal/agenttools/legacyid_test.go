package agenttools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
)

// OpenSpec change legacy-ids, "Legacy IDs in tools".

func TestLegacyIDTools(t *testing.T) {
	f := newFixture(t)
	c := agent("u1")
	f.put("u1", "project", "p1", map[string]any{"name": "App", "created_at": 1, "key_prefix": "OT"})
	f.task("u1", "t1", "Fix sync", map[string]any{"project_id": "p1", "legacy_id": "WEB-4711"})
	f.task("u1", "t2", "Mentions WEB-4711", map[string]any{"project_id": "p1", "due": map[string]any{"date": "2020-01-01"}})
	f.task("u1", "t3", "Reads like a key", map[string]any{"project_id": "p1", "legacy_id": "OT-1"})

	for _, name := range []string{"web-4711", "OT-1", "t1"} {
		if task := f.mustCall(c, "get_task", map[string]any{"id": name})["task"].(taskOut); task.ID != "t1" || task.Untrusted.LegacyID != "WEB-4711" {
			t.Fatalf("%s: %+v", name, task)
		}
	}
	f.mustCall(c, "update_tasks", map[string]any{"updates": []any{map[string]any{"id": "t2", "blocked_by": []any{"WEB-4711"}, "parent_id": nil}}})
	if got := string(f.get("u1", "t2")["blocked_by"]); !strings.Contains(got, "t1") {
		t.Fatalf("blocked_by = %s", got)
	}
	made := f.mustCall(c, "create_tasks", map[string]any{"items": []any{map[string]any{"title": "Sub", "parent_id": "WEB-4711"}}})
	if got := f.get("u1", made["results"].([]map[string]any)[0]["id"].(string)).String("parent_id"); got != "t1" {
		t.Fatalf("parent_id = %q", got)
	}
	f.mustCall(c, "add_comment", map[string]any{"task_id": "WEB-4711", "body": "Done"})
	f.mustCall(c, "complete_tasks", map[string]any{"ids": []any{"WEB-4711"}})
	if opsync.IsNull(f.get("u1", "t1")["completed_at"]) {
		t.Fatal("not completed")
	}

	// The completed task comes first; the key's task before the legacy ID's.
	search := func(q string) string {
		var ids []string
		for _, task := range f.mustCall(c, "search_tasks", map[string]any{"query": q})["tasks"].([]taskOut) {
			ids = append(ids, task.ID)
		}
		return strings.Join(ids, " ")
	}
	if got := search("WEB-4711"); got != "t1 t2" {
		t.Fatalf("search = %q", got)
	}
	if got := search("OT-1"); got != "t1 t3" {
		t.Fatalf("search = %q", got)
	}
}

func TestLegacyIDOfSeveralTasks(t *testing.T) {
	f := newFixture(t)
	c := agent("u1")
	f.put("u1", "project", "p1", map[string]any{"name": "Secret", "created_at": 1})
	f.task("u1", "a", "One", map[string]any{"legacy_id": "12"})
	f.task("u1", "b", "Two", map[string]any{"legacy_id": "12", "project_id": "p1"})
	_, err := f.call(c, "trash_tasks", map[string]any{"ids": []any{"12"}})
	if !isArgErr(err) || !strings.Contains(err.Error(), "a, b") {
		t.Fatalf("ambiguous: %v", err)
	}
	if !opsync.IsNull(f.get("u1", "a")["deleted_at"]) {
		t.Fatal("a task went to the Trash")
	}

	// A chosen new id, a project's id and a field's id are never read as a legacy ID.
	const id, taskID = "7f3c1a52-6b0e-4c7e-9a57-0d1f1f2a3b4c", "7f3c1a52-6b0e-4c7e-9a57-0d1f1f2a3b4d"
	f.task("u1", "c", "Three", map[string]any{"legacy_id": id})
	f.task("u1", "d", "Four", map[string]any{"legacy_id": taskID})
	f.mustCall(c, "create_project", map[string]any{"name": "New", "id": id})
	f.mustCall(c, "update_project", map[string]any{"id": id, "name": "Newer"})
	f.mustCall(c, "create_tasks", map[string]any{"items": []any{map[string]any{"title": "New", "id": taskID}}})
	if got := f.get("u1", taskID).String("title"); got != "New" {
		t.Fatalf("the new task is %q", got)
	}
	// Now it is a task's own id.
	if task := f.mustCall(c, "get_task", map[string]any{"id": taskID})["task"].(taskOut); task.ID != taskID {
		t.Fatalf("%s opens %s", taskID, task.ID)
	}
}

// A task the assistant may not see is neither found nor counted.
func TestLegacyIDOutOfReach(t *testing.T) {
	f := newFixture(t)
	f.put("u1", "project", "p1", map[string]any{"name": "Secret", "created_at": 1})
	f.task("u1", "a", "One", map[string]any{"legacy_id": "12"})
	f.task("u1", "b", "Two", map[string]any{"legacy_id": "12", "project_id": "p1"})
	f.task("u1", "s", "Hidden", map[string]any{"legacy_id": "13", "project_id": "p1"})
	f.reg.exclusions = NewExclusions(f.db)
	if err := f.reg.exclusions.Set(context.Background(), "u1", "p1", true, f.rec); err != nil {
		t.Fatal(err)
	}
	if task := f.mustCall(agent("u1"), "get_task", map[string]any{"id": "12"})["task"].(taskOut); task.ID != "a" {
		t.Fatalf("12 opens %s", task.ID)
	}
	unknown := func(ctx context.Context, uid, ref string) {
		t.Helper()
		_, err := f.reg.Call(ctx, agent(uid), "get_task", json.RawMessage(`{"id":"`+ref+`"}`))
		if err == nil || strings.Replace(err.Error(), ref, "", 1) != strings.Replace(errText(f, ctx, uid), "NO-1", "", 1) {
			t.Fatalf("%s: %v", ref, err)
		}
	}
	unknown(context.Background(), "u1", "13")
	if tasks := f.mustCall(agent("u1"), "search_tasks", map[string]any{"query": "13"})["tasks"].([]taskOut); len(tasks) != 0 {
		t.Fatalf("search: %+v", tasks)
	}
	unknown(context.Background(), "u2", "12")
	unknown(opsync.WithReach(context.Background(), []string{"elsewhere"}), "u1", "12")
}
