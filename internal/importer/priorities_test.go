package importer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// parseLevels reads a file and returns "level=priority" for each level listed
// ("?" while not recognised).
func parseLevels(t *testing.T, data string, opts Options) (*Parsed, string) {
	t.Helper()
	if err := opts.Normalize(); err != nil {
		t.Fatal(err)
	}
	opts.tempDir = t.TempDir()
	p, err := Parse([]byte(data), opts)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range p.Priorities {
		v := "?"
		if l.Priority != nil {
			v = fmt.Sprint(*l.Priority)
		}
		out = append(out, l.Level+"="+v)
	}
	return p, strings.Join(out, " ")
}

const linearHeader = "ID,Team,Title,Status,Priority,UUID\n"

func TestPriorityLevelsOfEachFormat(t *testing.T) {
	ics := func(n int) string {
		return fmt.Sprintf("BEGIN:VTODO\r\nUID:u%d\r\nSUMMARY:T%d\r\nPRIORITY:%d\r\nEND:VTODO\r\n", n, n, n)
	}
	for name, c := range map[string]struct{ data, want string }{
		"linear": {linearHeader + "E-1,E,a,Todo,Low,1\nE-2,E,b,Todo,Urgent,2\nE-3,E,c,Todo,High,3\nE-4,E,d,Todo,Medium,4\nE-5,E,e,Todo,No priority,5\n",
			"Urgent=1 High=2 Medium=3 Low=4"},
		"csv":     {"title,priority\na,High\nb,high\nc,Blocker\nd,4\ne,\nf,2\n", "High=1 2=2 Blocker=?"},
		"generic": {`[{"title":"a","priority":"Major"},{"title":"b","priority":3}]`, "3=3 Major=?"},
		"lists":   {`{"lists":[{"id":"l","title":"L","tasks":[{"id":"1","title":"a","starred":true}]}]}`, "Starred=1"},
		"items": {`{"projects":[],"items":[{"id":"1","content":"a","priority":4},{"id":"2","content":"b","priority":1},{"id":"3","content":"c","priority":2}]}`,
			"p1=1 p3=3"},
		"microsoft": {`[{"displayName":"Tasks","wellknownListName":"defaultList","tasks":[{"id":"1","title":"a","importance":"high"},{"id":"2","title":"b","importance":"normal"},{"id":"3","title":"c","importance":"low"}]}]`,
			"High=1 Low=4"},
		"apple": {`[{"identifier":"1","title":"a","isCompleted":false,"priority":1},{"identifier":"2","title":"b","isCompleted":false,"priority":0},{"identifier":"3","title":"c","isCompleted":false,"priority":9}]`,
			"High=1 Low=3"},
		"ics": {"BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + ics(0) + ics(9) + ics(4) + ics(1) + "END:VCALENDAR\r\n", "1=1 4=2 9=3"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, got := parseLevels(t, c.data, Options{}); got != c.want {
				t.Errorf("levels = %q, want %q", got, c.want)
			}
		})
	}
}

// The fixtures of real exports name the levels as the app shows them.
func TestPriorityLevelsOfFixtures(t *testing.T) {
	names := map[string]string{"ticktick-csv": "High Medium Low", "vikunja-export": "DO NOW Urgent High Medium Low", "tududi-db": "High Medium Low",
		"todoist-backup": "p1 p2 p3", "omnifocus-csv": "Flagged", "anydo-json": "High Urgent", "asana-csv": "High Medium Low"}
	for dir, allowed := range names {
		found := 0
		files, _ := filepath.Glob(filepath.Join("testdata", dir, "*"))
		for _, f := range files {
			if strings.HasSuffix(f, ".golden.json") || strings.HasSuffix(f, ".md") {
				continue
			}
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			p, got := parseLevels(t, string(data), Options{})
			for _, l := range p.Priorities {
				found++
				if !strings.Contains(allowed, l.Level) || (l.Priority == nil) != (dir == "anydo-json" && l.Level == "Urgent") {
					t.Errorf("%s: levels %q, want only %q", f, got, allowed)
				}
			}
		}
		if found == 0 {
			t.Errorf("%s: no fixture has a priority level", dir)
		}
	}
}

func TestPriorityChoices(t *testing.T) {
	data := linearHeader + "E-1,E,a,Todo,High,1\nE-2,E,b,Todo,Low,2\nE-3,E,c,Todo,Odd,3\nE-4,E,d,Todo,No priority,4\n"
	p, got := parseLevels(t, data, Options{Priorities: map[string]int{" high ": 1, "Low": 3}})
	if got != "High=1 Low=3 Odd=?" {
		t.Errorf("levels = %q", got)
	}
	byTitle := map[string]Row{}
	for _, r := range p.Rows {
		byTitle[r.Title] = r
	}
	if byTitle["a"].Priority != 1 || byTitle["b"].Priority != 3 || byTitle["d"].Priority != 0 {
		t.Errorf("priorities = %d %d %d", byTitle["a"].Priority, byTitle["b"].Priority, byTitle["d"].Priority)
	}
	if w := byTitle["c"].Warnings; len(w) != 1 || !strings.Contains(w[0], `"Odd" not recognised`) {
		t.Errorf("warnings = %q", w)
	}
	p, _ = parseLevels(t, data, Options{Priorities: map[string]int{"Odd": 2}})
	for _, r := range p.Rows {
		if r.Title == "c" && (r.Priority != 2 || len(r.Warnings) != 0) {
			t.Errorf("chosen level: priority %d, warnings %q", r.Priority, r.Warnings)
		}
	}
}

// An unreadable CSV priority is an error row until the user maps it, and the
// mapping does not change the row's identity.
func TestPriorityChoiceClearsRowError(t *testing.T) {
	data := "title,priority\na,Blocker\n"
	before, _ := parseLevels(t, data, Options{})
	after, _ := parseLevels(t, data, Options{Priorities: map[string]int{"Blocker": 1}})
	if !strings.Contains(before.Rows[0].Err, `invalid priority "Blocker"`) {
		t.Errorf("before: %q", before.Rows[0].Err)
	}
	if r := after.Rows[0]; r.Err != "" || r.Priority != 1 || r.SourceID != before.Rows[0].SourceID {
		t.Errorf("after: %+v", r)
	}
}

func TestPriorityChoiceRefused(t *testing.T) {
	for want, chosen := range map[string]map[string]int{
		`"High" must be 1 to 4`: {"High": 5},
		"is given twice":        {"High": 1, "high": 2},
	} {
		o := Options{Priorities: chosen}
		var oe *OptionError
		if err := o.Normalize(); !errors.As(err, &oe) || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v", chosen, err)
		}
	}
	o := Options{Priorities: map[string]int{"Nope": 1}}
	var oe *OptionError
	if _, err := Parse([]byte("title,priority\na,High\n"), o); !errors.As(err, &oe) || !strings.Contains(err.Error(), `no priority "Nope"`) {
		t.Errorf("unknown level: %v", err)
	}
}

// A free-text column lists at most maxPriorityLevels, recognised levels first.
func TestPriorityLevelsBounded(t *testing.T) {
	var b strings.Builder
	b.WriteString("title,priority\n")
	for i := range 50 {
		fmt.Fprintf(&b, "t%d,word %d\n", i, i)
	}
	b.WriteString("x," + strings.Repeat("long", 40) + "\nlast,High\n")
	p, got := parseLevels(t, b.String(), Options{})
	if len(p.Priorities) != maxPriorityLevels || !strings.HasPrefix(got, "High=1 word 0=?") {
		t.Errorf("%d levels: %s", len(p.Priorities), got)
	}
}
