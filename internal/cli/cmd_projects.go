package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"

	"github.com/OpenTodoApp/opentodo/internal/flow"
	"github.com/OpenTodoApp/opentodo/internal/taskkey"
)

// palette matches the colours the web app offers for new projects.
var palette = []string{"#ef4444", "#f97316", "#eab308", "#22c55e", "#14b8a6", "#3b82f6", "#8b5cf6", "#ec4899"}

func defaultColor(name string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(name)))
	return palette[int(h.Sum32()%uint32(len(palette)))]
}

func cmdProject(a *App, ctx context.Context, g *globalFlags, args []string) error {
	if len(args) == 0 {
		return usageErr("usage: ot project list|add|rename|edit|move|archive|rm ...")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list", "ls":
		return projectList(a, ctx, g, rest)
	case "add", "create":
		return projectAdd(a, ctx, g, rest)
	case "rename":
		return projectRename(a, ctx, g, rest)
	case "move":
		return projectMove(a, ctx, g, rest)
	case "edit":
		return projectEdit(a, ctx, g, rest)
	case "archive":
		return projectArchive(a, ctx, g, rest)
	case "rm", "delete":
		return projectRm(a, ctx, g, rest)
	}
	return usageErr("unknown project command %q (expected list, add, rename, edit, move, archive or rm)", sub)
}

func projectList(a *App, ctx context.Context, g *globalFlags, args []string) error {
	fs := a.flagSet("project list", g)
	all := fs.Bool("all", false, "include archived projects")
	if _, err := a.parse(g, fs, "project list", args); err != nil {
		return a.helpOr("project", err)
	}
	c, t, err := a.connect(g)
	if err != nil {
		return err
	}
	projects, err := c.projects(ctx)
	if err != nil {
		return err
	}
	// Every workspace's projects with a WORKSPACE column; a chosen workspace narrows the list.
	list, err := c.workspaces(ctx)
	if err != nil {
		return err
	}
	s, err := resolveWorkspace(list, a.workspaceChoice(g, t))
	if err != nil {
		return err
	}
	byID := make(map[string]project, len(projects))
	for _, p := range projects {
		byID[p.ID] = p
	}
	names := map[string]string{}
	for _, w := range list {
		names[w.ID] = w.Name
	}
	narrow := a.workspaceChoice(g, t) != ""
	shown := make([]project, 0, len(projects))
	for _, p := range projects {
		if p.DeletedAt != nil || (p.Archived && !*all) || (narrow && s.project(byID, p.ID) != s.id) {
			continue
		}
		shown = append(shown, p)
	}
	if g.json {
		raws := make([]json.RawMessage, 0, len(shown))
		for _, p := range shown {
			raws = append(raws, p.Raw)
		}
		return a.printRawList(raws)
	}
	if len(shown) == 0 {
		fmt.Fprintln(a.Stdout, "No projects.")
		return nil
	}
	// The keys as a column, only when a listed project has one (task-keys).
	showKey := slices.ContainsFunc(shown, func(p project) bool { return p.KeyPrefix != "" })
	headers := []string{"ID"}
	if showKey {
		headers = append(headers, "KEY")
	}
	tbl := newTable(append(headers, "NAME", "WORKSPACE", "COLOR", "FLOW", "STATUS")...)
	for _, p := range shown {
		status := ""
		if p.Archived {
			status = "archived"
		} else if p.Status == "maintenance" {
			// A project deliberately on low burn (project-review-cadence).
			status = "maintenance"
		}
		cells := []cell{{text: shortID(p.ID), style: styleCyan}}
		if showKey {
			cells = append(cells, plain(p.KeyPrefix))
		}
		tbl.add(append(cells, plain(p.Name), plain(names[s.project(byID, p.ID)]), plain(p.Color), plain(flow.ProjectFlow(p.FlowMode)), cell{text: status, style: styleDim})...)
	}
	tbl.render(a.Stdout, a.color())
	return nil
}

func projectAdd(a *App, ctx context.Context, g *globalFlags, args []string) error {
	fs := a.flagSet("project add", g)
	color := fs.String("color", "", "colour as #rrggbb")
	parent := fs.String("parent", "", "the parent project: name, id or unique id prefix")
	prefix := fs.String("key", "", projectKeyFlag(false).Description)
	key := fs.String("idempotency-key", "", "retry-safe create")
	pos, err := a.parse(g, fs, "project add", args)
	if err != nil {
		return a.helpOr("project", err)
	}
	name := strings.TrimSpace(strings.Join(pos, " "))
	if name == "" {
		return usageErr("usage: ot project add <name> [--color <css-colour>] [--parent <project>] [--key <KEY>]")
	}
	if visited(fs)["parent"] && (*parent == "" || isNone(*parent)) {
		return usageErr("--parent takes a project; a new project without it goes at the top level")
	}
	if *color == "" {
		*color = defaultColor(name)
	}
	headers, err := idempotencyHeaders(visited(fs)["idempotency-key"], *key)
	if err != nil {
		return err
	}
	c, t, err := a.connect(g)
	if err != nil {
		return err
	}
	body := map[string]any{"name": name, "color": *color, "archived": false}
	if visited(fs)["key"] {
		if body["key_prefix"], err = keyPrefix(*prefix, false); err != nil {
			return err
		}
	}
	if *parent != "" {
		// A sub-project follows its parent's workspace and carries none of its own.
		all, err := c.projects(ctx)
		if err != nil {
			return err
		}
		p, err := parentProject(all, *parent, "")
		if err != nil {
			return err
		}
		body["parent_id"] = p.ID
	} else if a.workspaceChoice(g, t) != "" {
		s, err := a.scope(ctx, c, g, t)
		if err != nil {
			return err
		}
		if id, ok := s.writeValue(); ok {
			body["workspace_id"] = id
		}
	}
	raw, _, err := c.do(ctx, "POST", "/projects", body, headers)
	if err != nil {
		return err
	}
	if g.json {
		return a.printJSON(json.RawMessage(raw))
	}
	var p project
	_ = json.Unmarshal(raw, &p)
	fmt.Fprintln(a.Stdout, p.ID)
	return nil
}

