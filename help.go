package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/charmbracelet/x/ansi"
)

type helpRow struct {
	label, description string
}

type helpCommand struct {
	name, group, description string
	aliases                  []string
	usage, examples          []string
	arguments, flags         []helpRow
}

var (
	helpFlag    = helpRow{"--help, -h", "Show help information"}
	versionFlag = helpRow{"--version, -V", "Show version information"}
	globalFlags = []helpRow{
		helpFlag,
		versionFlag,
		{"--color <mode>", "Color output: auto, always, or never"},
		{"--no-color", "Disable colored output (same as --color=never)"},
		{"--quiet, -q", "Suppress progress and status logs on stderr"},
		{"--verbose, -v", "Show detailed structured logs on stderr"},
	}
	subcommandGlobalFlags = []helpRow{
		helpFlag,
		{"--color <mode>", "Color output: auto, always, or never"},
		{"--no-color", "Disable colored output"},
		{"--quiet, -q", "Suppress progress logs"},
		{"--verbose, -v", "Show detailed logs"},
	}
	noOpenFlag  = helpRow{"--no-open", "Keep the report closed"}
	reportFlags = []helpRow{noOpenFlag, {"--portable, -p", "Write portable.html with up to 16 MiB of embedded evidence"}}
	compareArgs = []helpRow{{"before string", "Path to the original file"}, {"after string", "Path to the updated file"}}
)

var manifestSectionNames = []string{
	"acceptance-criteria",
	"article",
	"audio-compare",
	"data",
	"diagram",
	"diagram-compare",
	"file-tree",
	"git-diff",
	"image-compare",
	"metrics",
	"test-results",
	"video-compare",
	"worktrees",
}

