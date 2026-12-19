package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

var version = "0.7.0"

//go:embed internal/manifest/sections/*.txt skills/show-me
var cliFiles embed.FS

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "showme:", err)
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

func flags(input []string, allowPos bool, booleans, values string) (args, error) {
	a := args{flags: make(map[string]string)}
	positionalsOnly := false
	boolOptions, valueOptions := strings.Fields(booleans), strings.Fields(values)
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
				return a, fmt.Errorf("Unknown option '--%s'", name)
			}
		case len(arg) > 1 && strings.HasPrefix(arg, "-") && !positionalsOnly:
			return a, fmt.Errorf("Unknown option '-%c'", arg[1])
		case allowPos:
			a.pos = append(a.pos, arg)
		default:
			return a, fmt.Errorf("Unexpected argument '%s'. This command does not take positional arguments", arg)
		}
	}
	return a, nil
}

func run(argv []string) error {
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
	case "version", "--version":
		fmt.Println(version)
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
		_, err := os.Stdout.Write(manifestSchemaJSON)
		return err
	case "help":
		if len(rest) == 0 {
			return showHelp("")
		}
		if len(rest) == 1 {
			return showTopic(rest[0])
		}
		return errors.New("Usage: showme help [command|section-type]")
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
		a, err = flags(rest, true, "", "")
	case "hub":
		a, err = flags(rest, false, "no-open", "")
	case "browse":
		a, err = flags(rest, false, "json", "")
	case "install-skill":
		a, err = flags(rest, false, "project", "dir")
	case "skill":
		a, err = flags(rest, true, "project", "")
	case "verify":
		a, err = flags(rest, false, common+" append", "cmd name out")
	case "render":
		a, err = flags(rest, true, common+" open", "")
	case "image", "video", "audio":
		a, err = flags(rest, true, common, "")
	case "diff":
		a, err = flags(rest, false, common+" untracked", "base layout")
	case "tree":
		a, err = flags(rest, true, common, "depth")
	case "worktrees":
		a, err = flags(rest, false, common, "")
	default:
		return fmt.Errorf("Unknown command: %s. Run showme --help.", command)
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
	case "hub":
		output, err := rebuildHub(filepath.Join(cwd, ".showme"))
		if err != nil {
			return err
		}
		printReport(output, open)
		return nil
	case "skill", "install-skill":
		return installSkill(cwd, command, a)
	case "verify":
		if a.flags["cmd"] == "" {
			return errors.New(`Usage: showme verify --cmd "<command>" [--name <label>] [--out <checks.json>] [--append] [--no-open]`)
		}
		name := a.flags["cmd"]
		if a.has("name") {
			name = a.flags["name"]
		}
		item := runCheck(cwd, a.flags["cmd"], name)
		if a.flags["out"] != "" {
			path := resolve(cwd, a.flags["out"])
			if err := writeCheck(path, item, a.has("append")); err != nil {
				return err
			}
			fmt.Println(path)
			return nil
		}
		data = shortcut("Verification: "+name, map[string]any{"type": "test-results", "title": "Collected verification", "items": []any{item}})
	case "render":
		if len(a.pos) != 1 {
			return errors.New("Usage: showme render <report.yaml|report.json> [--open] [--no-open] [--portable]")
		}
		input = resolve(cwd, a.pos[0])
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
	output, err := collectReport(data, input, source, cwd, a.has("portable"))
	if err != nil {
		return err
	}
	printReport(output, open)
	return nil
}

func shortcut(title string, section map[string]any) map[string]any {
	return map[string]any{"title": title, "template": "custom", "sections": []any{section}}
}

func printFile(name string) error {
	content, err := cliFiles.ReadFile(name)
	if err == nil {
		_, err = os.Stdout.Write(content)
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
	fmt.Println(path)
	if !open {
		return
	}
	if err := openTarget(path); err != nil {
		fmt.Fprintln(os.Stderr, "showme:", err)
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
