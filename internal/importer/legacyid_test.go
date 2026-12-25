package importer

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
)

// OpenSpec change legacy-ids, "Choose what happens to original IDs".

var legacyIDs = Options{TaskIDs: TaskIDsLegacy, Duplicates: "import"}

func (h keyBench) legacyPreview(data string, opts Options) *Plan {
	h.t.Helper()
	plan, err := h.svc.Preview(context.Background(), h.uid, []byte(data), opts)
	if err != nil {
		h.t.Fatal(err)
	}
	return plan
}

// wantLegacy imports the file and checks the legacy ID of each live task, by title.
func (h keyBench) wantLegacy(data string, opts Options, want map[string]string) {
	h.t.Helper()
	if job := h.run(data, opts); job.Status != StatusDone || job.Totals.Refused != 0 {
		h.t.Fatalf("job = %+v", job)
	}
	got := map[string]string{}
	for _, task := range h.list("task", false) {
		got[task.String("title")] = task.String("legacy_id")
	}
	if !maps.Equal(got, want) {
		h.t.Fatalf("legacy IDs = %v, want %v", got, want)
	}
}

const linearTwo = "ID,Team,Title,Status,Priority,UUID\nENG-12,Engineering,Twelve,Todo,High,u-1\nENG-15,Engineering,Fifteen,Todo,High,u-2\n"

func TestImportLegacyIDs(t *testing.T) {
	h := keyBench{newHarness(t)}
	h.write("d", 1, "project", "eng", map[string]any{"name": "Engineering", "created_at": 1, "key_prefix": "OT"})
	if plan := h.legacyPreview(linearTwo, legacyIDs); len(plan.Notes) != 0 || plan.Totals.Warnings != 0 {
		t.Fatalf("notes = %q, %d warnings", plan.Notes, plan.Totals.Warnings)
	}
	h.wantLegacy(linearTwo, legacyIDs, map[string]string{"Twelve": "ENG-12", "Fifteen": "ENG-15"})
	h.want(map[string]string{"Twelve": "OT-1", "Fifteen": "OT-2"})
	id, err := h.sync.ResolveTaskRef(context.Background(), h.uid, "eng-15", nil)
	if e, _ := h.sync.Get(context.Background(), h.uid, "task", id); err != nil || e.String("title") != "Fifteen" {
		t.Fatalf("eng-15 opens %q, %v", id, err)
	}
}

// Without the choice nothing changes; a legacy_id column is kept with either.
func TestImportLegacyIDsDefault(t *testing.T) {
	h := keyBench{newHarness(t)}
	h.wantLegacy("id,key,title\n4711,OT-1,Plain\n", Options{}, map[string]string{"Plain": ""})
	h = keyBench{newHarness(t)}
	h.wantLegacy("id,key,legacy_id,title\n4711,OT-1,WEB-9,Named\n", Options{}, map[string]string{"Named": "WEB-9"})
	h = keyBench{newHarness(t)}
	h.wantLegacy(`[{"id":"a","key":"OT-1","legacy_id":"WEB-9","title":"Named"}]`, legacyIDs, map[string]string{"Named": "WEB-9"})
	if _, err := h.svc.Preview(context.Background(), h.uid, []byte("title\nA\n"), Options{TaskIDs: "both"}); err == nil {
		t.Fatal("an unknown choice was taken")
	}
}

func TestImportLegacyIDsOfFormats(t *testing.T) {
	for name, c := range map[string]struct {
		data string
		want map[string]string
	}{
		"csv id":        {"id,title\n4711,A\n,B\n", map[string]string{"A": "4711", "B": ""}},
		"csv key first": {"id,key,title\n4711,WEB-1,A\n4712,1234,B\n", map[string]string{"A": "WEB-1", "B": "1234"}},
		"csv no id":     {"title\nA\n", map[string]string{"A": ""}},
		"json":          {`[{"id":"a1","title":"A"},{"id":"a2","key":"WEB-1","title":"B"}]`, map[string]string{"A": "a1", "B": "WEB-1"}},
		"vikunja": {`[{"id":3,"title":"Home","identifier":"HOME","position":1,"hex_color":"","tasks":[{"id":9,"title":"A","index":41,"done":false},{"id":10,"title":"B","done":false}],"views":[]}]`,
			map[string]string{"A": "HOME-41", "B": "10"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := keyBench{newHarness(t)}
			h.wantLegacy(c.data, legacyIDs, c.want)
		})
	}
}