var helpCommands = []helpCommand{
	{
		name: "render", group: "Reports", description: "Build an HTML report from an evidence manifest",
		usage:     []string{"render [flags] <manifest.yaml|manifest.json>"},
		arguments: []helpRow{{"file string", "Path to a YAML or JSON evidence manifest"}},
		flags:     append([]helpRow{{"--open, -o", "Open the report after rendering"}}, reportFlags...),
		examples: []string{
			"showme render report.yaml --open",
			"showme render report.yaml --portable --no-open",
		},
	},
	{
		name: "browse", group: "Reports", description: "Browse reports interactively or list them as JSON",
		usage: []string{"browse [flags]"},
		flags: []helpRow{{"--json, -j", "List reports as JSON"}},
		examples: []string{
			"showme browse",
			"showme browse --json",
		},
	},
	{
		name: "view", group: "Reports", description: "Open a report with access to original evidence",
		usage:     []string{"view <index.html>"},
		arguments: []helpRow{{"index.html string", "Path to the report's HTML entry point"}},
		examples: []string{
			"showme view .showme/index.html",
		},
	},
	{
		name: "hub", group: "Reports", aliases: []string{"refresh"},
		description: "Rebuild and open the HTML report index",
		usage:       []string{"hub [flags]", "refresh [flags]"},
		flags:       []helpRow{noOpenFlag},
		examples: []string{
			"showme hub",
			"showme refresh --no-open",
		},
	},
	{
		name: "verify", group: "Evidence", description: "Run a command and capture its result",
		usage: []string{`verify --cmd "<command>" [flags]`},
		flags: append([]helpRow{
			{"--cmd, -c string", "Shell command to run (required)"},
			{"--name, -n string", "Label for the check (defaults to the command)"},
			{"--out, -o string", "Save the result to a checks JSON file"},
			{"--append, -a", "Append the result to the checks file specified by --out"},
		}, reportFlags...),
		examples: []string{
			`showme verify --cmd "go test ./..." --name "Unit tests" --out .showme/checks.json --append`,
		},
	},
	{
		name: "diff", group: "Evidence", description: "Report Git changes",
		usage: []string{"diff [flags]"},
		flags: append([]helpRow{
			{"--base, -b string", "Revision to compare against (default HEAD)"},
			{"--layout, -l <unified|split>", "Set the diff layout"},
			{"--untracked, -u", "Include patches for untracked files"},
		}, reportFlags...),
		examples: []string{
			"showme diff --base main --layout split",
			"showme diff --untracked --portable",
		},
	},
	{
		name: "tree", group: "Evidence", description: "Report the directory structure",
		usage:     []string{"tree [flags] [<directory>]"},
		arguments: []helpRow{{"directory string", "Directory to report on (defaults to the current directory)"}},
		flags:     append([]helpRow{{"--depth, -d integer", "Maximum tree depth (1–10, default 3)"}}, reportFlags...),
		examples: []string{
			"showme tree src --depth 4",
		},
	},
	{
		name: "worktrees", group: "Evidence", description: "Report Git worktree status",
		usage: []string{"worktrees [flags]"}, flags: reportFlags,
	},
	{
		name: "image", group: "Evidence", description: "Compare two images",
		usage: []string{"image [flags] <before> <after>"}, arguments: compareArgs, flags: reportFlags,
	},
	{
		name: "video", group: "Evidence", description: "Compare two videos",
		usage: []string{"video [flags] <before> <after>"}, arguments: compareArgs, flags: reportFlags,
	},
	{
		name: "audio", group: "Evidence", description: "Compare two audio files",
		usage: []string{"audio [flags] <before> <after>"}, arguments: compareArgs, flags: reportFlags,
	},
	{
		name: "skill", group: "Agent & Setup", description: "Install, inspect, or read the bundled agent skill",
		usage: []string{
			"skill install [<claude|codex|opencode|antigravity|cursor|gemini|copilot|all>...] [--project]",
			"skill --install [<agent>...] [--all] [--project] [--dir <path>]",
			"skill status [--project] [--json]",
			"skill uninstall <agent|all> [--project]",
			"skill show [references/evidence.md|references/reading/sample.html|references/reading/theme.css]",
			"install-skill [--project] [--dir <path>]",
		},
		flags: []helpRow{
			{"--install, -i [agent]", "Install the skill for one or more agents (or interactive picker)"},
			{"--all, -a", "Target all supported agents"},
			{"--project, -p", "Install or inspect the skill in the current project"},
			{"--dir, -d string", "Set a custom destination directory"},
			{"--json, -j", "Output skill status as JSON"},
		},
		examples: []string{
			"showme skill install antigravity",
			"showme skill --install claude codex opencode antigravity",
			"showme skill install --all --project",
			"showme skill status",
		},
	},
	{
		name: "completion", group: "Agent & Setup", aliases: []string{"completions"},
		description: "Generate or install shell tab completion (bash, zsh, fish, powershell)",
		usage:       []string{"completion [bash|zsh|fish|powershell] [--install]"},
		arguments:   []helpRow{{"shell string", "Target shell (auto-detected from $SHELL when omitted)"}},
		flags: []helpRow{
			{"--install, -i", "Install completion script into your shell's completion directory"},
		},
		examples: []string{
			"showme completion --install",
			"showme completion zsh > ~/.zfunc/_showme",
			"showme completion fish | source",
		},
	},
	{
		name: "doctor", group: "Agent & Setup", description: "Check environment, terminal capabilities, skills, and reports",
		usage: []string{"doctor [flags]"},
		flags: []helpRow{{"--json, -j", "Output diagnostics as JSON"}},
		examples: []string{
			"showme doctor",
			"showme doctor --json",
		},
	},
	{
		name: "schema", group: "Utilities", description: "Print the report manifest JSON Schema",
		usage: []string{"schema"},
	},
	{
		name: "update", group: "Utilities", description: "Update the CLI and installed user-level skills",
		usage: []string{"update"},
	},
	{
		name: "version", group: "Utilities", description: "Print the installed version",
		usage: []string{"version [--json]", "--version", "-V"},
		flags: []helpRow{{"--json, -j", "Print version and runtime metadata as JSON"}},
	},
	{
		name: "help", group: "Utilities", description: "Show help for a command or report section",
		usage: []string{"help [<command|section-type>]", "<command> --help"},
	},
}

