package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
)

const skillRoot = "skills/show-me"

type skillAgent struct {
	id          string
	aliases     []string
	label       string
	globalRel   string
	projectRel  string
	globalDesc  string
	projectDesc string
}

var supportedAgents = []skillAgent{
	{id: "claude", label: "Claude Code", globalRel: ".claude", projectRel: ".claude", globalDesc: "~/.claude", projectDesc: ".claude"},
	{id: "codex", label: "Codex", globalRel: ".agents", projectRel: ".agents", globalDesc: "~/.agents", projectDesc: ".agents"},
	{id: "opencode", label: "OpenCode", globalRel: filepath.Join(".config", "opencode"), projectRel: ".opencode", globalDesc: "~/.config/opencode", projectDesc: ".opencode"},
	{id: "antigravity", aliases: []string{"agy"}, label: "Antigravity", globalRel: filepath.Join(".gemini", "config"), projectRel: ".agents", globalDesc: "~/.gemini/config", projectDesc: ".agents"},
	{id: "cursor", label: "Cursor", globalRel: ".cursor", projectRel: ".cursor", globalDesc: "~/.cursor", projectDesc: ".cursor"},
	{id: "gemini", label: "Gemini CLI", globalRel: ".gemini", projectRel: ".gemini", globalDesc: "~/.gemini", projectDesc: ".gemini"},
	{id: "copilot", label: "GitHub Copilot", globalRel: ".copilot", projectRel: ".github", globalDesc: "~/.copilot", projectDesc: ".github"},
}

func lookupSkillAgent(name string) (skillAgent, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, agent := range supportedAgents {
		if agent.id == key || slices.Contains(agent.aliases, key) {
			return agent, true
		}
	}
	return skillAgent{}, false
}

func allAgentNames() []string {
	names := make([]string, 0, len(supportedAgents)+2)
	for _, agent := range supportedAgents {
		names = append(names, agent.id)
		names = append(names, agent.aliases...)
	}
	names = append(names, "all")
	return names
}

func (ag skillAgent) skillDir(cwd string, project bool) (string, error) {
	base := cwd
	rel := ag.projectRel
	if !project {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = home
		rel = ag.globalRel
	}
	return filepath.Join(base, rel, "skills", "show-me"), nil
}

// parseSkillFlags parses `showme skill ...` flags, supporting both `--install` as a boolean
// flag (with positional agent names) and `--install=<agent[,agent...]>` inline syntax.
func parseSkillFlags(input []string) (args, error) {
	a := args{flags: make(map[string]string)}
	positionalsOnly := false
	boolOpts := []string{"project", "all", "json", "install"}
	valueOpts := []string{"dir"}
	allOpts := append(append([]string{}, boolOpts...), valueOpts...)
	shortAliases := map[rune]string{'p': "project", 'a': "all", 'j': "json", 'i': "install", 'd': "dir"}

	for i := 0; i < len(input); i++ {
		arg := input[i]
		switch {
		case arg == "--" && !positionalsOnly:
			positionalsOnly = true
		case strings.HasPrefix(arg, "--") && !positionalsOnly:
			name, inline, equals := strings.Cut(arg[2:], "=")
			if name == "install" {
				a.flags["install"] = inline
				if equals && inline != "" {
					for part := range strings.SplitSeq(inline, ",") {
						if trimmed := strings.TrimSpace(part); trimmed != "" {
							a.pos = append(a.pos, trimmed)
						}
					}
				}
			} else if slices.Contains(boolOpts, name) {
				if equals {
					return a, fmt.Errorf("Option '--%s' does not take an argument", name)
				}
				a.flags[name] = ""
			} else if slices.Contains(valueOpts, name) {
				if !equals {
					if i+1 == len(input) || (len(input[i+1]) > 1 && strings.HasPrefix(input[i+1], "-")) {
						return a, fmt.Errorf("Option '--%s <value>' argument missing", name)
					}
					i++
					inline = input[i]
				}
				a.flags[name] = inline
			} else {
				err := fmt.Errorf("Unknown option '--%s'", name)
				if match := closestMatch(name, allOpts); match != "" {
					err = withHint(err, fmt.Sprintf("Did you mean '--%s'?", match))
				}
				return a, err
			}
		case len(arg) > 1 && strings.HasPrefix(arg, "-") && !positionalsOnly:
			shorts := []rune(arg[1:])
			for j := 0; j < len(shorts); j++ {
				ch := shorts[j]
				name, ok := shortAliases[ch]
				if !ok {
					return a, fmt.Errorf("Unknown option '-%c'", ch)
				}
				if name == "dir" {
					if j+1 < len(shorts) {
						a.flags["dir"] = strings.TrimPrefix(string(shorts[j+1:]), "=")
						j = len(shorts)
					} else {
						if i+1 == len(input) || (len(input[i+1]) > 1 && strings.HasPrefix(input[i+1], "-")) {
							return a, fmt.Errorf("Option '-%c <value>' argument missing", ch)
						}
						i++
						a.flags["dir"] = input[i]
					}
				} else {
					a.flags[name] = ""
				}
			}
		default:
			a.pos = append(a.pos, arg)
		}
	}
	return a, nil
}