// keyPrefix reads --key: any case, and with edit none (null) removes it.
func keyPrefix(v string, edit bool) (any, error) {
	if edit && isNone(v) {
		return nil, nil
	}
	key := strings.ToUpper(strings.TrimSpace(v))
	if !taskkey.ValidPrefix(key) {
		return nil, usageErr("--key takes 2 to 10 letters A-Z and digits, a letter first, and not GH, which GitHub uses itself")
	}
	return key, nil
}

func projectPatch(a *App, ctx context.Context, g *globalFlags, ref string, patch map[string]any, verb string) error {
	return projectPatchWith(a, ctx, g, ref, verb, func([]project, *project) (map[string]any, error) { return patch, nil })
}

// projectPatchWith is projectPatch with the patch built from every project and
// the one ref names.
func projectPatchWith(a *App, ctx context.Context, g *globalFlags, ref, verb string, build func(all []project, p *project) (map[string]any, error)) error {
	c, _, err := a.connect(g)
	if err != nil {
		return err
	}
	projects, err := c.projects(ctx)
	if err != nil {
		return err
	}
	p, err := findProject(projects, ref)
	if err != nil {
		return err
	}
	a.target(ref, p.ID, p.Name, "")
	patch, err := build(projects, p)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := c.patchJSON(ctx, "/projects/"+p.ID, patch, &raw); err != nil {
		return err
	}
	if g.json {
		return a.printJSON(raw)
	}
	var updated project
	_ = json.Unmarshal(raw, &updated)
	fmt.Fprintf(a.Stdout, "%-8s %s  %s\n", verb, shortID(updated.ID), updated.Name)
	return nil
}

func projectRename(a *App, ctx context.Context, g *globalFlags, args []string) error {
	fs := a.flagSet("project rename", g)
	pos, err := a.parse(g, fs, "project rename", args)
	if err != nil {
		return a.helpOr("project", err)
	}
	if len(pos) < 2 {
		return usageErr("usage: ot project rename <ref> <new-name>")
	}
	name := strings.TrimSpace(strings.Join(pos[1:], " "))
	if name == "" {
		return usageErr("the new name cannot be empty")
	}
	return projectPatch(a, ctx, g, pos[0], map[string]any{"name": name}, "renamed")
}

// projectMove moves a project to the workspace --workspace names (workspaces);
// the server refuses it unless the caller owns the project.
func projectMove(a *App, ctx context.Context, g *globalFlags, args []string) error {
	fs := a.flagSet("project move", g)
	pos, err := a.parse(g, fs, "project move", args)
	if err != nil {
		return a.helpOr("project", err)
	}
	if len(pos) != 1 || g.workspace == "" {
		return usageErr("usage: ot project move <ref> --workspace <name>")
	}
	c, t, err := a.connect(g)
	if err != nil {
		return err
	}
	s, err := a.scope(ctx, c, g, t)
	if err != nil {
		return err
	}
	var value any
	if id, ok := s.writeValue(); ok {
		value = id
	}
	return projectPatch(a, ctx, g, pos[0], map[string]any{"workspace_id": value}, "moved")
}

func projectArchive(a *App, ctx context.Context, g *globalFlags, args []string) error {
	fs := a.flagSet("project archive", g)
	undo := fs.Bool("undo", false, "restore an archived project")
	pos, err := a.parse(g, fs, "project archive", args)
	if err != nil {
		return a.helpOr("project", err)
	}
	if len(pos) != 1 {
		return usageErr("usage: ot project archive <ref> [--undo]")
	}
	verb := "archived"
	if *undo {
		verb = "restored"
	}
	return projectPatch(a, ctx, g, pos[0], map[string]any{"archived": !*undo}, verb)
}

func projectRm(a *App, ctx context.Context, g *globalFlags, args []string) error {
	return a.removeCmd(ctx, g, args, removeSpec{cmd: "project rm", help: "project", usage: "ot project rm <ref> [--yes]",
		find: func(ctx context.Context, g *globalFlags, ref string) (*removal, error) {
			c, _, err := a.connect(g)
			if err != nil {
				return nil, err
			}
			projects, err := c.projects(ctx)
			if err != nil {
				return nil, err
			}
			p, err := findProject(projects, ref)
			if err != nil {
				return nil, err
			}
			return &removal{c: c, id: p.ID, name: p.Name, path: "/projects/" + p.ID, raw: p.Raw,
				prompt: fmt.Sprintf("Delete project %q? Its tasks stay and move to the Inbox view only after you reassign them.", p.Name)}, nil
		}})
}