func showTopic(topic string) error {
	if !strings.ContainsAny(topic, "/\\") {
		err := printFile("internal/manifest/sections/" + topic + ".txt")
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return showHelp(topic)
}

func showHelp(topic string) error {
	if ui.stdoutColor() {
		return showStyledHelp(topic)
	}
	return showPlainHelp(topic)
}

func resolveHelpTopic(topic string) string {
	switch topic {
	case "--version", "-V":
		return "version"
	case "install-skill":
		return "skill"
	case "refresh":
		return "hub"
	case "completions":
		return "completion"
	default:
		return topic
	}
}

func findHelpCommand(name string) (helpCommand, bool) {
	resolved := resolveHelpTopic(name)
	for _, cmd := range helpCommands {
		if cmd.name == resolved {
			return cmd, true
		}
	}
	return helpCommand{}, false
}

func showPlainHelp(topic string) error {
	var output strings.Builder
	if topic == "" {
		fmt.Fprint(&output, "DESCRIPTION\n  Build HTML reports with evidence\n\nUSAGE\n  showme <subcommand> [flags]\n")
		writePlainHelpRows(&output, "GLOBAL FLAGS", globalFlags)
		commands := make([]helpRow, 0, len(helpCommands))
		for _, command := range helpCommands {
			commands = append(commands, helpRow{command.name, command.description})
		}
		writePlainHelpRows(&output, "SUBCOMMANDS", commands)
		_, err := fmt.Fprint(ui.out, output.String())
		return err
	}
	command, ok := findHelpCommand(topic)
	if !ok {
		return unknownHelpError(topic)
	}
	fmt.Fprintf(&output, "DESCRIPTION\n  %s\n\nUSAGE\n", command.description)
	for _, usage := range command.usage {
		fmt.Fprintln(&output, "  showme "+usage)
	}
	writePlainHelpRows(&output, "ARGUMENTS", command.arguments)
	writePlainHelpRows(&output, "FLAGS", command.flags)
	writePlainHelpRows(&output, "GLOBAL FLAGS", subcommandGlobalFlags)
	if len(command.examples) > 0 {
		fmt.Fprintln(&output, "\nEXAMPLES")
		for _, ex := range command.examples {
			fmt.Fprintln(&output, "  "+ex)
		}
	}
	_, err := fmt.Fprint(ui.out, output.String())
	return err
}

func writePlainHelpRows(output *strings.Builder, heading string, rows []helpRow) {
	if len(rows) == 0 {
		return
	}
	fmt.Fprintln(output, "\n"+heading)
	columns := tabwriter.NewWriter(output, 0, 0, 4, ' ', 0)
	for _, row := range rows {
		fmt.Fprintf(columns, "  %s\t%s\n", row.label, row.description)
	}
	columns.Flush()
}

func showStyledHelp(topic string) error {
	var out strings.Builder
	if topic == "" {
		fmt.Fprintf(&out, "%s %s  %s\n",
			ui.styles.badge.Render("showme"),
			ui.styles.muted.Render("v"+version),
			ui.styles.strong.Render("Build HTML reports with evidence"),
		)
		fmt.Fprintf(&out, "\n%s\n  %s %s %s\n",
			ui.styles.heading.Render("USAGE"),
			ui.styles.command.Render("showme"),
			ui.styles.arg.Render("<subcommand>"),
			ui.styles.flag.Render("[flags]"),
		)

		groups := []string{"Reports", "Evidence", "Agent & Setup", "Utilities"}
		groupedRows := make(map[string][]helpRow, len(groups))
		cmdWidth := 0
		for _, cmd := range helpCommands {
			label := cmd.name
			if len(cmd.aliases) > 0 {
				label += ", " + strings.Join(cmd.aliases, ", ")
			}
			if w := ansi.StringWidth(label); w > cmdWidth {
				cmdWidth = w
			}
			groupedRows[cmd.group] = append(groupedRows[cmd.group], helpRow{label, cmd.description})
		}
		for _, group := range groups {
			writeStyledRowsWidth(&out, strings.ToUpper(group), groupedRows[group], cmdWidth, func(s string) string {
				return ui.styles.command.Render(s)
			})
		}
		writeStyledRows(&out, "GLOBAL FLAGS", globalFlags, styleFlagLabel)
		fmt.Fprintf(&out, "\n%s\n",
			ui.styles.muted.Render(fmt.Sprintf(
				"Tip: run %s for command details, %s for tab completion, or %s to check your setup.",
				ui.styles.code.Render("showme help <command>"),
				ui.styles.code.Render("showme completion --install"),
				ui.styles.code.Render("showme doctor"),
			)),
		)
		_, err := fmt.Fprint(ui.outWriter(), out.String())
		return err
	}

	command, ok := findHelpCommand(topic)
	if !ok {
		return unknownHelpError(topic)
	}
	header := ui.styles.badge.Render("showme " + command.name)
	if len(command.aliases) > 0 {
		header += " " + ui.styles.muted.Render("(alias: "+strings.Join(command.aliases, ", ")+")")
	}
	fmt.Fprintf(&out, "%s  %s\n", header, ui.styles.strong.Render(command.description))
	fmt.Fprintf(&out, "\n%s\n", ui.styles.heading.Render("USAGE"))
	for _, usage := range command.usage {
		fmt.Fprintf(&out, "  %s %s\n", ui.styles.command.Render("showme"), styleUsage(usage))
	}
	writeStyledRows(&out, "ARGUMENTS", command.arguments, styleArgLabel)
	writeStyledRows(&out, "FLAGS", command.flags, styleFlagLabel)
	writeStyledRows(&out, "GLOBAL FLAGS", subcommandGlobalFlags, styleFlagLabel)
	if len(command.examples) > 0 {
		fmt.Fprintf(&out, "\n%s\n", ui.styles.heading.Render("EXAMPLES"))
		for _, ex := range command.examples {
			fmt.Fprintf(&out, "  %s %s\n", ui.styles.muted.Render("$"), ui.styles.code.Render(ex))
		}
	}
	_, err := fmt.Fprint(ui.outWriter(), out.String())
	return err
}

func writeStyledRows(out *strings.Builder, heading string, rows []helpRow, styleLabel func(string) string) {
	maxWidth := 0
	for _, r := range rows {
		if w := ansi.StringWidth(r.label); w > maxWidth {
			maxWidth = w
		}
	}
	writeStyledRowsWidth(out, heading, rows, maxWidth, styleLabel)
}

func writeStyledRowsWidth(out *strings.Builder, heading string, rows []helpRow, maxWidth int, styleLabel func(string) string) {
	if len(rows) == 0 {
		return
	}
	fmt.Fprintf(out, "\n%s\n", ui.styles.heading.Render(heading))
	for _, r := range rows {
		pad := max(2, maxWidth-ansi.StringWidth(r.label)+4)
		fmt.Fprintf(out, "  %s%s%s\n", styleLabel(r.label), strings.Repeat(" ", pad), ui.styles.muted.Render(r.description))
	}
}

func styleFlagLabel(label string) string {
	// Highlight flag tokens in green and type/value hints in amber.
	parts := strings.SplitN(label, " ", 2)
	if len(parts) == 2 && !strings.HasPrefix(parts[1], "-") {
		return ui.styles.flag.Render(parts[0]) + " " + ui.styles.arg.Render(parts[1])
	}
	// Handle "--flag, -f <type>"
	fields := strings.Fields(label)
	var styled []string
	for _, f := range fields {
		if strings.HasPrefix(f, "-") {
			styled = append(styled, ui.styles.flag.Render(f))
		} else {
			styled = append(styled, ui.styles.arg.Render(f))
		}
	}
	return strings.Join(styled, " ")
}

func styleArgLabel(label string) string {
	name, kind, ok := strings.Cut(label, " ")
	if !ok {
		return ui.styles.arg.Render(label)
	}
	return ui.styles.arg.Render(name) + " " + ui.styles.muted.Render(kind)
}

func styleUsage(usage string) string {
	fields := strings.Fields(usage)
	if len(fields) == 0 {
		return usage
	}
	fields[0] = ui.styles.command.Render(fields[0])
	for i := 1; i < len(fields); i++ {
		f := fields[i]
		switch {
		case strings.HasPrefix(f, "--") || strings.HasPrefix(f, "[-"):
			fields[i] = ui.styles.flag.Render(f)
		case strings.HasPrefix(f, "<") || strings.HasPrefix(f, "[<") || strings.HasPrefix(f, `"`):
			fields[i] = ui.styles.arg.Render(f)
		default:
			fields[i] = ui.styles.code.Render(f)
		}
	}
	return strings.Join(fields, " ")
}

func unknownHelpError(topic string) error {
	candidates := make([]string, 0, len(helpCommands)+len(manifestSectionNames))
	for _, c := range helpCommands {
		candidates = append(candidates, c.name)
		candidates = append(candidates, c.aliases...)
	}
	candidates = append(candidates, manifestSectionNames...)
	err := fmt.Errorf("no help for %q", topic)
	if suggestion := closestMatch(topic, candidates); suggestion != "" {
		return withHint(err, fmt.Sprintf("Did you mean %q? Run 'showme help %s' or 'showme --help'.", suggestion, suggestion))
	}
	return withHint(err, "Run 'showme --help' to see available commands and topics.")
}
