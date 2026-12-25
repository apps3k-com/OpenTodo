package sync

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// OpenSpec change legacy-ids.

// wantRef checks what a name opens for the user; several are the ids of an
// ambiguous one.
func (b *keyBench) wantRef(user, ref, want string, several ...string) {
	b.t.Helper()
	got, err := b.ResolveTaskRef(context.Background(), user, ref, nil)
	if amb, ok := err.(*AmbiguousIDError); ok != (len(several) > 0) || ok && !slices.Equal(amb.Tasks, several) || !ok && err != nil || got != want {
		b.t.Fatalf("%s opens %q (%v), want %q %q", ref, got, err, want, several)
	}
}

func (b *keyBench) legacy(user, id, project, legacy string) {
	b.t.Helper()
	ops := append(b.taskOps(id, project), b.set("task", id, "legacy_id", `"`+legacy+`"`))
	if res := b.apply(user, ops...); len(res.Rejected) > 0 {
		b.t.Fatalf("task %s: %+v", id, res.Rejected)
	}
}

func TestLegacyID(t *testing.T) {
	b := newKeyBench(t)
	b.project("ana", "p", "OT")
	b.legacy("ana", "t1", "p", "WEB-4711")
	b.legacy("ana", "t2", "p", "12")
	b.wantKey("ana", "t1", "OT-1")
	for _, ref := range []string{"WEB-4711", "web-4711", "OT-1"} {
		b.wantRef("ana", ref, "t1")
	}
	b.wantRef("ana", "t1", "")
	b.wantRef("ana", "WEB-4712", "")

	t.Run("written once", func(t *testing.T) {
		for _, v := range []string{`"WEB-2"`, `null`, `"web-4711"`} {
			if got := rejected(b.apply("ana", b.set("task", "t1", "legacy_id", v))); !slices.Equal(got, []string{ReasonLegacyIDSet}) {
				t.Fatalf("%s: %q", v, got)
			}
		}
		if got := rejected(b.apply("ana", b.set("task", "t1", "legacy_id", `"WEB-4711"`))); len(got) != 0 {
			t.Fatalf("the same value: %q", got)
		}
		// Two values for one task in one batch: the first stays.
		ops := append(b.taskOps("t3", "p"), b.set("task", "t3", "legacy_id", `"A"`), b.set("task", "t3", "legacy_id", `"B"`))
		if got := rejected(b.apply("ana", ops...)); !slices.Equal(got, []string{ReasonLegacyIDSet}) {
			t.Fatalf("a second value: %q", got)
		}
		b.wantRef("ana", "A", "t3")
		// An earlier write that arrives later does not win either.
		late := op("late", "task", "t3", "legacy_id", `"C"`, 1, "other")
		if got := rejected(b.apply("ana", late)); !slices.Equal(got, []string{ReasonLegacyIDSet}) {
			t.Fatalf("a late value: %q", got)
		}
	})

	t.Run("several tasks", func(t *testing.T) {
		b.legacy("ana", "t4", "p", "12")
		b.wantRef("ana", "12", "", "t2", "t4")
		b.apply("ana", b.set("task", "t4", "deleted_at", "9"))
		b.wantRef("ana", "12", "t2")
		b.apply("ana", b.set("task", "t2", "deleted_at", "9"))
		b.wantRef("ana", "12", "", "t2", "t4")
	})

	t.Run("names that mean something else", func(t *testing.T) {
		// The key wins, also when the task with the legacy ID came first.
		b.legacy("ana", "t5", "p", "OT-1")
		b.wantRef("ana", "OT-1", "t1")
		// A task's own id wins.
		b.legacy("ana", "t6", "p", "t1")
		b.wantRef("ana", "t1", "")
		b.wantRef("ana", "T1", "t6")
	})

	t.Run("other people", func(t *testing.T) {
		b.wantRef("ben", "WEB-4711", "")
		b.project("ben", "q", "")
		b.legacy("ben", "b1", "q", "WEB-4711")
		b.wantRef("ben", "WEB-4711", "b1")
		b.wantRef("ana", "WEB-4711", "t1")
		b.share("ana", "p", "ben", "viewer")
		b.wantRef("ben", "WEB-4711", "", "b1", "t1")
		if got := rejected(b.apply("ben", b.set("task", "t1", "legacy_id", `"X"`))); len(got) != 1 {
			t.Fatalf("a viewer's write: %q", got)
		}
	})
}

func TestLegacyIDValues(t *testing.T) {
	for _, s := range []string{"1", "WEB-4711", "#12", "AAMkAGI2TG93AAA=", "proj/12", "Ä-1", strings.Repeat("x", MaxLegacyID)} {
		if !ValidLegacyID(s) {
			t.Errorf("%q is refused", s)
		}
	}
	for _, s := range []string{"", " ", "A B", "a\u00a0b", "a\nb", "a\x00", "a\u200bb", "a\u202eb", `"`, `\`, "<b>", "a&b", "\xff", strings.Repeat("x", MaxLegacyID+1)} {
		if ValidLegacyID(s) {
			t.Errorf("%q is taken", s)
		}
	}
	b := newKeyBench(t)
	b.project("ana", "p", "")
	for i, v := range []string{`""`, `7`, `"a b"`, `["a"]`} {
		id := fmt.Sprint("t", i)
		if _, err := b.Apply(context.Background(), "ana", append(b.taskOps(id, "p"), b.set("task", id, "legacy_id", v))); err == nil {
			t.Errorf("%s is taken", v)
		}
	}
	// JSON may escape any character.
	b.apply("ana", append(b.taskOps("u", "p"), b.set("task", "u", "legacy_id", `"\u00c4\u002d1"`))...)
	b.wantRef("ana", "Ä-1", "u")
}
