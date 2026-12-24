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
// that has it, or to the one that gets most of its tasks.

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
	// A file may repeat one long text on every row: the warning keeps its start.
	if len(s) > maxKeyText {
		s = strings.ToValidUTF8(s[:maxKeyText], "") + "…"
	}
	prefix, number, ok := taskkey.Parse(s)
	if !ok {
		r.warn("key %q dropped (expected a project's key and a number, such as OT-12)", s)
		return
	}
	r.Key = taskkey.Format(prefix, number)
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
	fp.names = map[string]string{}
	for _, named := range []map[string]*projPlan{fp.projByFileName, fp.projBySource} {
		for _, pp := range named {
			fp.names[pp.id] = pp.name
		}
	}
	var notes []string
	// The largest first: a project can take one key only.
	slices.SortStableFunc(groups, func(a, b *keyGroup) int { return len(b.rows) - len(a.rows) })
	keyed := map[string]bool{}
	for _, g := range groups {
		project, why := fp.keyProject(g, keyed)
		if project == "" {
			notes = append(notes, fmt.Sprintf("%d %s without the key %s: %s", len(g.rows), plural(len(g.rows), "task arrives", "tasks arrive"), g.prefix, why))
			continue
		}
		if why != "" {
			notes = append(notes, why)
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

// keyProject is the project whose tasks have the group's prefix. A free prefix is
// given to one, and why says so; "" comes with the reason why none has it.
func (fp *foreignPlan) keyProject(g *keyGroup, keyed map[string]bool) (project, why string) {
	pl := fp.pl
	if owner := pl.st.ProjectKeys[g.prefix]; owner != "" {
		e := pl.byKind[KindProject][owner]
		switch {
		case e != nil && e.Deleted():
			return "", fmt.Sprintf("the deleted project %q has it until it is deleted permanently from the Trash", e.String("name"))
		case e == nil || pl.keySpace(owner).Ceiling == 0:
			return "", "another project on this server has it"
		}
		return owner, ""
	}
	count := map[string]int{}
	for _, i := range g.rows {
		id := fp.plans[i].projectID
		if count[id]++; id == "" || keyed[id] || (project != "" && count[id] <= count[project]) {
			continue
		}
		if e := pl.byKind[KindProject][id]; e == nil || e.String("key_prefix") == "" && pl.keySpace(id).SetsKey {
			project = id
		}
	}
	if project == "" {
		return "", "they are in no project, or in one that has another key or whose key you can't set"
	}
	keyed[project] = true
	// Tasks the project already has are numbered with its key: above the file's.
	start := int64(pl.byKind[KindProject][project].Number("key_start"))
	for _, n := range g.numbers {
		if n < opsync.MaxKeyStart {
			start = max(start, n+1)
		}
	}
	fields := []field{{"key_prefix", raw(g.prefix)}}
	if start > 0 {
		fields = append(fields, field{"key_start", raw(start)})
	}
	if c := fp.projChangeByID[project]; c != nil {
		c.fields = append(c.fields, fields...)
	} else if ip := pl.implicitByID[project]; ip != nil {
		ip.fields = fields
	} else {
		fp.keyChanges = append(fp.keyChanges, change{entity: KindProject, id: project, fields: fields})
	}
	return project, fmt.Sprintf("the project %q gets the key %s", fp.projectName(project), g.prefix)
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
		elsewhere, plural(elsewhere, "task", "tasks"), g.prefix, fp.projectName(project), plural(elsewhere, "it", "them"))
}

func (fp *foreignPlan) projectName(id string) string {
	if name := fp.names[id]; name != "" {
		return name
	}
	return fp.pl.projectLabel(id)
}

// keySpace is what a project's numbers leave open: everything in a new one.
func (pl *planner) keySpace(project string) opsync.KeySpace {
	if pl.byKind[KindProject][project] == nil || pl.st.KeySpace == nil {
		return opsync.KeySpace{Ceiling: opsync.MaxKeyStart, SetsKey: true}
	}
	return pl.st.KeySpace(project)
}
