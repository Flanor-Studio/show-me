package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const (
	compDefault    = 0
	compNoSpace    = 2
	compNoFileComp = 4
	compFilterExt  = 8
	compFilterDirs = 16
)

type completionItem struct {
	value string
	desc  string
}

func completionCommand(a args) error {
	if len(a.pos) > 1 {
		return errors.New("Usage: showme completion [bash|zsh|fish|powershell] [--install]")
	}
	shell := ""
	if len(a.pos) == 1 {
		shell = strings.ToLower(strings.TrimSpace(a.pos[0]))
	} else {
		shell = detectUserShell()
	}

	var script string
	switch shell {
	case "bash":
		script = bashCompletionScript
	case "zsh":
		script = zshCompletionScript
	case "fish":
		script = fishCompletionScript
	case "powershell", "pwsh":
		shell = "powershell"
		script = powershellCompletionScript
	default:
		err := fmt.Errorf("Unsupported shell %q", shell)
		return withHint(err, "Supported shells: bash, zsh, fish, powershell.")
	}

	if !a.has("install") {
		_, err := fmt.Fprint(ui.out, script)
		return err
	}

	target, hint, err := installCompletionScript(shell, script)
	if err != nil {
		return err
	}
	ui.Success("Installed "+shell+" tab completion", ui.FileLink(target, true), 0)
	if hint != "" {
		ui.Info("Next step", hint)
	}
	if !ui.showLogs() {
		fmt.Fprintln(ui.out, target)
	}
	return nil
}

func detectUserShell() string {
	if runtime.GOOS == "windows" {
		if sh := os.Getenv("SHELL"); sh != "" {
			base := strings.ToLower(filepath.Base(sh))
			if strings.Contains(base, "bash") {
				return "bash"
			}
			if strings.Contains(base, "zsh") {
				return "zsh"
			}
		}
		return "powershell"
	}
	sh := strings.ToLower(filepath.Base(os.Getenv("SHELL")))
	switch {
	case strings.Contains(sh, "zsh"):
		return "zsh"
	case strings.Contains(sh, "fish"):
		return "fish"
	case strings.Contains(sh, "pwsh"):
		return "powershell"
	default:
		return "bash"
	}
}

func completionInstallPath(shell string) (string, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	switch shell {
	case "bash":
		dirs := os.Getenv("BASH_COMPLETION_USER_DIR")
		dir, _, _ := strings.Cut(dirs, string(os.PathListSeparator))
		if dir == "" {
			dataHome := os.Getenv("XDG_DATA_HOME")
			if dataHome == "" {
				dataHome = filepath.Join(home, ".local", "share")
			}
			dir = filepath.Join(dataHome, "bash-completion")
		}
		target := filepath.Join(dir, "completions", "showme")
		return target, `Requires bash-completion for automatic loading. For this session: eval "$(showme completion bash)"`, nil
	case "zsh":
		target := filepath.Join(home, ".zfunc", "_showme")
		hint := "Ensure ~/.zfunc is in fpath in ~/.zshrc: fpath=(~/.zfunc $fpath) && autoload -Uz compinit && compinit"
		if rc, err := os.ReadFile(filepath.Join(home, ".zshrc")); err == nil && strings.Contains(string(rc), ".zfunc") {
			hint = "Restart zsh or run: exec zsh"
		}
		return target, hint, nil
	case "fish":
		cfgHome := os.Getenv("XDG_CONFIG_HOME")
		if cfgHome == "" {
			cfgHome = filepath.Join(home, ".config")
		}
		target := filepath.Join(cfgHome, "fish", "completions", "showme.fish")
		return target, "Fish loads completions automatically in new sessions.", nil
	case "powershell":
		cfgHome := os.Getenv("XDG_CONFIG_HOME")
		if cfgHome == "" {
			cfgHome = filepath.Join(home, ".config")
		}
		if runtime.GOOS == "windows" {
			cfgHome = filepath.Join(home, "Documents", "PowerShell")
		}
		target := filepath.Join(cfgHome, "showme.completion.ps1")
		return target, fmt.Sprintf("Add to your PowerShell $PROFILE: . %q", target), nil
	default:
		return "", "", fmt.Errorf("unsupported shell %q", shell)
	}
}

func installCompletionScript(shell, script string) (string, string, error) {
	target, hint, err := completionInstallPath(shell)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(target, []byte(script), 0644); err != nil {
		return "", "", err
	}
	return target, hint, nil
}

func installedCompletions() map[string]string {
	found := make(map[string]string)
	for _, sh := range []string{"bash", "zsh", "fish", "powershell"} {
		path, _, err := completionInstallPath(sh)
		if err != nil {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			found[sh] = path
		}
	}
	return found
}

