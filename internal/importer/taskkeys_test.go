package importer

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
)

const taskKeysExport = `{
  "format": "opentodo-export", "version": 1, "exportedAt": "2026-12-20T10:00:00Z", "userId": "u1",
  "projects": [{"id": "p1", "name": "App", "created_at": 1, "key_prefix": "OT", "past_prefixes": ["APP"]}],
  "tasks": [
    {"id": "t1", "title": "Fix sync", "project_id": "p1", "priority": 4, "position": 1, "created_at": 5, "labels": [], "key": "OT-7", "past_keys": ["APP-7"], "numbers": ["p1:7"]},
    {"id": "t2", "title": "New since", "project_id": "p1", "priority": 4, "position": 2, "created_at": 6, "labels": [], "key": null, "past_keys": [], "numbers": []}
  ]
}`

// TestTaskKeys (OpenSpec change task-keys, D11): an import keeps a project's key
// and its tasks' numbers while they are free; a key another project has is left
// out and the preview says so.
func TestTaskKeys(t *testing.T) {
	ctx := context.Background()
	keys := func(h *harness) map[string]string {
		projects, err := h.sync.KeyProjects(ctx, h.uid)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, task := range h.list("task", false) {
			out[task.String("id")], _ = opsync.TaskKeys(task, projects)
		}
		return out
	}

	h := newHarness(t)
	plan, err := h.svc.Preview(ctx, h.uid, []byte(taskKeysExport), Options{})
	if err != nil || plan.Totals.Warnings != 0 {
		t.Fatalf("preview: %+v, %v", plan.Rows, err)
	}
	if job := h.run(taskKeysExport, Options{}); job.Status != StatusDone || job.Totals.Refused != 0 {
		t.Fatalf("job = %+v", job)
	}
	if got := keys(h); got["t1"] != "OT-7" || got["t2"] != "OT-8" {
		t.Fatalf("keys = %v", got)
	}
	if id, _ := h.sync.ResolveTaskKey(ctx, h.uid, "APP-7"); id != "t1" {
		t.Fatalf("the past key names %q", id)
	}

	h = newHarness(t)
	raw, _ := json.Marshal("OT")
	if _, err := h.sync.ApplyStrict(ctx, h.uid, []opsync.Op{{ID: "k1", Entity: "project", EntityID: "other", Field: "key_prefix", Value: raw, TS: 1, Device: "d"}}); err != nil {
		t.Fatal(err)
	}
	plan, err = h.svc.Preview(ctx, h.uid, []byte(taskKeysExport), Options{})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(plan.Rows, func(r RowResult) bool { return r.SourceID == "p1" })
	if w := plan.Rows[i].Warnings; !slices.Equal(w, []string{"key OT dropped (another project of this server has it)"}) {
		t.Fatalf("warnings = %v", w)
	}
	if job := h.run(taskKeysExport, Options{}); job.Status != StatusDone || job.Totals.Refused != 0 {
		t.Fatalf("job = %+v", job)
	}
	if got := keys(h); got["t1"] != "" {
		t.Fatalf("keys = %v", got)
	}
}
