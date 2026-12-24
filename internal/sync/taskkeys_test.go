package sync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
)

// keyBench is a server with the accounts ana and ben and a clock for ops.
type keyBench struct {
	*Service
	t  testing.TB
	ts int64
}

func newKeyBench(t testing.TB) *keyBench {
	t.Helper()
	b := &keyBench{Service: newTestService(t), t: t, ts: 1000}
	for _, u := range []string{"ana", "ben"} {
		if _, err := b.db.Exec(`INSERT INTO users(id,email,name,password_hash,created_at) VALUES(?,?,?,'h',1)`, u, u+"@x.y", u); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

// set is one op as a device sends it, later than every one before.
func (b *keyBench) set(entity, id, field, value string) Op {
	b.ts++
	return op(fmt.Sprintf("op%d", b.ts), entity, id, field, value, b.ts, "dev")
}

func (b *keyBench) apply(user string, ops ...Op) ApplyResult {
	b.t.Helper()
	res, err := b.Apply(context.Background(), user, ops)
	if err != nil {
		b.t.Fatal(err)
	}
	return res
}

func (b *keyBench) project(user, id, key string) {
	b.t.Helper()
	ops := []Op{b.set("project", id, "name", `"P"`), b.set("project", id, "created_at", "1")}
	if key != "" {
		ops = append(ops, b.set("project", id, "key_prefix", `"`+key+`"`))
	}
	if res := b.apply(user, ops...); len(res.Rejected) > 0 {
		b.t.Fatalf("project %s: %+v", id, res.Rejected)
	}
}

func (b *keyBench) taskOps(id, project string) []Op {
	return []Op{b.set("task", id, "title", `"T"`), b.set("task", id, "project_id", `"`+project+`"`), b.set("task", id, "created_at", fmt.Sprint(b.ts))}
}

// keys are a task's key and earlier keys as user reads them.
func (b *keyBench) keys(user, id string) (string, []string) {
	b.t.Helper()
	ctx := context.Background()
	projects, err := b.KeyProjects(ctx, user)
	if err != nil {
		b.t.Fatal(err)
	}
	e, err := b.Get(ctx, user, "task", id)
	if err != nil || e == nil {
		b.t.Fatalf("task %s: %v, %v", id, e, err)
	}
	return TaskKeys(e, projects)
}

func (b *keyBench) wantKey(user, id, want string, past ...string) {
	b.t.Helper()
	key, got := b.keys(user, id)
	if key != want || !slices.Equal(got, append([]string{}, past...)) {
		b.t.Fatalf("%s: key %q, past %q; want %q, %q", id, key, got, want, past)
	}
}

func (b *keyBench) wantOpens(user, key, want string) {
	b.t.Helper()
	got, err := b.ResolveTaskKey(context.Background(), user, key)
	if err != nil || got != want {
		b.t.Fatalf("%s opens %q (%v), want %q", key, got, err, want)
	}
}

func (b *keyBench) share(owner, project, member, role string) {
	b.t.Helper()
	if _, err := b.AddMember(context.Background(), owner, project, member, role); err != nil {
		b.t.Fatal(err)
	}
}

func rejected(res ApplyResult) []string {
	var out []string
	for _, r := range res.Rejected {
		out = append(out, r.Reason)
	}
	return out
}

func TestTaskNumbers(t *testing.T) {
	ctx := context.Background()
	t.Run("creation", func(t *testing.T) {
		b := newKeyBench(t)
		b.project("ana", "p", "OT")
		// Two tasks in one batch, a subtask, an occurrence record.
		ops := append(b.taskOps("t1", "p"), b.taskOps("t2", "p")...)
		sub := append(b.taskOps("t3", "p"), b.set("task", "t3", "parent_id", `"t1"`))
		record := append(b.taskOps("t4", "p"), b.set("task", "t4", "series_id", `"t1"`))
		b.apply("ana", slices.Concat(ops, record, sub)...)
		b.wantKey("ana", "t1", "OT-1")
		b.wantKey("ana", "t2", "OT-2")
		b.wantKey("ana", "t3", "OT-3")
		b.wantKey("ana", "t4", "")
		// An edit gives nothing new, and the creating device receives the number.
		res := b.apply("ana", b.set("task", "t1", "title", `"U"`))
		if res.Applied != 1 {
			t.Fatalf("applied %d", res.Applied)
		}
		pulled, _, _, err := b.Pull(ctx, "ana", 0, "dev", 0)
		if err != nil {
			t.Fatal(err)
		}
		got := 0
		for _, o := range pulled {
			if o.Field == "numbers" {
				got++
				if !IsServerDevice(o.Device) {
					t.Fatalf("numbers written by %s", o.Device)
				}
			}
		}
		if got != 3 {
			t.Fatalf("pulled %d numbers ops, want 3", got)
		}
	})
	t.Run("no key, no numbers", func(t *testing.T) {
		b := newKeyBench(t)
		b.project("ana", "p", "")
		b.apply("ana", b.taskOps("t1", "p")...)
		b.project("ana", "q", "QQ")
		b.apply("ana", b.set("task", "t1", "title", `"U"`))
		e, _ := b.Get(ctx, "ana", "task", "t1")
		if e["numbers"] != nil {
			t.Fatalf("numbers = %s", e["numbers"])
		}
	})
	t.Run("move and back", func(t *testing.T) {
		b := newKeyBench(t)
		b.project("ana", "p", "OT")
		b.project("ana", "q", "WEB")
		b.project("ana", "r", "")
		b.apply("ana", b.taskOps("t1", "p")...)
		b.apply("ana", b.set("task", "t1", "project_id", `"q"`))
		b.wantKey("ana", "t1", "WEB-1", "OT-1")
		b.apply("ana", b.set("task", "t1", "project_id", `"r"`))
		b.wantKey("ana", "t1", "", "WEB-1", "OT-1")
		b.apply("ana", b.set("task", "t1", "project_id", `"p"`))
		b.wantKey("ana", "t1", "OT-1", "WEB-1")
		b.wantOpens("ana", "web-1", "t1")
		b.wantOpens("ana", "ot-1", "t1")
		b.wantOpens("ben", "OT-1", "")
	})
	t.Run("trash and purge", func(t *testing.T) {
		b := newKeyBench(t)
		b.project("ana", "p", "")
		b.apply("ana", append(b.taskOps("t1", "p"), b.set("task", "t1", "deleted_at", "5"))...)
		b.apply("ana", b.taskOps("t2", "p")...)
		b.apply("ana", b.set("project", "p", "key_prefix", `"OT"`))
		b.wantKey("ana", "t2", "OT-1")
		b.apply("ana", b.set("task", "t1", "deleted_at", "null"))
		b.wantKey("ana", "t1", "OT-2")
		b.apply("ana", b.set("task", "t1", "deleted_at", "6"))
		if _, err := b.Purge(ctx, "ana", "task", []string{"t1"}); err != nil {
			t.Fatal(err)
		}
		b.apply("ana", b.taskOps("t3", "p")...)
		b.wantKey("ana", "t3", "OT-3")
		b.wantOpens("ana", "OT-2", "")
	})
}

func TestKeyBackfill(t *testing.T) {
	b := newKeyBench(t)
	b.project("ana", "p", "")
	var got []Change
	b.SetObserver(func(_ context.Context, c []Change) { got = append(got, c...) })
	for _, id := range []string{"c", "a", "b"} {
		b.apply("ana", b.taskOps(id, "p")...)
	}
	got = nil
	b.apply("ana", b.set("project", "p", "key_prefix", `"OT"`))
	b.wantKey("ana", "c", "OT-1")
	b.wantKey("ana", "a", "OT-2")
	b.wantKey("ana", "b", "OT-3")
	if len(got) != 1 || got[0].Entity != "project" || got[0].Origin != "dev" {
		t.Fatalf("numbering a project reported %+v", got)
	}
	// A cleared key hides them; setting one again continues the count.
	b.apply("ana", b.set("project", "p", "key_prefix", "null"))
	b.wantKey("ana", "c", "", "OT-1")
	b.apply("ana", b.taskOps("d", "p")...)
	b.apply("ana", b.set("project", "p", "key_prefix", `"OT"`))
	b.wantKey("ana", "c", "OT-1")
	b.wantKey("ana", "d", "OT-4")
}

func TestProjectKey(t *testing.T) {
	ctx := context.Background()
	b := newKeyBench(t)
	b.project("ana", "p", "OT")
	b.project("ben", "q", "WEB")
	b.apply("ana", b.taskOps("t1", "p")...)

	for value, reason := range map[string]string{`"OT"`: ReasonKeyTaken, `"GH"`: ReasonInvalid, `"ot"`: ReasonInvalid, `"O"`: ReasonInvalid} {
		res := b.apply("ben", b.set("project", "q", "key_prefix", value))
		if got := rejected(res); !slices.Equal(got, []string{reason}) {
			t.Fatalf("%s: %v, want %s", value, got, reason)
		}
		if len(res.Restore) != 1 || string(res.Restore[0].Value) != `"WEB"` {
			t.Fatalf("%s: restore %+v", value, res.Restore)
		}
	}

	// A changed key stays the project's and keeps opening its tasks.
	b.apply("ana", b.set("project", "p", "key_prefix", `"OPEN"`))
	b.wantKey("ana", "t1", "OPEN-1", "OT-1")
	b.wantOpens("ana", "OT-1", "t1")
	if got := rejected(b.apply("ben", b.set("project", "q", "key_prefix", `"OT"`))); !slices.Equal(got, []string{ReasonKeyTaken}) {
		t.Fatalf("past key: %v", got)
	}
	b.apply("ana", b.set("project", "p", "key_prefix", `"OT"`))
	b.wantKey("ana", "t1", "OT-1", "OPEN-1")

	// Roles: an admin may set it, an editor may not.
	b.share("ana", "p", "ben", RoleEditor)
	b.wantKey("ben", "t1", "OT-1", "OPEN-1")
	if got := rejected(b.apply("ben", b.set("project", "p", "key_prefix", `"NEW"`), b.set("project", "p", "past_prefixes", `[]`))); !slices.Equal(got, []string{ReasonForbidden, ReasonForbidden}) {
		t.Fatalf("editor: %v", got)
	}

	// In the Trash the key stays taken; purged, it is free.
	b.apply("ana", b.set("project", "p", "deleted_at", "9"))
	if got := rejected(b.apply("ben", b.set("project", "q", "key_prefix", `"OT"`))); !slices.Equal(got, []string{ReasonKeyTaken}) {
		t.Fatalf("trashed project: %v", got)
	}
	if _, err := b.Purge(ctx, "ana", "project", []string{"p"}); err != nil {
		t.Fatal(err)
	}
	if got := rejected(b.apply("ben", b.set("project", "q", "key_prefix", `"OT"`))); got != nil {
		t.Fatalf("purged project: %v", got)
	}

	// So is every key of a deleted account.
	tx, err := b.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.DeleteAccountData(ctx, tx, "ben"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	b.project("ana", "r", "OT")
	var rows int
	if err := b.db.QueryRow(`SELECT (SELECT COUNT(*) FROM project_prefixes WHERE project_id != 'r') + (SELECT COUNT(*) FROM task_numbers)`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("%d rows left, %v", rows, err)
	}
}

func TestNumberClaims(t *testing.T) {
	b := newKeyBench(t)
	b.project("ana", "p", "OT")
	b.apply("ana", b.taskOps("t1", "p")...)
	// A device sends its data again after a restore: t9 was OT-7 there.
	b.apply("ana", append(b.taskOps("t9", "p"), b.set("task", "t9", "numbers", `["p:7"]`))...)
	b.wantKey("ana", "t9", "OT-7")
	b.apply("ana", b.taskOps("t2", "p")...)
	b.wantKey("ana", "t2", "OT-8")
	// Taken, far away and malformed entries are dropped and the device adopts the server's list.
	res := b.apply("ana", b.set("task", "t2", "numbers", `["p:1","p:100000001","p:x","p:8"]`))
	if len(res.Restore) != 1 || string(res.Restore[0].Value) != `["p:8"]` {
		t.Fatalf("restore = %+v", res.Restore)
	}
	b.wantKey("ana", "t2", "OT-8")
	// An emptied list comes back too.
	b.apply("ana", b.set("task", "t2", "numbers", `[]`))
	b.wantKey("ana", "t2", "OT-8")
	// Nobody claims a number in a project they cannot write.
	b.project("ben", "q", "BB")
	b.apply("ben", append(b.taskOps("t5", "q"), b.set("task", "t5", "numbers", `["p:50"]`))...)
	b.wantOpens("ben", "OT-50", "")
	b.wantKey("ben", "t5", "BB-1")
	// Earlier keys come back when free.
	res = b.apply("ana", b.set("project", "p", "past_prefixes", `["OLD","BB"]`))
	if len(res.Restore) != 1 || string(res.Restore[0].Value) != `["OLD"]` {
		t.Fatalf("restore = %+v", res.Restore)
	}
	b.wantOpens("ana", "OLD-7", "t9")
}

// A project numbered elsewhere starts at another number, and its owner brings
// the old ones over (design D3, D6, D12).
func TestKeyStart(t *testing.T) {
	b := newKeyBench(t)
	b.project("ana", "p", "")
	b.apply("ana", append(b.taskOps("t1", "p"), b.taskOps("t2", "p")...)...)
	b.apply("ana", b.set("project", "p", "key_prefix", `"OT"`), b.set("project", "p", "key_start", `1235`))
	b.wantKey("ana", "t1", "OT-1235")
	b.wantKey("ana", "t2", "OT-1236")
	// Raised, it is the next number; lowered or cleared, numbering goes on.
	b.apply("ana", b.set("project", "p", "key_start", `2000`))
	b.apply("ana", b.taskOps("t3", "p")...)
	b.wantKey("ana", "t3", "OT-2000")
	b.apply("ana", b.set("project", "p", "key_start", `5`))
	b.apply("ana", b.taskOps("t4", "p")...)
	b.wantKey("ana", "t4", "OT-2001")
	b.apply("ana", b.set("project", "p", "key_start", `null`))
	b.apply("ana", b.taskOps("t5", "p")...)
	b.wantKey("ana", "t5", "OT-2002")

	// A strict write gets the number it names, or nothing is written.
	name := func(id, entry string) error {
		_, err := b.ApplyStrict(context.Background(), "ana", append(b.taskOps(id, "p"), b.set("task", id, "numbers", entry)))
		return err
	}
	if err := name("t6", `["p:7"]`); err != nil {
		t.Fatal(err)
	}
	b.wantKey("ana", "t6", "OT-7")
	var rej *RejectedError
	for _, entry := range []string{`["p:7"]`, `["p:100000001"]`} {
		if err := name("t7", entry); !errors.As(err, &rej) || rej.Reason != ReasonKeyTaken {
			t.Fatalf("%s: %v", entry, err)
		}
	}
	if e, _ := b.Get(context.Background(), "ana", "task", "t7"); e != nil {
		t.Fatalf("a refused task exists: %v", e)
	}

	// Editors reach 10,000 above the count or the start, and do not set it.
	b.project("ana", "s", "WEB")
	b.apply("ana", b.set("project", "s", "key_start", `500`))
	b.share("ana", "s", "ben", RoleEditor)
	if got := rejected(b.apply("ben", b.set("project", "s", "key_start", `900`))); !slices.Equal(got, []string{ReasonForbidden}) {
		t.Fatalf("an editor's start number: %v", got)
	}
	b.apply("ben", append(b.taskOps("w1", "s"), b.set("task", "w1", "numbers", `["s:10499"]`))...)
	b.wantKey("ben", "w1", "WEB-10499")
	b.apply("ben", append(b.taskOps("w2", "s"), b.set("task", "w2", "numbers", `["s:10600"]`))...)
	b.wantKey("ben", "w2", "WEB-10500")

	space, err := b.KeySpace(context.Background(), "ben", "s")
	if err != nil || space.SetsKey || space.Ceiling != 10499 || space.Held[10499].Task != "w1" {
		t.Fatalf("key space = %+v, %v", space, err)
	}
}

func TestCopiedFrom(t *testing.T) {
	b := newKeyBench(t)
	b.project("ana", "p", "OT")
	b.project("ana", "s", "WEB")
	b.share("ana", "s", "ben", RoleEditor)
	b.apply("ana", b.taskOps("t1", "p")...)
	copyOps := func(id, from, project string) []Op {
		return append(b.taskOps(id, project), b.set("task", id, "copied_from", `"`+from+`"`), b.set("task", from, "deleted_at", "7"))
	}
	b.apply("ana", copyOps("t2", "t1", "s")...)
	b.wantKey("ana", "t2", "WEB-1", "OT-1")
	b.wantOpens("ana", "OT-1", "t2")
	// ben sees the task, not the project it came from.
	b.wantKey("ben", "t2", "WEB-1")
	b.wantOpens("ben", "OT-1", "t2")

	// Moved back, it is OT-1 again.
	b.apply("ana", copyOps("t3", "t2", "p")...)
	b.wantKey("ana", "t3", "OT-1", "WEB-1")
	b.wantOpens("ana", "WEB-1", "t3")

	// The original restored beside it: it keeps the number, the copy gets one.
	b.apply("ana", b.set("task", "t1", "deleted_at", "null"))
	b.wantKey("ana", "t1", "OT-1")
	b.wantKey("ana", "t3", "OT-2", "WEB-1", "OT-1")
	b.wantOpens("ana", "OT-1", "t1")

	// A task ben cannot see gives him nothing.
	b.project("ben", "q", "BB")
	b.apply("ben", append(b.taskOps("t4", "q"), b.set("task", "t4", "copied_from", `"t1"`))...)
	b.wantKey("ben", "t4", "BB-1")
	b.wantOpens("ben", "OT-1", "t2") // still in ben's Trash view of s
}

// One account cannot use up numbers, keys or traffic, nor name a task like a key (design D6, D7).
func TestKeyAbuse(t *testing.T) {
	b := newKeyBench(t)
	b.project("ana", "p", "OT")
	b.apply("ana", b.taskOps("t1", "p")...)
	b.share("ana", "p", "ben", RoleEditor)

	// A task named like a key is refused, so what is meant for OT-1 reaches OT-1.
	if got := rejected(b.apply("ana", b.taskOps("ot-1", "p")...)); !slices.Contains(got, ReasonInvalid) || len(got) != 3 {
		t.Fatalf("a task with the id ot-1: %v", got)
	}
	b.wantOpens("ana", "OT-1", "t1")

	// Claims do not climb in steps, in one list or over many batches.
	b.apply("ben", b.set("task", "t1", "numbers", `["p:10000","p:20000","p:30000"]`))
	for n := 20_000; n <= 60_000; n += 10_000 {
		b.apply("ben", b.set("task", "t1", "numbers", fmt.Sprintf(`["p:%d"]`, n)))
	}
	b.apply("ana", b.taskOps("t2", "p")...)
	b.wantKey("ana", "t2", "OT-10001")

	// A task holds and hands on at most maxHeldNumbers.
	list := make([]string, 3000)
	for i := range list {
		list[i] = fmt.Sprintf("p:%d", i+2)
	}
	b.apply("ana", b.set("task", "t1", "numbers", string(JSONOf(list))))
	b.project("ana", "q", "QQ")
	b.apply("ana", append(b.taskOps("t3", "q"), b.set("task", "t3", "copied_from", `"t1"`))...)
	for id, most := range map[string]int{"t1": maxHeldNumbers, "t3": maxHeldNumbers + 1} {
		e, _ := b.Get(context.Background(), "ana", "task", id)
		if n := len(stringList(e["numbers"])); n != most {
			t.Fatalf("%s holds %d numbers, want %d", id, n, most)
		}
	}

	// A project holds at most maxHeldPrefixes keys, and may take one of them back.
	many := make([]string, 60)
	for i := range many {
		many[i] = fmt.Sprintf("K%d", i)
	}
	b.apply("ana", b.set("project", "p", "past_prefixes", string(JSONOf(many))))
	var held int
	if err := b.db.QueryRow(`SELECT COUNT(*) FROM project_prefixes WHERE project_id = 'p'`).Scan(&held); err != nil || held != maxHeldPrefixes {
		t.Fatalf("%d keys (%v), want %d", held, err, maxHeldPrefixes)
	}
	if got := rejected(b.apply("ana", b.set("project", "p", "key_prefix", `"ONEMORE"`))); !slices.Equal(got, []string{ReasonInvalid}) {
		t.Fatalf("one key more: %v", got)
	}
	if got := rejected(b.apply("ana", b.set("project", "p", "key_prefix", `"K1"`))); len(got) > 0 {
		t.Fatalf("an own key back: %v", got)
	}
}

// BenchmarkKeyBackfill sets a key on a project with 10,000 tasks (design D3).
func BenchmarkKeyBackfill(b *testing.B) {
	for b.Loop() {
		b.StopTimer()
		k := newKeyBench(b)
		k.project("ana", "p", "")
		var ops []Op
		for i := range 10_000 {
			ops = append(ops, k.taskOps(fmt.Sprintf("t%05d", i), "p")...)
		}
		for chunk := range slices.Chunk(ops, 900) {
			k.apply("ana", chunk...)
		}
		key := k.set("project", "p", "key_prefix", `"OT"`)
		b.StartTimer()
		k.apply("ana", key)
	}
}