// runComplete computes dynamic tab completions for `showme __complete <args...>`.
func runComplete(argv []string) error {
	items, directive := computeCompletions(argv)
	for _, item := range items {
		if item.desc != "" {
			fmt.Fprintf(ui.out, "%s\t%s\n", item.value, item.desc)
		} else {
			fmt.Fprintln(ui.out, item.value)
		}
	}
	fmt.Fprintf(ui.out, ":%d\n", directive)
	return nil
}

func computeCompletions(argv []string) ([]completionItem, int) {
	if len(argv) == 0 {
		argv = []string{""}
	}
	toComplete := argv[len(argv)-1]
	prevArgs := argv[:len(argv)-1]

	// Determine active subcommand and non-flag positionals before toComplete.
	command := ""
	var pos []string
	expectValueFor := ""
	for i := 0; i < len(prevArgs); i++ {
		tok := prevArgs[i]
		if expectValueFor != "" {
			expectValueFor = ""
			continue
		}
		if tok == "--" {
			break
		}
		if strings.HasPrefix(tok, "-") {
			if !strings.Contains(tok, "=") && flagTakesValue(command, tok) {
				expectValueFor = tok
			}
			continue
		}
		if command == "" {
			command = tok
		} else {
			pos = append(pos, tok)
		}
	}

	// Completing a value for the preceding flag (e.g. `--color <TAB>` or `--layout <TAB>`).
	if expectValueFor != "" {
		return completeFlagValue(command, expectValueFor, toComplete)
	}

	// Completing inline `--flag=<TAB>`.
	if strings.HasPrefix(toComplete, "--") && strings.Contains(toComplete, "=") {
		flagName, valPrefix, _ := strings.Cut(toComplete, "=")
		items, dir := completeFlagValue(command, flagName, valPrefix)
		prefixed := make([]completionItem, 0, len(items))
		for _, item := range items {
			prefixed = append(prefixed, completionItem{value: flagName + "=" + item.value, desc: item.desc})
		}
		return prefixed, dir
	}

	// Completing top-level command or global flag.
	if command == "" {
		if strings.HasPrefix(toComplete, "-") {
			return filterCompletions(globalFlagCompletions(), toComplete), compNoFileComp
		}
		var cmds []completionItem
		for _, c := range helpCommands {
			cmds = append(cmds, completionItem{c.name, c.description})
			for _, alias := range c.aliases {
				cmds = append(cmds, completionItem{alias, c.description + " (alias for " + c.name + ")"})
			}
		}
		return filterCompletions(cmds, toComplete), compNoFileComp
	}

	// Completing flags for a subcommand.
	if strings.HasPrefix(toComplete, "-") {
		return filterCompletions(commandFlagCompletions(command), toComplete), compNoFileComp
	}

	// Completing positional arguments per command.
	switch resolveHelpTopic(command) {
	case "skill":
		if len(pos) == 0 {
			// If `--install` or `-i` was passed as a flag before positional agent name, complete agents!
			if slices.Contains(prevArgs, "--install") || slices.Contains(prevArgs, "-i") {
				return filterCompletions(skillAgentCompletions(true), toComplete), compNoFileComp
			}
			subs := []completionItem{
				{"install", "Install the bundled skill for an AI coding agent"},
				{"status", "Show installation status across agents"},
				{"list", "Alias for status"},
				{"uninstall", "Remove an installed skill"},
				{"show", "Print the bundled SKILL.md or a reference file"},
			}
			return filterCompletions(subs, toComplete), compNoFileComp
		}
		switch pos[0] {
		case "install", "uninstall":
			return filterCompletions(skillAgentCompletions(true), toComplete), compNoFileComp
		case "show":
			if len(pos) == 1 {
				refs := []completionItem{
					{"references/evidence.md", "Visual and verification evidence guidelines"},
					{"references/reading/sample.html", "Sample reading-mode HTML report"},
					{"references/reading/theme.css", "Reading-mode stylesheet"},
				}
				return filterCompletions(refs, toComplete), compNoFileComp
			}
		}
		return nil, compNoFileComp

	case "completion":
		if len(pos) == 0 {
			shells := []completionItem{
				{"bash", "Bash completion script"},
				{"zsh", "Zsh completion script"},
				{"fish", "Fish completion script"},
				{"powershell", "PowerShell completion script"},
			}
			return filterCompletions(shells, toComplete), compNoFileComp
		}
		return nil, compNoFileComp

	case "help":
		if len(pos) == 0 {
			var topics []completionItem
			for _, c := range helpCommands {
				topics = append(topics, completionItem{c.name, c.description})
			}
			for _, sec := range manifestSectionNames {
				topics = append(topics, completionItem{sec, "Report manifest section reference"})
			}
			return filterCompletions(topics, toComplete), compNoFileComp
		}
		return nil, compNoFileComp

	case "render":
		if len(pos) == 0 {
			return []completionItem{{value: "yaml"}, {value: "yml"}, {value: "json"}}, compFilterExt
		}
		return nil, compNoFileComp

	case "view":
		if len(pos) == 0 {
			if items := localReportIndexCompletions(toComplete); len(items) > 0 {
				return items, compDefault
			}
			return []completionItem{{value: "html"}}, compFilterExt
		}
		return nil, compNoFileComp

	case "tree":
		if len(pos) == 0 {
			return nil, compFilterDirs
		}
		return nil, compNoFileComp

	case "image":
		if len(pos) < 2 {
			return []completionItem{{value: "png"}, {value: "jpg"}, {value: "jpeg"}, {value: "gif"}, {value: "webp"}, {value: "avif"}}, compFilterExt
		}
		return nil, compNoFileComp

	case "video":
		if len(pos) < 2 {
			return []completionItem{{value: "mp4"}, {value: "webm"}, {value: "ogv"}}, compFilterExt
		}
		return nil, compNoFileComp

	case "audio":
		if len(pos) < 2 {
			return []completionItem{{value: "mp3"}, {value: "wav"}, {value: "ogg"}, {value: "oga"}, {value: "m4a"}, {value: "flac"}}, compFilterExt
		}
		return nil, compNoFileComp

	default:
		return nil, compNoFileComp
	}
}

