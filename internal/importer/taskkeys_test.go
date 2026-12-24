package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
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

// keyBench imports files and reads the keys their tasks have after.
type keyBench struct{ *harness }

func (h keyBench) preview(data string) *Plan {
	h.t.Helper()
	plan, err := h.svc.Preview(context.Background(), h.uid, []byte(data), Options{})
	if err != nil {
		h.t.Fatal(err)
	}
	return plan
}

func (h keyBench) importFile(data string) *Job {
	h.t.Helper()
	job := h.run(data, Options{Duplicates: "import"})
	if job.Status != StatusDone || job.Totals.Refused != 0 {
		h.t.Fatalf("job = %+v", job)
	}
	return job
}

// want checks the key of each live task, by title.
func (h keyBench) want(want map[string]string) {
	h.t.Helper()
	projects, err := h.sync.KeyProjects(context.Background(), h.uid)
	if err != nil {
		h.t.Fatal(err)
	}
	got := map[string]string{}
	for _, task := range h.list("task", false) {
		got[task.String("title")], _ = opsync.TaskKeys(task, projects)
	}
	if !maps.Equal(got, want) {
		h.t.Fatalf("keys = %v, want %v", got, want)
	}
}

// opens checks which live task, by title, a key names.
func (h keyBench) opens(key, title string) {
	h.t.Helper()
	id, err := h.sync.ResolveTaskKey(context.Background(), h.uid, key)
	if err != nil {
		h.t.Fatal(err)
	}
	e, _ := h.sync.Get(context.Background(), h.uid, "task", id)
	if e.String("title") != title {
		h.t.Fatalf("%s opens %q, want %q", key, e.String("title"), title)
	}
}

func rowWarnings(p *Plan, title string) []string {
	for _, r := range p.Rows {
		if r.Title == title {
			return r.Warnings
		}
	}
	return nil
}

const keyedCSV = "key,title,project,parent\nOT-7,First,App,\n,Without,App,\not-1234,Second,App,OT-7\n"

const noProjectHasOT = "2 tasks arrive without the key OT: no project has it. To keep the numbers, give a project this key before the import, or keep the original IDs as legacy IDs"

// An import gives no project a key: without one, it is the import it always was.
func TestImportKeysGiveNoProjectAKey(t *testing.T) {
	for name, existing := range map[string]bool{"a new project": false, "a project without a key": true} {
		t.Run(name, func(t *testing.T) {
			h := keyBench{newHarness(t)}
			if existing {
				h.write("d", 1, "project", "app", map[string]any{"name": "App", "created_at": 1})
			}
			if plan := h.preview(keyedCSV); !slices.Equal(plan.Notes, []string{noProjectHasOT}) {
				t.Fatalf("notes = %q", plan.Notes)
			}
			h.importFile(keyedCSV)
			h.want(map[string]string{"First": "", "Second": "", "Without": ""})
			for _, p := range h.list("project", false) {
				if p.String("key_prefix") != "" || p.Number("key_start") != 0 {
					t.Fatalf("the project got the key %q", p.String("key_prefix"))
				}
			}
		})
	}
}

func TestImportKeysIntoAnEmptyProject(t *testing.T) {
	h := keyBench{newHarness(t)}
	h.write("d", 1, "project", "app", map[string]any{"name": "App", "created_at": 1, "key_prefix": "OT"})
	plan := h.preview(keyedCSV)
	if len(plan.Notes) != 0 {
		t.Fatalf("notes = %q", plan.Notes)
	}
	if w := rowWarnings(h.preview("key,title\n1234,Bare\n"), "Bare"); !slices.Equal(w, []string{`key "1234" dropped (expected a project's key and a number, such as OT-12)`}) {
		t.Fatalf("a bare number: %q", w)
	}
	job := h.importFile(keyedCSV)
	h.want(map[string]string{"First": "OT-7", "Second": "OT-1234", "Without": "OT-1235"})
	var first string
	for _, task := range h.list("task", false) {
		if task.String("title") == "First" {
			first = task.String("id")
		}
	}
	for _, task := range h.list("task", false) {
		if task.String("title") == "Second" && task.String("parent_id") != first {
			t.Fatal("a parent named by its key was not found")
		}
	}
	// A deleted project holds its key; the preview says how to free it.
	if _, err := h.svc.Undo(context.Background(), h.uid, job.ID); err != nil {
		t.Fatal(err)
	}
	h.write("d", 9, "project", "app", map[string]any{"deleted_at": 9})
	want := []string{`2 tasks arrive without the key OT: the deleted project "App" has it until it is deleted permanently from the Trash`}
	if plan = h.preview(keyedCSV); !slices.Equal(plan.Notes, want) {
		t.Fatalf("notes = %q", plan.Notes)
	}
}

