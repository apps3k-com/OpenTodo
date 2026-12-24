package importer

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// How a file's priority levels become OpenTodo's (OpenSpec change
// import-priority-mapping). A profile reports each level by the name the source
// app shows with the level it proposes; the preview lists the levels the file
// uses and Options.Priorities replaces a proposal.

const (
	// maxPriorityLevels bounds the levels a preview lists: a Notion or CSV
	// column of free text is no priority scale.
	maxPriorityLevels = 20
	// maxPriorityLevelLen bounds the name of a listed level, in characters.
	maxPriorityLevelLen = 60
)

// PriorityLevel is one priority level a file uses and the priority its tasks
// get: 1 to 4, or nil while the level is not recognised.
type PriorityLevel struct {
	Level    string `json:"level"`
	Priority *int   `json:"priority"`
}

// sourcePriority is a row's priority as its file gives it. Exactly one of
// proposal and problem is set.
type sourcePriority struct {
	level    string
	proposal int
	// problem says that the level was not recognised: a warning, or the row's
	// error when invalid is set.
	problem string
	invalid bool
	// at is where the warning belongs among the row's warnings.
	at int
}

// level sets the priority a profile proposes for the source app's level. A
// level that means "no priority" there is not reported: use Priority alone.
func (r *Row) level(name string, proposal int) {
	r.Priority = proposal
	r.source = sourcePriority{level: name, proposal: proposal}
}

// unknownLevel reports a level the profile does not recognise; unless the user
// chooses a priority for it, the row gets the warning.
func (r *Row) unknownLevel(name, format string, args ...any) {
	r.source = sourcePriority{level: name, problem: fmt.Sprintf(format, args...), at: len(r.Warnings)}
}

// invalidLevel is unknownLevel for a format whose unreadable priority makes the
// row an error (CSV and generic JSON).
func (r *Row) invalidLevel(name string, err error) {
	r.source = sourcePriority{level: name, problem: err.Error(), invalid: true}
}

func levelKey(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// validatePriorities checks the user's choices before the file is read.
func validatePriorities(chosen map[string]int) error {
	seen := map[string]bool{}
	for level, priority := range chosen {
		if priority < 1 || priority > 4 {
			return &OptionError{fmt.Sprintf("priorities: %q must be 1 to 4", level)}
		}
		if key := levelKey(level); seen[key] {
			return &OptionError{fmt.Sprintf("priorities: %q is given twice", level)}
		} else {
			seen[key] = true
		}
	}
	return nil
}

// mapPriorities applies the user's choices to every row and lists the file's
// levels, highest proposal first and unrecognised ones last. Levels are matched
// ignoring case. A choice for a level the file does not use is refused.
func (p *Parsed) mapPriorities(chosen map[string]int) error {
	choice := make(map[string]int, len(chosen))
	for name, priority := range chosen {
		choice[levelKey(name)] = priority
	}
	type listed struct {
		PriorityLevel
		order int
	}
	levels := map[string]listed{}
	for i := range p.Rows {
		r := &p.Rows[i]
		s := r.source
		if s.level == "" {
			continue
		}
		key := levelKey(s.level)
		priority, ok := choice[key]
		switch {
		case ok:
			r.Priority = priority
		case s.invalid:
			r.fail("%s", s.problem)
		case s.problem != "":
			r.Warnings = slices.Insert(r.Warnings, s.at, s.problem)
		default:
			priority, ok = s.proposal, true
		}
		if _, seen := levels[key]; seen {
			continue
		}
		l := listed{PriorityLevel{Level: strings.TrimSpace(s.level)}, s.proposal}
		if l.order == 0 {
			l.order = 5
		}
		if ok {
			l.Priority = &priority
		}
		levels[key] = l
		if utf8.RuneCountInString(l.Level) <= maxPriorityLevelLen {
			p.Priorities = append(p.Priorities, l.PriorityLevel)
		}
	}
	for name := range chosen {
		if _, ok := levels[levelKey(name)]; !ok {
			return &OptionError{fmt.Sprintf("priorities: the file has no priority %q", name)}
		}
	}
	// By the proposal, not the choice, so a level keeps its place when changed.
	slices.SortStableFunc(p.Priorities, func(a, b PriorityLevel) int {
		return cmp.Compare(levels[levelKey(a.Level)].order, levels[levelKey(b.Level)].order)
	})
	p.Priorities = p.Priorities[:min(len(p.Priorities), maxPriorityLevels)]
	return nil
}
