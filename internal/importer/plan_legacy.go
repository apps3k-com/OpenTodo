package importer

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/OpenTodoApp/opentodo/internal/origin"
	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
	"github.com/OpenTodoApp/opentodo/internal/taskkey"
)

// Legacy IDs in an import (OpenSpec change legacy-ids, design D5): the file's own
// task IDs kept as text, while OpenTodo numbers the tasks itself.

// TaskIDsLegacy is the TaskIDs option that keeps the file's IDs as legacy IDs.
const TaskIDsLegacy = "legacy"

// original is the ID the task had in the source: the one it shows people, else
// the one it stores, which is the origin's. "" when the importer made it up.
func (r *Row) original() string {
	if id := cmp.Or(r.Original, r.StoredID); id != "" || r.Origin == nil {
		return id
	}
	id := r.Origin.ID
	// OmniFocus names positions. A colon marks an ID the importer built: a digest
	// with a counter (Todoist's CSV), a checklist item, a habit by its name.
	if r.Origin.Kind == origin.KindImport && (r.Origin.Provider == "omnifocus" || r.Origin.Provider != icsFormat && strings.Contains(id, ":")) {
		return ""
	}
	return id
}

// taskIDs gives the new tasks the IDs the file names for them, as the options say.
func (fp *foreignPlan) taskIDs() {
	keep := fp.pl.opts.TaskIDs == TaskIDsLegacy
	if !keep {
		fp.keys()
	}
	var ids []string
	missing := 0
	for i := range fp.rows {
		row := &fp.rows[i]
		if fp.taskChanges[i] == nil {
			continue
		}
		id := row.Legacy
		if id == "" && keep {
			id = row.original()
		}
		if id != "" && !opsync.ValidLegacyID(id) {
			res := &fp.pl.results[i]
			res.Warnings = append(res.Warnings, fmt.Sprintf("legacy ID %q dropped (at most %d characters, no spaces)", clip(id, maxKeyText), opsync.MaxLegacyID))
			id = ""
		}
		if id == "" {
			missing++
			continue
		}
		fp.taskChanges[i].fields = append(fp.taskChanges[i].fields, field{"legacy_id", raw(id)})
		ids = append(ids, id)
	}
	if keep && missing > 0 {
		fp.pl.notes = append(fp.pl.notes, fmt.Sprintf("%d %s without a legacy ID: the file has none for %s", missing, plural(missing, "task arrives", "tasks arrive"), plural(missing, "it", "them")))
	}
	fp.legacyNotes(ids)
}

// legacyNotes says which of the new legacy IDs open no task or another one (design D4).
func (fp *foreignPlan) legacyNotes(ids []string) {
	pl := fp.pl
	if len(ids) == 0 {
		return
	}
	count := map[string]int{}
	for _, t := range pl.byKind[KindTask] {
		if id := t.String("legacy_id"); id != "" && !t.Deleted() {
			count[strings.ToLower(id)]++
		}
	}
	for _, id := range ids {
		count[strings.ToLower(id)]++
	}
	several := map[string]bool{}
	keyed := map[string]int{}
	var prefixes []string
	for _, id := range ids {
		if id = strings.ToLower(id); count[id] > 1 {
			several[id] = true
		}
		prefix, _, ok := taskkey.Parse(id)
		if p := pl.byKind[KindProject][pl.st.ProjectKeys[prefix]]; !ok || p == nil || p.Deleted() {
			continue
		}
		if keyed[prefix]++; keyed[prefix] == 1 {
			prefixes = append(prefixes, prefix)
		}
	}
	var notes []string
	if n := len(several); n > 0 {
		notes = append(notes, fmt.Sprintf("%d legacy %s several tasks: the search finds them all, but the ID alone opens none", n, plural(n, "ID names", "IDs name")))
	}
	slices.SortStableFunc(prefixes, func(a, b string) int { return keyed[b] - keyed[a] })
	for _, prefix := range prefixes {
		n := keyed[prefix]
		notes = append(notes, fmt.Sprintf("%d legacy %s like the keys of the project %q (%s): where a task there has that key, the ID opens that task",
			n, plural(n, "ID reads", "IDs read"), pl.projectLabel(pl.st.ProjectKeys[prefix]), prefix))
	}
	if more := len(notes) - maxKeyNotes; more > 0 {
		notes = append(notes[:maxKeyNotes], fmt.Sprintf("%d more remarks on legacy IDs", more))
	}
	pl.notes = append(pl.notes, notes...)
}
