package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type doctorReport struct {
	Version     string            `json:"version"`
	Executable  string            `json:"executable"`
	Platform    string            `json:"platform"`
	GoVersion   string            `json:"goVersion"`
	Terminal    doctorTerminal    `json:"terminal"`
	Git         doctorGit         `json:"git"`
	Reports     doctorReports     `json:"reports"`
	Skills      []agentSkillState `json:"skills"`
	Completions map[string]string `json:"completions"`
}

type doctorTerminal struct {
	Name        string `json:"name"`
	StdoutTTY   bool   `json:"stdoutTTY"`
	StderrTTY   bool   `json:"stderrTTY"`
	Color       string `json:"colorProfile"`
	OSC8Links   bool   `json:"osc8Links"`
	OSC94Bar    bool   `json:"osc94Progress"`
	Unicode     bool   `json:"unicode"`
}

type doctorGit struct {
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
	InRepo    bool   `json:"inRepo"`
	Branch    string `json:"branch,omitempty"`
}

type doctorReports struct {
	Directory string `json:"directory"`
	Count     int    `json:"count"`
	HubExists bool   `json:"hubExists"`
}

func doctorCommand(asJSON bool) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	exe, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}

	gitDiag := doctorGit{}
	if gitPath, err := exec.LookPath("git"); err == nil && gitPath != "" {
		gitDiag.Available = true
		if out, err := exec.Command("git", "--version").Output(); err == nil {
			gitDiag.Version = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(out)), "git version "))
		}
		if info := gitContext(cwd); info != nil {
			gitDiag.InRepo = true
			if info.Branch != nil {
				gitDiag.Branch = *info.Branch
			}
		}
	}

	root := filepath.Join(cwd, ".showme")
	entries, _ := loadReportEntries(root)
	_, hubErr := os.Stat(filepath.Join(root, "index.html"))

	skills, _ := inspectSkillStates(cwd, false)
	completions := installedCompletions()

	diag := doctorReport{
		Version:    version,
		Executable: exe,
		Platform:   runtime.GOOS + "/" + runtime.GOARCH,
		GoVersion:  runtime.Version(),
		Terminal: doctorTerminal{
			Name:      ui.caps.terminalName,
			StdoutTTY: ui.caps.stdoutTTY,
			StderrTTY: ui.caps.stderrTTY,
			Color:     ui.caps.outProfile.String(),
			OSC8Links: ui.caps.osc8,
			OSC94Bar:  ui.caps.osc94,
			Unicode:   ui.caps.unicode,
		},
		Git: gitDiag,
		Reports: doctorReports{
			Directory: root,
			Count:     len(entries),
			HubExists: hubErr == nil,
		},
		Skills:      skills,
		Completions: completions,
	}

	if asJSON {
		enc := json.NewEncoder(ui.out)
		enc.SetIndent("", "  ")
		return enc.Encode(diag)
	}

	w := ui.outWriter()
	if ui.stdoutColor() {
		fmt.Fprintf(w, "%s %s\n", ui.styles.badge.Render("showme doctor"), ui.styles.muted.Render("v"+diag.Version))
	} else {
		fmt.Fprintf(w, "showme doctor (v%s)\n", diag.Version)
	}

	row := func(ok bool, warn bool, label, detail string) {
		icon := ui.icons.ok
		st := ui.styles.success
		if !ok && warn {
			icon = ui.icons.warn
			st = ui.styles.warn
		} else if !ok {
			icon = ui.icons.fail
			st = ui.styles.err
		}
		fmt.Fprintf(w, "  %s  %s  %s\n",
			ui.styleOut(st, icon),
			ui.styleOut(ui.styles.strong, fmt.Sprintf("%-16s", label)),
			ui.styleOut(ui.styles.muted, detail),
		)
	}

	section := func(title string) {
		fmt.Fprintln(w)
		fmt.Fprintln(w, ui.styleOut(ui.styles.heading, title))
	}

	section("ENVIRONMENT")
	row(true, false, "Binary", fmt.Sprintf("%s (%s)", ui.FileLink(diag.Executable, false), diag.Platform))
	features := []string{diag.Terminal.Color}
	if diag.Terminal.OSC8Links {
		features = append(features, "OSC 8 links")
	}
	if diag.Terminal.OSC94Bar {
		features = append(features, "OSC 9;4 progress")
	}
	if diag.Terminal.Unicode {
		features = append(features, "UTF-8")
	}
	row(true, false, "Terminal", fmt.Sprintf("%s (%s)", diag.Terminal.Name, strings.Join(features, " · ")))

	if diag.Git.Available {
		gitDetail := "git " + diag.Git.Version
		if diag.Git.InRepo {
			branch := diag.Git.Branch
			if branch == "" {
				branch = "detached HEAD"
			}
			gitDetail += " · branch " + branch
		} else {
			gitDetail += " · not in a git repository"
		}
		row(true, false, "Git", gitDetail)
	} else {
		row(false, true, "Git", "not found on PATH (diff/worktrees sections unavailable)")
	}

	reportDetail := fmt.Sprintf("%d reports in %s", diag.Reports.Count, diag.Reports.Directory)
	if diag.Reports.HubExists {
		reportDetail += " · hub ready"
	}
	row(true, false, "Workspace", reportDetail)

	section("TAB COMPLETION")
	if len(diag.Completions) > 0 {
		shells := make([]string, 0, len(diag.Completions))
		for sh := range diag.Completions {
			shells = append(shells, sh)
		}
		sort.Strings(shells)
		for _, sh := range shells {
			row(true, false, sh, ui.FileLink(diag.Completions[sh], false))
		}
	} else {
		row(false, true, "Completions", "not installed · run 'showme completion --install'")
	}

	section("AGENT SKILLS (GLOBAL)")
	installedCount := 0
	for _, st := range diag.Skills {
		switch {
		case st.Installed && st.UpToDate:
			installedCount++
			row(true, false, st.Label, "up to date · "+ui.FileLink(st.Path, false))
		case st.Installed:
			installedCount++
			row(false, true, st.Label, "outdated · run 'showme skill install "+st.Agent+"'")
		default:
			fmt.Fprintf(w, "  %s  %s  %s\n",
				ui.styleOut(ui.styles.muted, ui.icons.bullet),
				ui.styleOut(ui.styles.muted, fmt.Sprintf("%-16s", st.Label)),
				ui.styleOut(ui.styles.muted, "not installed"),
			)
		}
	}
	if installedCount == 0 {
		fmt.Fprintf(w, "\n  %s\n", ui.styleOut(ui.styles.muted, "Tip: run 'showme skill --install claude codex opencode antigravity' to install skills."))
	}
	return nil
}