func flagTakesValue(command, flag string) bool {
	switch flag {
	case "--color":
		return true
	case "--cmd", "-c", "--name", "-n", "--out", "-o":
		return resolveHelpTopic(command) == "verify"
	case "--base", "-b", "--layout", "-l":
		return resolveHelpTopic(command) == "diff"
	case "--depth", "-d":
		return resolveHelpTopic(command) == "tree" || resolveHelpTopic(command) == "skill" || command == "install-skill"
	case "--dir":
		return resolveHelpTopic(command) == "skill" || command == "install-skill"
	}
	return false
}

func completeFlagValue(command, flag, prefix string) ([]completionItem, int) {
	switch flag {
	case "--color":
		return filterCompletions([]completionItem{
			{"auto", "Detect terminal capabilities automatically"},
			{"always", "Always emit ANSI colors"},
			{"never", "Disable all ANSI colors"},
		}, prefix), compNoFileComp
	case "--layout", "-l":
		return filterCompletions([]completionItem{
			{"split", "Side-by-side diff view"},
			{"unified", "Single-column unified diff view"},
		}, prefix), compNoFileComp
	case "--depth", "-d":
		if resolveHelpTopic(command) == "tree" {
			var nums []completionItem
			for i := 1; i <= 10; i++ {
				nums = append(nums, completionItem{fmt.Sprintf("%d", i), "Maximum directory depth"})
			}
			return filterCompletions(nums, prefix), compNoFileComp
		}
		return nil, compFilterDirs
	case "--dir":
		return nil, compFilterDirs
	case "--out", "-o":
		return []completionItem{{value: "json"}}, compFilterExt
	case "--base", "-b":
		return filterCompletions(gitRefCompletions(), prefix), compNoFileComp
	case "--install", "-i":
		if resolveHelpTopic(command) == "skill" {
			return filterCompletions(skillAgentCompletions(true), prefix), compNoFileComp
		}
	}
	return nil, compDefault
}

func globalFlagCompletions() []completionItem {
	return []completionItem{
		{"--help", "Show help information"},
		{"-h", "Show help information"},
		{"--version", "Show version information"},
		{"-V", "Show version information"},
		{"--color", "Color mode (auto, always, never)"},
		{"--no-color", "Disable colored output"},
		{"--quiet", "Suppress progress and status logs"},
		{"-q", "Suppress progress and status logs"},
		{"--verbose", "Show detailed structured logs"},
		{"-v", "Show detailed structured logs"},
	}
}

func commandFlagCompletions(command string) []completionItem {
	cmd, ok := findHelpCommand(command)
	var items []completionItem
	if ok {
		for _, f := range cmd.flags {
			for _, tok := range strings.Fields(f.label) {
				tok = strings.TrimSuffix(tok, ",")
				if strings.HasPrefix(tok, "-") {
					items = append(items, completionItem{tok, f.description})
				}
			}
		}
	}
	items = append(items,
		completionItem{"--help", "Show help for " + command},
		completionItem{"--color", "Color mode (auto, always, never)"},
		completionItem{"--no-color", "Disable colored output"},
		completionItem{"--quiet", "Suppress progress logs"},
		completionItem{"--verbose", "Show detailed logs"},
	)
	return items
}

