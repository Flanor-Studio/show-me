package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var version = "0.8.2"

//go:embed internal/manifest/sections/*.txt skills/show-me
var cliFiles embed.FS

var defaultSigCh chan os.Signal

func main() {
	defaultSigCh = make(chan os.Signal, 1)
	signal.Notify(defaultSigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-defaultSigCh
		ui.Cleanup()
		os.Exit(130)
	}()

	err := run(os.Args[1:])
	ui.Cleanup()
	if err != nil {
		ui.Error(err)
		os.Exit(1)
	}
}

type args struct {
	flags map[string]string
	pos   []string
}

func (a args) has(key string) bool {
	_, ok := a.flags[key]
	return ok
}

type globalOptions struct {
	color   colorMode
	quiet   bool
	verbose bool
}

func extractGlobalFlags(argv []string) ([]string, globalOptions, error) {
	opts := globalOptions{color: colorAuto}
	if len(argv) > 0 && argv[0] == "__complete" {
		return argv, opts, nil
	}
	filtered := make([]string, 0, len(argv))
	positionalsOnly := false
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if positionalsOnly {
			filtered = append(filtered, arg)
			continue
		}
		if arg == "--" {
			positionalsOnly = true
			filtered = append(filtered, arg)
			continue
		}
		switch {
		case arg == "--no-color":
			opts.color = colorNever
		case arg == "--color":
			if i+1 >= len(argv) {
				return nil, opts, errors.New("Option '--color <auto|always|never>' argument missing")
			}
			i++
			mode, err := parseColorMode(argv[i])
			if err != nil {
				return nil, opts, err
			}
			opts.color = mode
		case strings.HasPrefix(arg, "--color="):
			mode, err := parseColorMode(strings.TrimPrefix(arg, "--color="))
			if err != nil {
				return nil, opts, err
			}
			opts.color = mode
		case arg == "--quiet" || arg == "-q":
			opts.quiet = true
		case arg == "--verbose" || arg == "-v":
			opts.verbose = true
		default:
			filtered = append(filtered, arg)
		}
	}
	return filtered, opts, nil
}

func flags(input []string, allowPos bool, booleans, values string, aliases map[rune]string) (args, error) {
	a := args{flags: make(map[string]string)}
	positionalsOnly := false
	boolOptions, valueOptions := strings.Fields(booleans), strings.Fields(values)
	allOptions := make([]string, 0, len(boolOptions)+len(valueOptions))
	allOptions = append(allOptions, boolOptions...)
	allOptions = append(allOptions, valueOptions...)

	for i := 0; i < len(input); i++ {
		arg := input[i]
		switch {
		case arg == "--" && !positionalsOnly:
			positionalsOnly = true
		case strings.HasPrefix(arg, "--") && !positionalsOnly:
			name, inline, equals := strings.Cut(arg[2:], "=")
			if slices.Contains(boolOptions, name) {
				if equals {
					return a, fmt.Errorf("Option '--%s' does not take an argument", name)
				}
				a.flags[name] = ""
			} else if slices.Contains(valueOptions, name) {
				if !equals {
					if i+1 == len(input) || len(input[i+1]) > 1 && strings.HasPrefix(input[i+1], "-") {
						return a, fmt.Errorf("Option '--%s <value>' argument missing", name)
					}
					i++
					inline = input[i]
				}
				a.flags[name] = inline
			} else {
				err := fmt.Errorf("Unknown option '--%s'", name)
				if match := closestMatch(name, allOptions); match != "" {
					err = withHint(err, fmt.Sprintf("Did you mean '--%s'?", match))
				}
				return a, err
			}
		case len(arg) > 1 && strings.HasPrefix(arg, "-") && !positionalsOnly:
			shorts := []rune(arg[1:])
			for j := 0; j < len(shorts); j++ {
				ch := shorts[j]
				name, ok := aliases[ch]
				if !ok {
					return a, fmt.Errorf("Unknown option '-%c'", ch)
				}
				if slices.Contains(boolOptions, name) {
					a.flags[name] = ""
				} else if slices.Contains(valueOptions, name) {
					var val string
					if j+1 < len(shorts) {
						rest := string(shorts[j+1:])
						rest = strings.TrimPrefix(rest, "=")
						val = rest
						j = len(shorts)
					} else {
						if i+1 == len(input) || (len(input[i+1]) > 1 && strings.HasPrefix(input[i+1], "-")) {
							return a, fmt.Errorf("Option '-%c <value>' argument missing", ch)
						}
						i++
						val = input[i]
					}
					a.flags[name] = val
				} else {
					return a, fmt.Errorf("Unknown option '-%c'", ch)
				}
			}
		case allowPos:
			a.pos = append(a.pos, arg)
		default:
			return a, fmt.Errorf("Unexpected argument '%s'. This command does not take positional arguments", arg)
		}
	}
	return a, nil
}

