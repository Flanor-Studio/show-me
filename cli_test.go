package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
)

func TestDetectTerminalCapsGhosttyAndModes(t *testing.T) {
	ghosttyEnv := []string{
		"TERM=xterm-ghostty",
		"TERM_PROGRAM=ghostty",
		"COLORTERM=truecolor",
		"LANG=en_US.UTF-8",
	}
	caps := detectTerminalCaps(colorAlways, ghosttyEnv)
	if caps.terminalName != "Ghostty" {
		t.Fatalf("terminalName = %q, want Ghostty", caps.terminalName)
	}
	if caps.outProfile != colorprofile.TrueColor {
		t.Fatalf("outProfile = %v, want TrueColor", caps.outProfile)
	}
	if !caps.osc8 {
		t.Fatal("expected Ghostty to enable OSC 8 hyperlinks")
	}
	if !caps.osc94 {
		t.Fatal("expected Ghostty to enable OSC 9;4 progress")
	}
	if !caps.unicode {
		t.Fatal("expected UTF-8 Ghostty to enable unicode icons")
	}

	never := detectTerminalCaps(colorNever, ghosttyEnv)
	if never.outProfile != colorprofile.NoTTY || never.errProfile != colorprofile.NoTTY {
		t.Fatalf("colorNever produced profiles %v / %v, want NoTTY", never.outProfile, never.errProfile)
	}

	noColor := detectTerminalCaps(colorAuto, append(slices.Clone(ghosttyEnv), "NO_COLOR=1"))
	if noColor.outProfile != colorprofile.NoTTY {
		t.Fatalf("NO_COLOR=1 produced profile %v, want NoTTY", noColor.outProfile)
	}

	dumb := detectTerminalCaps(colorAuto, []string{"TERM=dumb"})
	if dumb.osc8 || dumb.osc94 || dumb.unicode {
		t.Fatalf("TERM=dumb should disable osc8/osc94/unicode, got %+v", dumb)
	}
}