func TestImportKeysIntoAProjectWithTasks(t *testing.T) {
	h := keyBench{newHarness(t)}
	h.write("d", 1, "project", "app", map[string]any{"name": "App", "created_at": 1, "key_prefix": "OT", "key_start": 3})
	h.write("d", 2, "task", "old", map[string]any{"title": "Old", "project_id": "app", "created_at": 1})
	h.importFile("key,title,project\nOT-1,First,App\nOT-2,Second,App\n")
	h.want(map[string]string{"First": "OT-1", "Second": "OT-2", "Old": "OT-3"})

	// Free numbers are taken, given ones are not.
	again := "id,key,title,project\n1,OT-2,Two again,App\n2,OT-8,Eight,App\n3,OT-8,Eight too,App\n4,OT-100000001,Far,App\n"
	plan := h.preview(again)
	for title, why := range map[string]string{"Two again": "key OT-2 dropped (another task has or had it)", "Eight too": "key OT-8 dropped (an earlier row of this file has it)", "Far": "key OT-100000001 dropped (the number is higher than you can give)"} {
		if w := rowWarnings(plan, title); !slices.Equal(w, []string{why}) {
			t.Fatalf("%s: %q", title, w)
		}
	}
	job := h.importFile(again)
	h.want(map[string]string{"First": "OT-1", "Second": "OT-2", "Old": "OT-3", "Eight": "OT-8", "Two again": "OT-9", "Eight too": "OT-10", "Far": "OT-11"})

	// Undone and imported again, the tasks have the same keys (a deleted task hands its number on).
	if _, err := h.svc.Undo(context.Background(), h.uid, job.ID); err != nil {
		t.Fatal(err)
	}
	if w := rowWarnings(h.preview(again), "Eight"); len(w) != 0 {
		t.Fatalf("after Undo: %q", w)
	}
	h.importFile("key,title,project\nOT-8,Eight,App\n")
	h.want(map[string]string{"First": "OT-1", "Second": "OT-2", "Old": "OT-3", "Eight": "OT-8"})
	h.opens("OT-8", "Eight")
}

func TestImportKeysAcrossProjects(t *testing.T) {
	h := keyBench{newHarness(t)}
	h.addUser("u2")
	if _, err := h.sync.Apply(context.Background(), "u2", []opsync.Op{{ID: "k1", Entity: "project", EntityID: "other", Field: "key_prefix", Value: raw("HERS"), TS: 1, Device: "d"}}); err != nil {
		t.Fatal(err)
	}
	h.write("d", 2, "project", "web", map[string]any{"name": "Web", "created_at": 1, "key_prefix": "ENG"})
	const file = `[{"title":"A","project":"Web","key":"ENG-1"},{"title":"B","project":"Web","key":"ENG-2"},{"title":"C","project":"Ops","key":"ENG-3"},
		{"title":"D","project":"Web","key":"QA-4"},{"title":"E","project":"Lab","key":"HERS-5"},{"title":"F","key":"IN-6"}]`
	want := []string{
		`1 task with the key ENG outside the project "Web": the key opens it but is not shown`,
		"1 task arrives without the key QA: no project has it. To keep the numbers, give a project this key before the import, or keep the original IDs as legacy IDs",
		"1 task arrives without the key HERS: another project on this server has it",
		"1 task arrives without the key IN: no project has it. To keep the numbers, give a project this key before the import, or keep the original IDs as legacy IDs",
	}
	if plan := h.preview(file); !slices.Equal(plan.Notes, want) {
		t.Fatalf("notes = %q", plan.Notes)
	}
	h.importFile(file)
	h.want(map[string]string{"A": "ENG-1", "B": "ENG-2", "C": "", "D": "ENG-4", "E": "", "F": ""})
	h.opens("ENG-3", "C")
}