func skillAgentCompletions(includeAll bool) []completionItem {
	items := make([]completionItem, 0, len(supportedAgents)+1)
	for _, agent := range supportedAgents {
		items = append(items, completionItem{agent.id, agent.label + " (" + agent.globalDesc + ")"})
	}
	if includeAll {
		items = append(items, completionItem{"all", "All supported agents"})
	}
	return items
}

func gitRefCompletions() []completionItem {
	items := []completionItem{
		{"HEAD", "Current commit"},
		{"HEAD~1", "Previous commit"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "for-each-ref", "--format=%(refname:short)", "refs/heads", "refs/tags", "refs/remotes").Output()
	if err != nil {
		return items
	}
	seen := map[string]bool{"HEAD": true, "HEAD~1": true}
	for line := range strings.SplitSeq(string(out), "\n") {
		ref := strings.TrimSpace(line)
		if ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		items = append(items, completionItem{ref, "Git ref"})
		if len(items) >= 40 {
			break
		}
	}
	return items
}

func localReportIndexCompletions(prefix string) []completionItem {
	var items []completionItem
	if _, err := os.Stat(filepath.Join(".showme", "index.html")); err == nil {
		items = append(items, completionItem{filepath.ToSlash(filepath.Join(".showme", "index.html")), "Report hub index"})
	}
	entries, err := loadReportEntries(".showme")
	if err == nil {
		cwd, _ := os.Getwd()
		for _, e := range entries {
			rel := e.path
			if cwd != "" {
				if r, err := filepath.Rel(cwd, e.path); err == nil {
					rel = filepath.ToSlash(r)
				}
			}
			items = append(items, completionItem{rel, e.Title})
			if len(items) >= 20 {
				break
			}
		}
	}
	return filterCompletions(items, prefix)
}

func filterCompletions(items []completionItem, prefix string) []completionItem {
	if prefix == "" {
		return items
	}
	out := make([]completionItem, 0, len(items))
	for _, item := range items {
		if strings.HasPrefix(item.value, prefix) {
			out = append(out, item)
		}
	}
	return out
}

const bashCompletionScript = `# bash completion for showme -*- shell-script -*-

__showme_complete() {
    local cur prev words cword
    COMPREPLY=()
    if declare -F _init_completion >/dev/null 2>&1; then
        _init_completion -n =: || return
    else
        cur="${COMP_WORDS[COMP_CWORD]}"
        words=("${COMP_WORDS[@]}")
        cword=$COMP_CWORD
    fi

    local args=("${words[@]:1:cword-1}" "$cur")
    local out directive=0
    out="$(showme __complete "${args[@]}" 2>/dev/null)" || return

    local lines=()
    while IFS= read -r line; do
        lines+=("$line")
    done <<< "$out"

    if (( ${#lines[@]} > 0 )); then
        local last="${lines[${#lines[@]}-1]}"
        if [[ "$last" == :* ]]; then
            directive="${last#:}"
            unset 'lines[${#lines[@]}-1]'
        fi
    fi

    if (( directive & 16 )); then
        compopt -o filenames 2>/dev/null
        while IFS= read -r line; do COMPREPLY+=("$line"); done < <(compgen -d -- "$cur")
        return
    fi

    if (( directive & 8 )); then
        local ext_pattern=""
        local ext
        for ext in "${lines[@]}"; do
            ext="${ext%%$'\t'*}"
            [[ -n "$ext" ]] && ext_pattern+="*.${ext}|"
        done
        compopt -o filenames 2>/dev/null
        local dirs=()
        while IFS= read -r line; do dirs+=("$line"); done < <(compgen -d -- "$cur")
        local files=()
        if [[ -n "$ext_pattern" ]]; then
            local f
            while IFS= read -r f; do
                for ext in "${lines[@]}"; do
                    ext="${ext%%$'\t'*}"
                    if [[ "$f" == *."$ext" ]]; then
                        files+=("$f")
                        break
                    fi
                done
            done < <(compgen -f -- "$cur")
        fi
        COMPREPLY=("${dirs[@]}" "${files[@]}")
        return
    fi

    local item
    for item in "${lines[@]}"; do
        item="${item%%$'\t'*}"
        [[ -n "$item" ]] && COMPREPLY+=("$item")
    done

    if (( ${#COMPREPLY[@]} == 0 && !(directive & 4) )); then
        compopt -o default 2>/dev/null
    fi
}

complete -F __showme_complete showme
`

const zshCompletionScript = `#compdef showme
# zsh completion for showme

_showme() {
    local -a args completions descriptions
    local out directive=0 line val desc

    args=("${words[@]:1:$((CURRENT-1))}")
    if (( CURRENT > ${#words[@]} )); then
        args+=("")
    fi

    out="$(showme __complete "${args[@]}" 2>/dev/null)" || return

    local -a lines
    lines=("${(@f)out}")
    if (( ${#lines[@]} > 0 )) && [[ "${lines[-1]}" == :* ]]; then
        directive="${lines[-1]#:}"
        lines=("${lines[@]:0:-1}")
    fi

    if (( directive & 16 )); then
        _files -/
        return
    fi

    if (( directive & 8 )); then
        local -a exts
        for line in "${lines[@]}"; do
            val="${line%%$'\t'*}"
            [[ -n "$val" ]] && exts+=("*.${val}")
        done
        if (( ${#exts[@]} > 0 )); then
            _files -g "${(j: :)exts}"
        else
            _files
        fi
        return
    fi

    for line in "${lines[@]}"; do
        [[ -z "$line" ]] && continue
        if [[ "$line" == *$'\t'* ]]; then
            val="${line%%$'\t'*}"
            desc="${line#*$'\t'}"
            descriptions+=("${val//:/\\:}:${desc}")
        else
            descriptions+=("${line//:/\\:}")
        fi
    done

    if (( ${#descriptions[@]} > 0 )); then
        _describe -t showme-completions 'showme' descriptions
    elif (( !(directive & 4) )); then
        _files
    fi
}

if [ "$funcstack[1]" = "_showme" ]; then
    _showme "$@"
else
    compdef _showme showme
fi
`

const fishCompletionScript = `# fish completion for showme

function __showme_complete
    set -l cmd (commandline -opc)
    set -l cur (commandline -ct)
    set -l args $cmd[2..-1] "$cur"

    set -l lines (showme __complete $args 2>/dev/null)
    if test (count $lines) -eq 0
        return
    end

    set -l directive 0
    if string match -qr '^:[0-9]+$' -- $lines[-1]
        set directive (string sub -s 2 -- $lines[-1])
        set lines $lines[1..-2]
    end

    if test "$directive" -eq 16
        __fish_complete_directories "$cur"
        return
    end

    if test "$directive" -eq 8
        set -l exts
        for line in $lines
            set -l ext (string split -m1 \t -- $line)[1]
            if test -n "$ext"
                set exts $exts $ext
            end
        end
        __fish_complete_directories "$cur"
        for f in (__fish_complete_path "$cur")
            for ext in $exts
                if string match -qi "*.$ext" -- $f
                    echo $f
                    break
                end
            end
        end
        return
    end

    if test (count $lines) -gt 0
        printf '%s\n' $lines
    else if test "$directive" -eq 0
        __fish_complete_path "$cur"
    end
end

complete -c showme -f -a '(__showme_complete)'
`

const powershellCompletionScript = `# PowerShell completion for showme

Register-ArgumentCompleter -Native -CommandName showme -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)

    $tokens = @()
    $elements = $commandAst.CommandElements
    for ($i = 1; $i -lt $elements.Count; $i++) {
        $text = $elements[$i].Extent.Text
        if ($elements[$i].Extent.EndOffset -lt $cursorPosition) {
            $tokens += $text
        }
    }
    $tokens += $wordToComplete

    $lines = & showme __complete @tokens 2>$null
    if (-not $lines) { return }

    $directive = 0
    if ($lines[-1] -match '^:(\d+)$') {
        $directive = [int]$Matches[1]
        if ($lines.Count -gt 1) {
            $lines = $lines[0..($lines.Count - 2)]
        } else {
            $lines = @()
        }
    }

    if (($directive -band 16) -ne 0) {
        Get-ChildItem -Directory -Path "$wordToComplete*" -ErrorAction SilentlyContinue | ForEach-Object {
            [System.Management.Automation.CompletionResult]::new($_.Name, $_.Name, 'ParameterValue', $_.FullName)
        }
        return
    }

    foreach ($line in $lines) {
        if ([string]::IsNullOrWhiteSpace($line)) { continue }
        $parts = $line -split "` + "`" + `t", 2
        $val = $parts[0]
        $desc = if ($parts.Count -gt 1) { $parts[1] } else { $val }
        [System.Management.Automation.CompletionResult]::new($val, $val, 'ParameterValue', $desc)
    }
}
`
