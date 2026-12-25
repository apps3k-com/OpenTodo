package importer

import (
	"fmt"
	"slices"
	"strings"

	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
	"github.com/OpenTodoApp/opentodo/internal/taskkey"
)

// Tasks that bring the key they had in another tool (OpenSpec change task-keys,
// design D11). The file names whole keys (OT-1234): a prefix goes to the project
// that has it already; an import gives no project a key.

const (
	// maxKeyText is longer than any key: 10 letters, a hyphen and 9 digits.
	maxKeyText = 24
	// maxKeyNotes bounds the preview's remarks on a file with many prefixes.
	maxKeyNotes = 20
)

// setKey reads the key a file gives for the row; "" is none.
func (r *Row) setKey(s string) {
	if s = strings.TrimSpace(s); s == "" {
		return
	}
	r.Original = s
	if prefix, number, ok := taskkey.Parse(s); ok {
		r.Key = taskkey.Format(prefix, number)
	}
}

// keyGroup is the new tasks of a file whose keys share a prefix.
type keyGroup struct {
	prefix  string
	rows    []int
	numbers []int64
}

func (fp *foreignPlan) keys() {
	var groups []*keyGroup
	byPrefix := map[string]*keyGroup{}
	for i, row := range fp.rows {
		if row.Kind == KindTask && row.Key == "" && row.Original != "" {
			res := &fp.pl.results[i]
			res.Warnings = append(res.Warnings, fmt.Sprintf("key %q dropped (expected a project's key and a number, such as OT-12)", clip(row.Original, maxKeyText)))
		}
		prefix, number, ok := taskkey.Parse(row.Key)
		if !ok || fp.taskChanges == nil || fp.taskChanges[i] == nil {
			continue
		}
		g := byPrefix[prefix]
		if g == nil {
			g = &keyGroup{prefix: prefix}
			byPrefix[prefix] = g
			groups = append(groups, g)
		}
		g.rows, g.numbers = append(g.rows, i), append(g.numbers, number)
	}
	var notes []string
	// The largest first: the preview names at most maxKeyNotes.
	slices.SortStableFunc(groups, func(a, b *keyGroup) int { return len(b.rows) - len(a.rows) })
	for _, g := range groups {
		project, why := fp.keyProject(g.prefix)
		if project == "" {
			notes = append(notes, fmt.Sprintf("%d %s without the key %s: %s", len(g.rows), plural(len(g.rows), "task arrives", "tasks arrive"), g.prefix, why))
			continue
		}
		if n := fp.takeNumbers(g, project); n != "" {
			notes = append(notes, n)
		}
	}
	if more := len(notes) - maxKeyNotes; more > 0 {
		notes = append(notes[:maxKeyNotes], fmt.Sprintf("%d more remarks on keys", more))
	}
	fp.pl.notes = append(fp.pl.notes, notes...)
}

// keyProject is the project that has the prefix. An import gives none to a
// project: "" comes with the reason why the tasks arrive without their keys.
func (fp *foreignPlan) keyProject(prefix string) (project, why string) {
	pl := fp.pl
	owner := pl.st.ProjectKeys[prefix]
	if owner == "" {
		return "", "no project has it. To keep the numbers, give a project this key before the import, or keep the original IDs as legacy IDs"
	}
	e := pl.byKind[KindProject][owner]
	switch {
	case e != nil && e.Deleted():
		return "", fmt.Sprintf("the deleted project %q has it until it is deleted permanently from the Trash", e.String("name"))
	case e == nil || pl.keySpace(owner).Ceiling == 0:
		return "", "another project on this server has it"
	}
	return owner, ""
}

// takeNumbers gives the group's tasks their numbers in the project. A task in
// another project keeps the key as an earlier one. A number whose task is in the
// Trash goes over to the imported task, as after a move (design D4). It returns
// a remark for the preview, or "".
func (fp *foreignPlan) takeNumbers(g *keyGroup, project string) string {
	pl := fp.pl
	space := pl.keySpace(project)
	inFile := map[int64]bool{}
	elsewhere := 0
	for k, i := range g.rows {
		n, c := g.numbers[k], fp.taskChanges[i]
		holder, held := space.Held[n]
		why := ""
		switch {
		case inFile[n]:
			why = "an earlier row of this file has it"
		case n > space.Ceiling:
			why = "the number is higher than you can give"
		case held && (!holder.Replaceable || pl.byKind[KindTask][holder.Task] == nil):
			why = "another task has or had it"
		}
		if why != "" {
			pl.results[i].Warnings = append(pl.results[i].Warnings, fmt.Sprintf("key %s dropped (%s)", fp.rows[i].Key, why))
			continue
		}
		inFile[n] = true
		if held {
			c.fields = append(c.fields, field{"copied_from", raw(holder.Task)})
		} else {
			c.fields = append(c.fields, field{"numbers", raw([]string{taskkey.Entry{Project: project, Number: n}.String()})})
		}
		c.numbered = true
		if fp.plans[i].projectID != project {
			elsewhere++
		}
	}
	if elsewhere == 0 {
		return ""
	}
	return fmt.Sprintf("%d %s with the key %s outside the project %q: the key opens %s but is not shown",
		elsewhere, plural(elsewhere, "task", "tasks"), g.prefix, pl.projectLabel(project), plural(elsewhere, "it", "them"))
}

// keySpace is what an existing project's numbers leave open.
func (pl *planner) keySpace(project string) opsync.KeySpace {
	if pl.st.KeySpace == nil {
		return opsync.KeySpace{}
	}
	return pl.st.KeySpace(project)
}