func skillCommand(cwd, command string, a args) error {
	if command == "install-skill" {
		return installSkillLegacy(cwd, a)
	}

	const usage = "Usage: showme skill install <claude|codex|opencode|antigravity|cursor|gemini|copilot|all> [--project]"

	// `showme skill --install [agents...]`
	if a.has("install") {
		targets := a.pos
		if len(targets) > 0 && targets[0] == "install" {
			targets = targets[1:]
		}
		return installSkillForTargets(cwd, targets, a)
	}

	if len(a.pos) == 0 {
		if a.has("all") || a.has("dir") {
			return installSkillForTargets(cwd, nil, a)
		}
		return showHelp("skill")
	}

	sub, rest := a.pos[0], a.pos[1:]
	switch sub {
	case "install":
		return installSkillForTargets(cwd, rest, a)
	case "status", "list":
		if len(rest) != 0 {
			return errors.New("Usage: showme skill status [--project] [--json]")
		}
		return skillStatusCommand(cwd, a.has("project"), a.has("json"))
	case "uninstall", "remove":
		return uninstallSkillCommand(cwd, rest, a.has("all"), a.has("project"))
	default:
		err := fmt.Errorf("Unknown skill subcommand %q", sub)
		if match := closestMatch(sub, []string{"install", "status", "list", "uninstall", "show"}); match != "" {
			return withHint(err, fmt.Sprintf("Did you mean 'showme skill %s'? (%s)", match, usage))
		}
		return withHint(err, usage)
	}
}

func installSkillLegacy(cwd string, a args) error {
	base := a.flags["dir"]
	if base != "" {
		base = resolve(cwd, base)
	} else {
		base = cwd
		if !a.has("project") {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			base = home
		}
		base = filepath.Join(base, ".agents", "skills", "show-me")
	}
	count, err := writeEmbeddedSkill(base)
	if err != nil {
		return err
	}
	ui.Success("Installed show-me skill", fmt.Sprintf("%d files · %s", count, ui.FileLink(base, true)), 0)
	fmt.Fprintln(ui.out, base)
	return nil
}