// An editor brings numbers into a shared project, up to their limit.
func TestImportKeysAsAnEditor(t *testing.T) {
	h := keyBench{newHarness(t)}
	h.addUser("u2")
	h.write("d", 1, "project", "app", map[string]any{"name": "App", "created_at": 1, "key_prefix": "OT"})
	if _, err := h.sync.AddMember(context.Background(), "u1", "app", "u2", opsync.RoleEditor); err != nil {
		t.Fatal(err)
	}
	h.uid = "u2"
	const file = "key,title,project\nOT-5,Five,App\nOT-20000,Far,App\n"
	if w := rowWarnings(h.preview(file), "Far"); !slices.Equal(w, []string{"key OT-20000 dropped (the number is higher than you can give)"}) {
		t.Fatalf("an editor's far number: %q", w)
	}
	h.importFile(file)
	h.want(map[string]string{"Five": "OT-5", "Far": "OT-6"})
}

// The other formats that name keys.
func TestImportKeysFromOtherApps(t *testing.T) {
	h := keyBench{newHarness(t)}
	h.write("d", 1, "project", "eng", map[string]any{"name": "Engineering", "created_at": 1, "key_prefix": "ENG"})
	h.importFile("ID,Team,Title,Status,Priority,UUID\nENG-12,Engineering,From Linear,Todo,High,u-1\n")
	h.want(map[string]string{"From Linear": "ENG-12"})

	h = keyBench{newHarness(t)}
	h.write("d", 1, "project", "home", map[string]any{"name": "Home", "created_at": 1, "key_prefix": "HOME"})
	h.importFile(`[{"id":3,"title":"Home","identifier":"HOME","position":1,"hex_color":"","tasks":[{"id":9,"title":"From Vikunja","index":41,"done":false},{"id":10,"title":"No index","done":false}],"views":[]}]`)
	h.want(map[string]string{"From Vikunja": "HOME-41", "No index": "HOME-42"})
}

// A task in the Trash hands its number on only when it has no other one, which the
// imported task would get as well.
func TestImportKeysOfATaskWithTwoNumbers(t *testing.T) {
	h := keyBench{newHarness(t)}
	h.write("d", 1, "project", "app", map[string]any{"name": "App", "created_at": 1, "key_prefix": "OT"})
	h.write("d", 2, "project", "qq", map[string]any{"name": "Private", "created_at": 1, "key_prefix": "QQ"})
	h.write("d", 3, "task", "moved", map[string]any{"title": "Moved", "project_id": "app", "created_at": 1})
	h.write("d", 4, "task", "moved", map[string]any{"project_id": "qq"})
	h.write("d", 5, "task", "moved", map[string]any{"deleted_at": 5})
	const file = "key,title,project\nOT-1,One,App\n"
	if w := rowWarnings(h.preview(file), "One"); !slices.Equal(w, []string{"key OT-1 dropped (another task has or had it)"}) {
		t.Fatalf("warnings = %q", w)
	}
	h.importFile(file)
	h.want(map[string]string{"One": "OT-2"})
}

// A hostile file neither repeats a long text on every row nor floods the preview.
func TestImportKeysBoundsRemarks(t *testing.T) {
	h := keyBench{newHarness(t)}
	long := strings.Repeat("X", 1000)
	if w := rowWarnings(h.preview("key,title\n"+long+"-1,Long\n"), "Long"); len(w) != 1 || len(w[0]) > 120 {
		t.Fatalf("warnings = %q", w)
	}
	vikunja := h.preview(`[{"id":3,"title":"Home","identifier":"` + long + `","position":1,"hex_color":"","tasks":[{"id":9,"title":"A","index":41,"done":false}],"views":[]}]`)
	if w := rowWarnings(vikunja, "A"); len(w) != 0 {
		t.Fatalf("warnings = %q", w)
	}
	file := strings.Builder{}
	file.WriteString("key,title,project\n")
	for i := range 30 {
		fmt.Fprintf(&file, "K%d-1,T%d,P%d\n", i, i, i)
	}
	notes := h.preview(file.String()).Notes
	if len(notes) != maxKeyNotes+1 || notes[maxKeyNotes] != "10 more remarks on keys" {
		t.Fatalf("notes = %q", notes)
	}
}
