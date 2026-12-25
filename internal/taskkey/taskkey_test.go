package taskkey

import (
	_ "embed"
	"encoding/json"
	"testing"
)

//go:embed taskkey.vectors.json
var vectorsJSON []byte

func TestVectors(t *testing.T) {
	var v struct {
		Prefixes []struct {
			In string
			OK bool
		}
		Keys []struct {
			In, Prefix string
			Number     int64
		}
		Entries []struct {
			In, Project string
			Number      int64
		}
	}
	if err := json.Unmarshal(vectorsJSON, &v); err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Prefixes {
		if got := ValidPrefix(c.In); got != c.OK {
			t.Errorf("ValidPrefix(%q) = %v", c.In, got)
		}
	}
	for _, c := range v.Keys {
		p, n, ok := Parse(c.In)
		if p != c.Prefix || n != c.Number || ok != (c.Number > 0) {
			t.Errorf("Parse(%q) = %q, %d, %v", c.In, p, n, ok)
		}
	}
	for _, c := range v.Entries {
		e, ok := ParseEntry(c.In)
		if e.Project != c.Project || e.Number != c.Number || ok != (c.Number > 0) {
			t.Errorf("ParseEntry(%q) = %+v, %v", c.In, e, ok)
		}
		if ok && e.String() != c.In {
			t.Errorf("String() = %q, want %q", e.String(), c.In)
		}
	}
}