func run(rawArgv []string) error {
	if len(rawArgv) > 0 && rawArgv[0] == "__complete" {
		return runComplete(rawArgv[1:])
	}

	argv, globals, err := extractGlobalFlags(rawArgv)
	ui = newCLIUI(globals.color, globals.quiet, globals.verbose)
	if err != nil {
		return err
	}

	if len(argv) == 0 || argv[0] == "--help" || argv[0] == "-h" {
		return showHelp("")
	}
	command, rest := argv[0], argv[1:]
	for _, arg := range rest {
		if arg == "--" {
			break
		}
		if arg == "--help" || arg == "-h" {
			return showHelp(command)
		}
	}
	switch command {
	case "__refresh-skills":
		return refreshInstalledSkills()
	case "version", "--version", "-V":
		a, err := flags(rest, false, "json", "", map[rune]string{'j': "json"})
		if err != nil {
			return err
		}
		if a.has("json") {
			info := map[string]any{
				"version":  version,
				"go":       runtime.Version(),
				"os":       runtime.GOOS,
				"arch":     runtime.GOARCH,
				"terminal": ui.caps.terminalName,
				"color":    ui.caps.outProfile.String(),
			}
			encoded, err := marshal(info)
			if err != nil {
				return err
			}
			_, err = ui.out.Write(encoded)
			return err
		}
		fmt.Fprintln(ui.out, version)
		return nil
	case "update":
		if len(rest) != 0 {
			return errors.New("Usage: showme update")
		}
		return updateCommand(version)
	case "schema":
		if len(rest) != 0 {
			return errors.New("Usage: showme schema")
		}
		_, err := ui.out.Write(manifestSchemaJSON)
		return err
	case "help":
		if len(rest) == 0 {
			return showHelp("")
		}
		if len(rest) == 1 {
			return showTopic(rest[0])
		}
		return errors.New("Usage: showme help [command|section-type]")
	case "completion", "completions":
		a, err := flags(rest, true, "install", "", map[rune]string{'i': "install"})
		if err != nil {
			return err
		}
		return completionCommand(a)
	case "doctor":
		a, err := flags(rest, false, "json", "", map[rune]string{'j': "json"})
		if err != nil {
			return err
		}
		return doctorCommand(a.has("json"))
	case "skill":
		if len(rest) > 0 && rest[0] == "show" {
			switch {
			case len(rest) == 1:
				return printFile(skillRoot + "/SKILL.md")
			case len(rest) == 2:
				switch rest[1] {
				case "references/evidence.md", "references/reading/sample.html", "references/reading/theme.css":
					return printFile(skillRoot + "/" + rest[1])
				}
			}
			return errors.New("Usage: showme skill show [references/evidence.md|references/reading/sample.html|references/reading/theme.css]")
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	const common = "no-open portable"
	var a args
	switch command {
	case "view":
		a, err = flags(rest, true, "", "", nil)
	case "hub", "refresh":
		a, err = flags(rest, false, "no-open", "", nil)
	case "browse":
		a, err = flags(rest, false, "json", "", map[rune]string{'j': "json"})
	case "install-skill":
		a, err = flags(rest, false, "project", "dir", map[rune]string{'p': "project", 'd': "dir"})
	case "skill":
		a, err = parseSkillFlags(rest)
	case "verify":
		a, err = flags(rest, false, common+" append", "cmd name out", map[rune]string{
			'c': "cmd", 'n': "name", 'o': "out", 'a': "append", 'p': "portable",
		})
	case "render":
		a, err = flags(rest, true, common+" open", "", map[rune]string{'o': "open", 'p': "portable"})
	case "image", "video", "audio":
		a, err = flags(rest, true, common, "", map[rune]string{'p': "portable"})
	case "diff":
		a, err = flags(rest, false, common+" untracked", "base layout", map[rune]string{
			'b': "base", 'l': "layout", 'u': "untracked", 'p': "portable",
		})
	case "tree":
		a, err = flags(rest, true, common, "depth", map[rune]string{'d': "depth", 'p': "portable"})
	case "worktrees":
		a, err = flags(rest, false, common, "", map[rune]string{'p': "portable"})
	default:
		return unknownCommandError(command)
	}
	if err != nil {
		return err
	}

	var data any
	var input string
	var source []byte
	open := !a.has("no-open")
	switch command {
	case "browse":
		return browseReports(filepath.Join(cwd, ".showme"), a.has("json"))
	case "view":
		if len(a.pos) != 1 {
			return errors.New("Usage: showme view <index.html>")
		}
		return viewReport(resolve(cwd, a.pos[0]))
	case "hub", "refresh":
		sp := ui.StartSpinner("Refreshing report hub…")
		output, count, err := rebuildHub(filepath.Join(cwd, ".showme"))
		if err != nil {
			sp.Fail("Hub refresh failed", err.Error())
			return err
		}
		label := "reports"
		if count == 1 {
			label = "report"
		}
		sp.Done("Refreshed report hub", fmt.Sprintf("%d %s indexed", count, label))
		printReport(output, open)
		return nil
	case "skill", "install-skill":
		return skillCommand(cwd, command, a)
	case "verify":
		if a.flags["cmd"] == "" {
			return errors.New(`Usage: showme verify --cmd "<command>" [--name <label>] [--out <checks.json>] [--append] [--no-open]`)
		}
		name := a.flags["cmd"]
		if a.has("name") {
			name = a.flags["name"]
		}
		sp := ui.StartSpinner("Running check: " + name)
		item := runCheck(cwd, a.flags["cmd"], name)
		status, _ := item["status"].(string)
		exitCode, _ := item["exitCode"].(int)
		detail := fmt.Sprintf("exit %d", exitCode)
		if status == "passed" {
			sp.Done("Check passed: "+name, detail)
		} else {
			sp.Fail("Check failed: "+name, detail)
		}
		if a.flags["out"] != "" {
			path := resolve(cwd, a.flags["out"])
			if err := writeCheck(path, item, a.has("append")); err != nil {
				return err
			}
			ui.Verbose("Saved verification artifact", path)
			fmt.Fprintln(ui.outWriter(), ui.FileLink(path, false))
			return nil
		}
		data = shortcut("Verification: "+name, map[string]any{"type": "test-results", "title": "Collected verification", "items": []any{item}})
	case "render":
		if len(a.pos) != 1 {
			return errors.New("Usage: showme render <report.yaml|report.json> [--open] [--no-open] [--portable]")
		}
		input = resolve(cwd, a.pos[0])
		ui.Verbose("Reading manifest", input)
		source, err = os.ReadFile(input)
		if err != nil {
			return err
		}
		data, err = decodeManifest(source, strings.EqualFold(filepath.Ext(input), ".json"))
		if err != nil {
			return err
		}
		open = open && a.has("open")
	case "image", "video", "audio":
		if len(a.pos) != 2 {
			return fmt.Errorf("Usage: showme %s <before> <after> [--portable] [--no-open]", command)
		}
		data = shortcut(capitalize(command)+" comparison", map[string]any{"type": command + "-compare", "before": a.pos[0], "after": a.pos[1]})
	case "diff":
		section := map[string]any{"type": "git-diff", "title": "Changed files", "includeUntrackedPatches": a.has("untracked")}
		for _, key := range []string{"base", "layout"} {
			if a.has(key) {
				section[key] = a.flags[key]
			}
		}
		data = shortcut("Worktree changes", section)
	case "tree":
		if len(a.pos) > 1 {
			return errors.New("Usage: showme tree [directory] [--depth 3] [--portable] [--no-open]")
		}
		section := map[string]any{"type": "file-tree"}
		if len(a.pos) == 1 {
			section["path"] = a.pos[0]
		}
		if a.has("depth") {
			raw := strings.TrimSpace(a.flags["depth"])
			depth, err := strconv.ParseFloat(raw, 64)
			if len(raw) > 2 && raw[0] == '0' && strings.ContainsRune("xXoObB", rune(raw[1])) {
				var integer uint64
				integer, err = strconv.ParseUint(raw, 0, 64)
				depth = float64(integer)
			}
			if err != nil || depth < 1 || depth > 10 || depth != float64(int(depth)) {
				return errors.New("Invalid --depth: expected integer between 1 and 10")
			}
			section["depth"] = depth
		}
		data = shortcut("File tree", section)
	case "worktrees":
		data = shortcut("Git worktrees", map[string]any{"type": "worktrees", "title": "Worktree status"})
	}

	sp := ui.StartSpinner(buildActionLabel(command))
	start := time.Now()
	summary, err := collectReport(data, input, source, cwd, a.has("portable"), sp.Update)
	if err != nil {
		sp.Fail("Report generation failed", err.Error())
		return err
	}
	detail := formatReportSummary(summary)
	sp.Stop()
	ui.Success("Generated report", detail, time.Since(start))
	if summary.PortablePath != "" && ui.showLogs() {
		ui.Info("Portable bundle", ui.FileLink(summary.PortablePath, true))
	}
	printReport(summary.Path, open)
	return nil
}

func buildActionLabel(command string) string {
	switch command {
	case "render":
		return "Rendering report…"
	case "diff":
		return "Collecting git diff…"
	case "tree":
		return "Scanning directory tree…"
	case "worktrees":
		return "Inspecting git worktrees…"
	case "image", "video", "audio":
		return "Building " + command + " comparison…"
	default:
		return "Building report…"
	}
}

func formatReportSummary(s reportOutput) string {
	var parts []string
	if s.Verdict != "" && s.Verdict != "unverified" {
		parts = append(parts, ui.VerdictBadge(s.Verdict, true))
	}
	if s.Sections > 0 {
		word := "sections"
		if s.Sections == 1 {
			word = "section"
		}
		parts = append(parts, fmt.Sprintf("%d %s", s.Sections, word))
	}
	if s.Assets > 0 {
		word := "assets"
		if s.Assets == 1 {
			word = "asset"
		}
		parts = append(parts, fmt.Sprintf("%d %s", s.Assets, word))
	}
	if s.FilesChanged > 0 {
		parts = append(parts, fmt.Sprintf("%d files (+%d/-%d)", s.FilesChanged, s.Additions, s.Deletions))
	}
	if s.PortablePath != "" {
		parts = append(parts, "portable")
	}
	return strings.Join(parts, " · ")
}

func unknownCommandError(command string) error {
	candidates := make([]string, 0, len(helpCommands)+4)
	for _, c := range helpCommands {
		candidates = append(candidates, c.name)
		candidates = append(candidates, c.aliases...)
	}
	candidates = append(candidates, "install-skill")
	err := fmt.Errorf("Unknown command: %s", command)
	if match := closestMatch(command, candidates); match != "" {
		return withHint(err, fmt.Sprintf("Did you mean %q? Run 'showme --help' for all commands.", match))
	}
	return withHint(err, "Run 'showme --help' to see available commands.")
}

func closestMatch(input string, candidates []string) string {
	input = strings.ToLower(strings.TrimSpace(input))
	if input == "" {
		return ""
	}
	best := ""
	bestDist := 4 // max edit distance 3
	for _, candidate := range candidates {
		c := strings.ToLower(candidate)
		if strings.HasPrefix(c, input) && len(input) >= 2 {
			return candidate
		}
		d := levenshtein(input, c)
		if d < bestDist && d <= max(1, len(c)/2) {
			bestDist = d
			best = candidate
		}
	}
	return best
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 0
			if ra[i-1] != rb[j-1] {
				cost = 1
			}
			curr[j] = min(prev[j]+1, min(curr[j-1]+1, prev[j-1]+cost))
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}

func shortcut(title string, section map[string]any) map[string]any {
	return map[string]any{"title": title, "template": "custom", "sections": []any{section}}
}

func printFile(name string) error {
	content, err := cliFiles.ReadFile(name)
	if err == nil {
		_, err = ui.out.Write(content)
	}
	return err
}

func resolve(base, path string) string {
	if runtime.GOOS == "windows" && filepath.VolumeName(path) == "" &&
		(len(path) > 0 && os.IsPathSeparator(path[0])) {
		return filepath.Clean(filepath.VolumeName(base) + path)
	}
	if filepath.IsAbs(path) || filepath.VolumeName(path) != "" {
		absolute, err := filepath.Abs(path)
		if err == nil {
			return absolute
		}
	}
	return filepath.Join(base, path)
}

func capitalize(word string) string {
	return strings.ToUpper(word[:1]) + word[1:]
}

const timestampLayout = "2006-01-02T15:04:05.000Z"

func printReport(path string, open bool) {
	if ui.stdoutColor() && ui.caps.stdoutTTY {
		fmt.Fprintln(ui.outWriter(), ui.styleOut(ui.styles.path, ui.FileLink(path, false)))
	} else {
		fmt.Fprintln(ui.out, path)
	}
	if !open {
		return
	}
	if err := openTarget(path); err != nil {
		ui.Warn(err.Error())
	}
}

func marshal(value any) ([]byte, error) {
	var out strings.Builder
	writer := json.NewEncoder(&out)
	writer.SetEscapeHTML(false)
	writer.SetIndent("", "  ")
	err := writer.Encode(value)
	return []byte(out.String()), err
}