func installSkillForTargets(cwd string, targets []string, a args) error {
	const usage = "Usage: showme skill install <claude|codex|opencode|antigravity|cursor|gemini|copilot|all> [--project]"

	// Support custom --dir directly.
	if a.flags["dir"] != "" {
		base := resolve(cwd, a.flags["dir"])
		count, err := writeEmbeddedSkill(base)
		if err != nil {
			return err
		}
		ui.Success("Installed show-me skill", fmt.Sprintf("%d files · %s", count, ui.FileLink(base, true)), 0)
		fmt.Fprintln(ui.out, base)
		return nil
	}

	var chosen []skillAgent
	if a.has("all") || (len(targets) == 1 && strings.EqualFold(targets[0], "all")) {
		chosen = append(chosen, supportedAgents...)
	} else if len(targets) == 0 {
		if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stderr.Fd()) {
			return withHint(errors.New(usage), "Pass one or more agent names (e.g. claude, codex, opencode, antigravity) or --all.")
		}
		picked, err := pickSkillAgentsInteractive(cwd, a.has("project"))
		if err != nil {
			return err
		}
		if len(picked) == 0 {
			ui.Info("Cancelled", "No agents selected.")
			return nil
		}
		chosen = picked
	} else {
		seen := make(map[string]bool)
		for _, raw := range targets {
			for part := range strings.SplitSeq(raw, ",") {
				name := strings.TrimSpace(part)
				if name == "" {
					continue
				}
				if strings.EqualFold(name, "all") {
					for _, ag := range supportedAgents {
						if !seen[ag.id] {
							seen[ag.id] = true
							chosen = append(chosen, ag)
						}
					}
					continue
				}
				agent, ok := lookupSkillAgent(name)
				if !ok {
					err := fmt.Errorf("Unknown skill agent %q. %s", name, usage)
					if match := closestMatch(name, allAgentNames()); match != "" {
						err = withHint(err, fmt.Sprintf("Did you mean %q?", match))
					}
					return err
				}
				if !seen[agent.id] {
					seen[agent.id] = true
					chosen = append(chosen, agent)
				}
			}
		}
	}

	writtenDirs := make(map[string]bool)
	project := a.has("project")
	scope := "global"
	if project {
		scope = "project"
	}

	for _, ag := range chosen {
		dir, err := ag.skillDir(cwd, project)
		if err != nil {
			return err
		}
		if !writtenDirs[dir] {
			count, err := writeEmbeddedSkill(dir)
			if err != nil {
				return err
			}
			writtenDirs[dir] = true
			ui.Success(
				fmt.Sprintf("Installed show-me skill for %s", ag.label),
				fmt.Sprintf("%s · %d files · %s", scope, count, ui.FileLink(dir, true)),
				0,
			)
			fmt.Fprintln(ui.out, dir)
		} else {
			ui.Info(fmt.Sprintf("%s shares skill directory", ag.label), ui.FileLink(dir, true))
		}
	}
	return nil
}

func writeEmbeddedSkill(base string) (int, error) {
	return writeSkillFiles(base, nil)
}