func TestImportLegacyIDRemarks(t *testing.T) {
	h := keyBench{newHarness(t)}
	h.addUser("u2")
	if _, err := h.sync.Apply(context.Background(), "u2", []opsync.Op{{ID: "k1", Entity: "project", EntityID: "other", Field: "key_prefix", Value: raw("HERS"), TS: 1, Device: "d"}}); err != nil {
		t.Fatal(err)
	}
	h.write("d", 1, "project", "app", map[string]any{"name": "App", "created_at": 1, "key_prefix": "OT"})
	h.write("d", 2, "task", "old", map[string]any{"title": "Old", "created_at": 1, "legacy_id": "x1"})
	file := "key,title,project\nOT-1,A,App\not-2,B,App\nX1,C,App\nHERS-1,D,App\nQ,E,App\nq,F,App\n,G,App\na b,H,App\n"
	plan := h.legacyPreview(file, legacyIDs)
	// Another person's project is not told of.
	want := []string{
		"2 tasks arrive without a legacy ID: the file has none for them",
		"2 legacy IDs name several tasks: the search finds them all, but the ID alone opens none",
		`2 legacy IDs read like the keys of the project "App" (OT): where a task there has that key, the ID opens that task`,
	}
	if !slices.Equal(plan.Notes, want) {
		t.Fatalf("notes = %q", plan.Notes)
	}
	if w := rowWarnings(plan, "H"); !slices.Equal(w, []string{`legacy ID "a b" dropped (at most 200 characters, no spaces)`}) {
		t.Fatalf("warnings = %q", w)
	}

	// A hostile file floods neither.
	long := strings.Repeat("X", 5000)
	if w := rowWarnings(h.legacyPreview("key,title\n"+long+",Long\n", legacyIDs), "Long"); len(w) != 1 || len(w[0]) > 120 {
		t.Fatalf("warnings = %q", w)
	}
	many := strings.Builder{}
	many.WriteString("key,title\n")
	for i := range 40 {
		h.write("d", int64(10+i), "project", fmt.Sprint("p", i), map[string]any{"name": fmt.Sprint("P", i), "created_at": 1, "key_prefix": fmt.Sprint("K", i)})
		fmt.Fprintf(&many, "K%d-1,T%d\n", i, i)
	}
	if notes := h.legacyPreview(many.String(), legacyIDs).Notes; len(notes) != maxKeyNotes+1 {
		t.Fatalf("notes = %q", notes)
	}
}

// An OpenTodo export carries them; overwriting never changes one.
func TestLegacyIDsInOwnExport(t *testing.T) {
	export := func(legacy, title string) string {
		return `{"format": "opentodo-export", "version": 1, "exportedAt": "2026-12-20T10:00:00Z", "userId": "u1", "projects": [],
			"tasks": [{"id": "t1", "title": "` + title + `", "project_id": null, "priority": 4, "position": 1, "created_at": 5, "labels": [], "legacy_id": ` + legacy + `}]}`
	}
	h := keyBench{newHarness(t)}
	h.wantLegacy(export(`"WEB-1"`, "A"), Options{}, map[string]string{"A": "WEB-1"})
	h.wantLegacy(export(`"WEB-2"`, "B"), Options{Existing: "overwrite"}, map[string]string{"B": "WEB-1"})
	h.wantLegacy(export(`null`, "C"), Options{Existing: "overwrite"}, map[string]string{"C": "WEB-1"})
}