func TestExtractGlobalFlags(t *testing.T) {
	argv, opts, err := extractGlobalFlags([]string{"--color=always", "-v", "render", "report.yaml", "--quiet", "--", "-v"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.color != colorAlways || !opts.verbose || !opts.quiet {
		t.Fatalf("unexpected opts: %+v", opts)
	}
	want := []string{"render", "report.yaml", "--", "-v"}
	if !slices.Equal(argv, want) {
		t.Fatalf("argv = %v, want %v", argv, want)
	}

	// __complete must pass arguments through untouched.
	raw := []string{"__complete", "render", "--color"}
	pass, _, err := extractGlobalFlags(raw)
	if err != nil || !slices.Equal(pass, raw) {
		t.Fatalf("__complete altered args: %v (err=%v)", pass, err)
	}

	if _, _, err := extractGlobalFlags([]string{"--color", "bogus"}); err == nil {
		t.Fatal("expected error for invalid --color value")
	}
}

func TestShortFlagsAndDidYouMean(t *testing.T) {
	a, err := flags([]string{"-pu", "-b", "main", "-l=split"}, false, "no-open portable untracked", "base layout", map[rune]string{
		'p': "portable", 'u': "untracked", 'b': "base", 'l': "layout",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !a.has("portable") || !a.has("untracked") || a.flags["base"] != "main" || a.flags["layout"] != "split" {
		t.Fatalf("unexpected parsed flags: %+v", a.flags)
	}

	_, err = flags([]string{"--opne"}, true, "open no-open portable", "", nil)
	if err == nil {
		t.Fatal("expected error for unknown flag")
	}
	var he hintError
	if !strings.Contains(err.Error(), "--opne") {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(errorHint(err, &he), "--open") {
		t.Fatalf("expected did-you-mean --open hint, got %q", he.hint)
	}
}

func errorHint(err error, out *hintError) string {
	if h, ok := err.(hintError); ok {
		*out = h
		return h.hint
	}
	return ""
}

func TestClosestMatch(t *testing.T) {
	if got := closestMatch("rendr", []string{"render", "browse", "view"}); got != "render" {
		t.Fatalf("closestMatch(rendr) = %q, want render", got)
	}
	if got := closestMatch("antigraity", allAgentNames()); got != "antigravity" {
		t.Fatalf("closestMatch(antigraity) = %q, want antigravity", got)
	}
	if got := closestMatch("zzzzzzzz", []string{"render", "browse"}); got != "" {
		t.Fatalf("closestMatch(zzzzzzzz) = %q, want empty", got)
	}
}

func TestComputeCompletions(t *testing.T) {
	// Top-level commands
	items, dir := computeCompletions([]string{"re"})
	if dir != compNoFileComp {
		t.Fatalf("directive = %d, want %d", dir, compNoFileComp)
	}
	values := completionValues(items)
	if !slices.Contains(values, "render") || !slices.Contains(values, "refresh") {
		t.Fatalf("expected render and refresh in %v", values)
	}

	// Skill agents including antigravity
	items, _ = computeCompletions([]string{"skill", "install", "anti"})
	if !slices.Contains(completionValues(items), "antigravity") {
		t.Fatalf("expected antigravity in %v", completionValues(items))
	}

	// Skill --install flag positional completion
	items, _ = computeCompletions([]string{"skill", "--install", ""})
	vals := completionValues(items)
	for _, want := range []string{"claude", "codex", "opencode", "antigravity", "all"} {
		if !slices.Contains(vals, want) {
			t.Fatalf("expected %q in skill --install completions: %v", want, vals)
		}
	}

	// Flag value completion
	items, _ = computeCompletions([]string{"diff", "--layout", ""})
	vals = completionValues(items)
	if !slices.Contains(vals, "split") || !slices.Contains(vals, "unified") {
		t.Fatalf("expected split/unified in %v", vals)
	}

	// File extension filtering for render
	items, dir = computeCompletions([]string{"render", ""})
	if dir != compFilterExt || !slices.Contains(completionValues(items), "yaml") {
		t.Fatalf("render completion = (%v, %d), want yaml filter ext", completionValues(items), dir)
	}

	// Directory filtering for tree
	_, dir = computeCompletions([]string{"tree", ""})
	if dir != compFilterDirs {
		t.Fatalf("tree completion directive = %d, want %d", dir, compFilterDirs)
	}

	// Help section topics
	items, _ = computeCompletions([]string{"help", "git-"})
	if !slices.Contains(completionValues(items), "git-diff") {
		t.Fatalf("expected git-diff in %v", completionValues(items))
	}
}

func completionValues(items []completionItem) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.value)
	}
	return out
}

func TestParseSkillFlagsAndInspectStates(t *testing.T) {
	a, err := parseSkillFlags([]string{"--install=claude,antigravity", "--project"})
	if err != nil {
		t.Fatal(err)
	}
	if !a.has("install") || !a.has("project") || !slices.Equal(a.pos, []string{"claude", "antigravity"}) {
		t.Fatalf("unexpected parseSkillFlags result: flags=%v pos=%v", a.flags, a.pos)
	}

	dir := t.TempDir()
	states, err := inspectSkillStates(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range states {
		if st.Installed {
			t.Fatalf("expected %s to be missing initially", st.Agent)
		}
	}

	// Install for antigravity (project -> .agents/skills/show-me) and verify status detects up-to-date and outdated.
	ag, ok := lookupSkillAgent("antigravity")
	if !ok {
		t.Fatal("antigravity agent missing")
	}
	target, err := ag.skillDir(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writeEmbeddedSkill(target); err != nil {
		t.Fatal(err)
	}
	states, err = inspectSkillStates(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	var agState agentSkillState
	for _, st := range states {
		if st.Agent == "antigravity" {
			agState = st
		}
	}
	if !agState.Installed || !agState.UpToDate {
		t.Fatalf("expected antigravity installed & upToDate, got %+v", agState)
	}

	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("stale"), 0644); err != nil {
		t.Fatal(err)
	}
	states, err = inspectSkillStates(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range states {
		if st.Agent == "antigravity" && (!st.Installed || st.UpToDate) {
			t.Fatalf("expected antigravity outdated, got %+v", st)
		}
	}
}

func TestUILinksAndProgressSequences(t *testing.T) {
	var errBuf bytes.Buffer
	u := &cliUI{
		caps: terminalCaps{
			stdoutTTY:  true,
			stderrTTY:  true,
			outProfile: colorprofile.TrueColor,
			errProfile: colorprofile.TrueColor,
			osc8:       true,
			osc94:      true,
			unicode:    true,
		},
		icons:  newIcons(true),
		styles: newCLIStyles(),
		out:    &bytes.Buffer{},
		errOut: &errBuf,
	}
	link := u.Link("report", "file:///tmp/report.html", false)
	if !strings.Contains(link, "\x1b]8;;file:///tmp/report.html") {
		t.Fatalf("expected OSC 8 hyperlink, got %q", link)
	}
	u.Progress(3, 0)
	u.ClearProgress()
	got := errBuf.String()
	if !strings.Contains(got, "\x1b]9;4;3;0\x1b\\") || !strings.Contains(got, "\x1b]9;4;0;0\x1b\\") {
		t.Fatalf("expected OSC 9;4 sequences, got %q", got)
	}

	// Plain non-TTY UI must never emit OSC 8 or OSC 9;4.
	errBuf.Reset()
	plain := &cliUI{
		caps:   terminalCaps{outProfile: colorprofile.NoTTY, errProfile: colorprofile.NoTTY},
		icons:  newIcons(false),
		styles: newCLIStyles(),
		out:    &bytes.Buffer{},
		errOut: &errBuf,
	}
	if plain.Link("report", "file:///tmp/report.html", false) != "report" {
		t.Fatal("expected plain link without escapes")
	}
	plain.Progress(3, 0)
	if errBuf.Len() != 0 {
		t.Fatalf("expected no OSC 9;4 on non-TTY, got %q", errBuf.String())
	}
}
