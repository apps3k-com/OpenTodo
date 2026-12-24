package cli

import (
	"strings"
	"testing"
)

// TestTaskKeys (OpenSpec task-keys, "Task keys in the CLI"): a project takes a
// key, the output names its tasks by it, and every command that takes a task
// takes the key, in any case and also the one from before a move.
func TestTaskKeys(t *testing.T) {
	h := newHarness(t)
	h.login()
	if out := h.mustRun("project", "list"); strings.Contains(out, "KEY") {
		t.Fatalf("a KEY column without keys: %s", out)
	}
	h.mustRun("project", "add", "App", "--key", "ot")
	h.mustRun("project", "add", "Web")
	h.mustRun("project", "edit", "Web", "--key", "WEB")
	if out := h.mustRun("project", "list"); !strings.Contains(out, "KEY") || !strings.Contains(out, "WEB") {
		t.Fatalf("project list: %s", out)
	}
	if code, _, _ := h.run("project", "add", "Hub", "--key", "GH"); code != ExitUsage {
		t.Fatalf("--key GH: %d", code)
	}
	if code, _, stderr := h.run("project", "add", "Other", "--key", "OT"); code == 0 || !strings.Contains(stderr, "another project") {
		t.Fatalf("a taken key: %d %s", code, stderr)
	}

	h.mustRun("add", "Fix sync", "--project", "App")
	h.mustRun("add", "Write docs", "--project", "App")
	if out := h.mustRun("list", "--project", "App"); !strings.Contains(out, "OT-1") || !strings.Contains(out, "OT-2") {
		t.Fatalf("list: %s", out)
	}
	if out := h.mustRun("task", "show", "ot-1"); !strings.HasPrefix(out, "OT-1  Fix sync") {
		t.Fatalf("show: %s", out)
	}
	h.mustRun("edit", "OT-1", "--project", "Web")
	if out := h.mustRun("task", "show", "OT-1"); !strings.HasPrefix(out, "WEB-1  Fix sync") {
		t.Fatalf("show by the old key: %s", out)
	}
	if out := h.mustRun("done", "WEB-1", "OT-2"); !strings.Contains(out, "WEB-1") || !strings.Contains(out, "OT-2") {
		t.Fatalf("done: %s", out)
	}
	if code, _, stderr := h.run("done", "OT-9"); code != ExitUsage || !strings.Contains(stderr, "OT-9") {
		t.Fatalf("an unknown key: %d %s", code, stderr)
	}
	h.mustRun("project", "edit", "Web", "--key", "none")
	if out := h.mustRun("task", "show", "OT-1"); strings.HasPrefix(out, "WEB-1") {
		t.Fatalf("a removed key shows: %s", out)
	}
}