func refreshInstalledSkills() error {
	var failures []error
	for _, agent := range supportedAgents {
		dir, err := agent.skillDir("", false)
		if err != nil {
			return err
		}
		info, err := os.Stat(filepath.Join(dir, "SKILL.md"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", agent.label, err))
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		var backup string
		err = locked(filepath.Join(dir, ".showme-update.lock"), func() error {
			count, err := writeSkillFiles(dir, &backup)
			if err == nil && count > 0 {
				ui.Success("Refreshed show-me skill for "+agent.label, ui.FileLink(dir, true), 0)
			}
			return err
		})
		if backup != "" {
			ui.Info("Previous skill files saved to", ui.FileLink(backup, true))
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", agent.label, err))
		}
	}
	return errors.Join(failures...)
}

func writeSkillFiles(base string, backup *string) (int, error) {
	count := 0
	err := fs.WalkDir(cliFiles, skillRoot, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := cliFiles.ReadFile(name)
		if err != nil {
			return err
		}
		rel := filepath.FromSlash(strings.TrimPrefix(name, skillRoot+"/"))
		target := filepath.Join(base, rel)
		if backup != nil {
			old, err := os.ReadFile(target)
			switch {
			case err == nil:
				if bytes.Equal(old, content) {
					return nil
				}
				if *backup == "" {
					backupRoot := filepath.Join(filepath.Dir(filepath.Dir(base)), ".showme-backups")
					if err := os.MkdirAll(backupRoot, 0700); err != nil {
						return err
					}
					*backup, err = os.MkdirTemp(backupRoot, "show-me-")
					if err != nil {
						return err
					}
				}
				saved := filepath.Join(*backup, rel)
				if err := os.MkdirAll(filepath.Dir(saved), 0700); err != nil {
					return err
				}
				if err := os.WriteFile(saved, old, 0600); err != nil {
					return err
				}
			case !errors.Is(err, os.ErrNotExist):
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		count++
		if backup != nil {
			return replaceFile(target, content)
		}
		return os.WriteFile(target, content, 0644)
	})
	return count, err
}

type agentSkillState struct {
	Agent     string `json:"agent"`
	Label     string `json:"label"`
	Scope     string `json:"scope"`
	Path      string `json:"path"`
	Installed bool   `json:"installed"`
	UpToDate  bool   `json:"upToDate"`
}

func inspectSkillStates(cwd string, project bool) ([]agentSkillState, error) {
	embeddedSkill, err := cliFiles.ReadFile(skillRoot + "/SKILL.md")
	if err != nil {
		return nil, err
	}
	wantHash := sha256.Sum256(embeddedSkill)
	scope := "global"
	if project {
		scope = "project"
	}
	states := make([]agentSkillState, 0, len(supportedAgents))
	for _, ag := range supportedAgents {
		dir, err := ag.skillDir(cwd, project)
		if err != nil {
			return nil, err
		}
		st := agentSkillState{Agent: ag.id, Label: ag.label, Scope: scope, Path: dir}
		if content, err := os.ReadFile(filepath.Join(dir, "SKILL.md")); err == nil {
			st.Installed = true
			gotHash := sha256.Sum256(content)
			st.UpToDate = bytes.Equal(gotHash[:], wantHash[:])
		}
		states = append(states, st)
	}
	return states, nil
}

func skillStatusCommand(cwd string, project, asJSON bool) error {
	states, err := inspectSkillStates(cwd, project)
	if err != nil {
		return err
	}
	if asJSON {
		enc := json.NewEncoder(ui.out)
		enc.SetIndent("", "  ")
		return enc.Encode(states)
	}

	w := ui.outWriter()
	scope := "global"
	if project {
		scope = "project"
	}
	if ui.stdoutColor() {
		fmt.Fprintf(w, "%s %s\n\n",
			ui.styles.heading.Render("AGENT SKILLS"),
			ui.styles.muted.Render("("+scope+")"),
		)
	} else {
		fmt.Fprintf(w, "AGENT SKILLS (%s)\n\n", scope)
	}
	for _, st := range states {
		var badge string
		switch {
		case st.Installed && st.UpToDate:
			badge = ui.styleOut(ui.styles.success, fmt.Sprintf("%-14s", ui.icons.ok+" installed"))
		case st.Installed:
			badge = ui.styleOut(ui.styles.warn, fmt.Sprintf("%-14s", ui.icons.warn+" outdated"))
		default:
			badge = ui.styleOut(ui.styles.muted, fmt.Sprintf("%-14s", ui.icons.bullet+" missing"))
		}
		agentCol := fmt.Sprintf("%-13s", st.Agent)
		labelCol := fmt.Sprintf("%-16s", st.Label)
		pathText := ui.FileLink(st.Path, false)
		fmt.Fprintf(w, "  %s  %s  %s  %s\n",
			ui.styleOut(ui.styles.command, agentCol),
			ui.styleOut(ui.styles.strong, labelCol),
			badge,
			ui.styleOut(ui.styles.muted, pathText),
		)
	}
	if ui.stdoutColor() {
		fmt.Fprintf(w, "\n%s\n", ui.styles.muted.Render("Install with: showme skill install <agent>  or  showme skill --install --all"))
	}
	return nil
}

func uninstallSkillCommand(cwd string, targets []string, all, project bool) error {
	const usage = "Usage: showme skill uninstall <claude|codex|opencode|antigravity|cursor|gemini|copilot|all> [--project]"
	var chosen []skillAgent
	if all || (len(targets) == 1 && strings.EqualFold(targets[0], "all")) {
		chosen = append(chosen, supportedAgents...)
	} else if len(targets) == 0 {
		return errors.New(usage)
	} else {
		for _, name := range targets {
			agent, ok := lookupSkillAgent(name)
			if !ok {
				err := fmt.Errorf("Unknown skill agent %q. %s", name, usage)
				if match := closestMatch(name, allAgentNames()); match != "" {
					err = withHint(err, fmt.Sprintf("Did you mean %q?", match))
				}
				return err
			}
			chosen = append(chosen, agent)
		}
	}

	removed := make(map[string]bool)
	for _, ag := range chosen {
		dir, err := ag.skillDir(cwd, project)
		if err != nil {
			return err
		}
		if removed[dir] {
			continue
		}
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			ui.Info(ag.label+" skill not installed", dir)
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
		removed[dir] = true
		ui.Success("Removed show-me skill for "+ag.label, dir, 0)
		fmt.Fprintln(ui.out, dir)
	}
	return nil
}

// Interactive Bubbletea multi-select picker for `showme skill install` / `showme skill --install` in a TTY.
type skillPickerModel struct {
	agents   []skillAgent
	states   []agentSkillState
	cursor   int
	selected map[int]bool
	done     bool
	canceled bool
	project  bool
}

func pickSkillAgentsInteractive(cwd string, project bool) ([]skillAgent, error) {
	states, err := inspectSkillStates(cwd, project)
	if err != nil {
		return nil, err
	}
	sel := make(map[int]bool)
	for i, st := range states {
		if st.Installed {
			sel[i] = true
		}
	}
	m := skillPickerModel{
		agents:   supportedAgents,
		states:   states,
		selected: sel,
		project:  project,
	}
	finalModel, err := tea.NewProgram(m, tea.WithOutput(os.Stderr)).Run()
	if err != nil {
		return nil, err
	}
	res := finalModel.(skillPickerModel)
	if res.canceled {
		return nil, nil
	}
	var out []skillAgent
	for i, ag := range res.agents {
		if res.selected[i] {
			out = append(out, ag)
		}
	}
	return out, nil
}

func (m skillPickerModel) Init() tea.Cmd { return nil }

func (m skillPickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.Keystroke() {
		case "ctrl+c", "esc", "q":
			m.canceled = true
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.agents)-1 {
				m.cursor++
			}
		case "space", "tab":
			m.selected[m.cursor] = !m.selected[m.cursor]
		case "a":
			allOn := len(m.selected) == len(m.agents)
			for i := range m.agents {
				if allOn {
					delete(m.selected, i)
				} else {
					m.selected[i] = true
				}
			}
		case "enter":
			m.done = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m skillPickerModel) View() tea.View {
	var b strings.Builder
	scope := "global"
	if m.project {
		scope = "project"
	}
	b.WriteString(ui.styles.badge.Render("showme skill") + " " + ui.styles.strong.Render("Select agents to install ("+scope+")") + "\n\n")
	for i, ag := range m.agents {
		cursor := "  "
		if i == m.cursor {
			cursor = ui.styles.brand.Render(ui.icons.step + " ")
		}
		check := ui.styles.muted.Render("[ ]")
		if m.selected[i] {
			check = ui.styles.success.Render("[" + ui.icons.ok + "]")
		}
		dest := ag.globalDesc
		if m.project {
			dest = ag.projectDesc
		}
		status := ""
		if i < len(m.states) && m.states[i].Installed {
			if m.states[i].UpToDate {
				status = " " + ui.styles.success.Render("(installed)")
			} else {
				status = " " + ui.styles.warn.Render("(outdated)")
			}
		}
		name := fmt.Sprintf("%-13s", ag.id)
		if i == m.cursor {
			name = ui.styles.command.Render(name)
		}
		fmt.Fprintf(&b, "%s%s %s %s %s%s\n",
			cursor, check, name,
			ui.styles.strong.Render(fmt.Sprintf("%-15s", ag.label)),
			ui.styles.muted.Render(dest),
			status,
		)
	}
	b.WriteString("\n" + ui.styles.muted.Render("↑/↓ move  Space/Tab toggle  a toggle all  Enter install  Esc cancel") + "\n")
	return tea.NewView(b.String())
}
