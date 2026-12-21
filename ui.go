package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

type colorMode int

const (
	colorAuto colorMode = iota
	colorAlways
	colorNever
)

func parseColorMode(value string) (colorMode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto":
		return colorAuto, nil
	case "always", "true", "yes", "1":
		return colorAlways, nil
	case "never", "false", "no", "0":
		return colorNever, nil
	default:
		return colorAuto, fmt.Errorf("Invalid --color value %q: expected auto, always, or never", value)
	}
}

type terminalCaps struct {
	stdoutTTY    bool
	stderrTTY    bool
	outProfile   colorprofile.Profile
	errProfile   colorprofile.Profile
	osc8         bool
	osc94        bool
	unicode      bool
	terminalName string
}

func detectTerminalCaps(mode colorMode, env []string) terminalCaps {
	get := func(key string) string {
		prefix := key + "="
		for _, item := range env {
			if strings.HasPrefix(item, prefix) {
				return item[len(prefix):]
			}
		}
		return ""
	}
	has := func(key string) bool {
		prefix := key + "="
		for _, item := range env {
			if strings.HasPrefix(item, prefix) {
				return true
			}
		}
		return false
	}

	stdoutTTY := term.IsTerminal(os.Stdout.Fd())
	stderrTTY := term.IsTerminal(os.Stderr.Fd())
	termVal := strings.ToLower(get("TERM"))
	termProg := strings.ToLower(get("TERM_PROGRAM"))
	colorTerm := strings.ToLower(get("COLORTERM"))

	// Detect human-readable terminal name and modern capabilities (Ghostty, Kitty, WezTerm, etc.).
	name := detectTerminalName(get)
	isGhostty := termProg == "ghostty" || get("GHOSTTY_RESOURCES_DIR") != "" || strings.Contains(termVal, "ghostty")
	isKitty := get("KITTY_WINDOW_ID") != "" || strings.Contains(termVal, "kitty")
	isWezTerm := termProg == "wezterm" || get("WEZTERM_EXECUTABLE") != ""
	isITerm := termProg == "iterm.app" || get("ITERM_SESSION_ID") != ""
	isWT := get("WT_SESSION") != ""
	isConEmu := get("ConEmuPID") != ""
	isAlacritty := strings.Contains(termVal, "alacritty") || termProg == "alacritty"
	isFoot := strings.HasPrefix(termVal, "foot")
	isKonsole := get("KONSOLE_VERSION") != ""
	isVSCode := termProg == "vscode"
	isRio := termProg == "rio"
	isVTE := vteVersion(get("VTE_VERSION")) >= 5000
	isDumb := termVal == "dumb"

	// Determine color profiles for stdout and stderr.
	var outProfile, errProfile colorprofile.Profile
	switch mode {
	case colorNever:
		outProfile = colorprofile.NoTTY
		errProfile = colorprofile.NoTTY
	case colorAlways:
		p := colorprofile.Env(env)
		if p < colorprofile.ANSI {
			p = colorprofile.TrueColor
		}
		outProfile = p
		errProfile = p
	default:
		outProfile = detectStreamProfile(os.Stdout, stdoutTTY, isGhostty, isDumb, env, get, has)
		errProfile = detectStreamProfile(os.Stderr, stderrTTY, isGhostty, isDumb, env, get, has)
	}

	// OSC 8 hyperlinks: supported by Ghostty, Kitty, WezTerm, iTerm2, Windows Terminal,
	// Alacritty (>=0.11), Foot, Konsole, VS Code, Rio, modern VTE, and truecolor terminals.
	osc8Capable := !isDumb && (isGhostty || isKitty || isWezTerm || isITerm || isWT ||
		isAlacritty || isFoot || isKonsole || isVSCode || isRio || isVTE ||
		colorTerm == "truecolor" || colorTerm == "24bit")

	// OSC 9;4 progress bar: natively supported by Ghostty, Windows Terminal, ConEmu, and iTerm2 (3.6+).
	osc94Capable := !isDumb && (isGhostty || isWT || isConEmu) && get("TMUX") == ""

	// Unicode support check.
	unicode := !isDumb
	if runtime.GOOS != "windows" {
		locale := strings.ToUpper(firstNonEmpty(get("LC_ALL"), get("LC_CTYPE"), get("LANG")))
		if locale == "C" || locale == "POSIX" {
			unicode = false
		}
	}

	return terminalCaps{
		stdoutTTY:    stdoutTTY,
		stderrTTY:    stderrTTY,
		outProfile:   outProfile,
		errProfile:   errProfile,
		osc8:         osc8Capable,
		osc94:        osc94Capable,
		unicode:      unicode,
		terminalName: name,
	}
}

func detectStreamProfile(f *os.File, isTTY, isGhostty, isDumb bool, env []string, get func(string) string, has func(string) bool) colorprofile.Profile {
	if isDumb {
		return colorprofile.NoTTY
	}
	if has("NO_COLOR") && get("NO_COLOR") != "" {
		return colorprofile.NoTTY
	}
	if v := get("CLICOLOR_FORCE"); v != "" && v != "0" {
		p := colorprofile.Env(env)
		if p < colorprofile.ANSI {
			return colorprofile.TrueColor
		}
		return p
	}
	if v := get("FORCE_COLOR"); v != "" && v != "0" {
		p := colorprofile.Env(env)
		if p < colorprofile.ANSI {
			return colorprofile.TrueColor
		}
		return p
	}
	if get("CLICOLOR") == "0" {
		return colorprofile.NoTTY
	}
	if !isTTY {
		return colorprofile.NoTTY
	}
	p := colorprofile.Detect(f, env)
	if isGhostty && p < colorprofile.TrueColor {
		return colorprofile.TrueColor
	}
	return p
}

func detectTerminalName(get func(string) string) string {
	termVal := get("TERM")
	lowerTerm := strings.ToLower(termVal)
	prog := get("TERM_PROGRAM")
	lowerProg := strings.ToLower(prog)

	switch {
	case lowerProg == "ghostty" || get("GHOSTTY_RESOURCES_DIR") != "" || strings.Contains(lowerTerm, "ghostty"):
		return "Ghostty"
	case get("KITTY_WINDOW_ID") != "" || strings.Contains(lowerTerm, "kitty"):
		return "Kitty"
	case lowerProg == "wezterm" || get("WEZTERM_EXECUTABLE") != "":
		return "WezTerm"
	case lowerProg == "iterm.app" || get("ITERM_SESSION_ID") != "":
		return "iTerm2"
	case get("WT_SESSION") != "":
		return "Windows Terminal"
	case lowerProg == "vscode":
		return "VS Code"
	case strings.Contains(lowerTerm, "alacritty") || lowerProg == "alacritty":
		return "Alacritty"
	case strings.HasPrefix(lowerTerm, "foot"):
		return "Foot"
	case get("KONSOLE_VERSION") != "":
		return "Konsole"
	case lowerProg == "apple_terminal":
		return "Apple Terminal"
	case prog != "":
		return prog
	case termVal != "":
		return termVal
	default:
		return "unknown"
	}
}

func vteVersion(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return n
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// hintError carries an optional actionable hint printed beneath an error message.
type hintError struct {
	err  error
	hint string
}

func (e hintError) Error() string { return e.err.Error() }
func (e hintError) Unwrap() error { return e.err }

func withHint(err error, hint string) error {
	if err == nil || hint == "" {
		return err
	}
	return hintError{err: err, hint: hint}
}

type cliIcons struct {
	ok    string
	fail  string
	warn  string
	info  string
	step  string
	arrow string
	dot   string
	bullet string
	frames []string
}

func newIcons(unicode bool) cliIcons {
	if !unicode {
		return cliIcons{
			ok:     "[OK]",
			fail:   "[ER]",
			warn:   "[!!]",
			info:   "[ii]",
			step:   ">",
			arrow:  "->",
			dot:    "|",
			bullet: "[--]",
			frames: []string{"-", "\\", "|", "/"},
		}
	}
	return cliIcons{
		ok:     "✓",
		fail:   "✗",
		warn:   "⚠",
		info:   "ℹ",
		step:   "▸",
		arrow:  "→",
		dot:    "·",
		bullet: "•",
		frames: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	}
}

type cliStyles struct {
	brand   lipgloss.Style
	badge   lipgloss.Style
	heading lipgloss.Style
	command lipgloss.Style
	flag    lipgloss.Style
	arg     lipgloss.Style
	success lipgloss.Style
	warn    lipgloss.Style
	err     lipgloss.Style
	info    lipgloss.Style
	muted   lipgloss.Style
	strong  lipgloss.Style
	path    lipgloss.Style
	url     lipgloss.Style
	code    lipgloss.Style
}

func newCLIStyles() cliStyles {
	return cliStyles{
		brand:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#38BDF8")),
		badge:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#0F172A")).Background(lipgloss.Color("#38BDF8")).Padding(0, 1),
		heading: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#A78BFA")),
		command: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#38BDF8")),
		flag:    lipgloss.NewStyle().Foreground(lipgloss.Color("#34D399")),
		arg:     lipgloss.NewStyle().Foreground(lipgloss.Color("#FBBF24")),
		success: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#34D399")),
		warn:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FBBF24")),
		err:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FB7185")),
		info:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#60A5FA")),
		muted:   lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8")),
		strong:  lipgloss.NewStyle().Bold(true),
		path:    lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")),
		url:     lipgloss.NewStyle().Underline(true).Foreground(lipgloss.Color("#38BDF8")),
		code:    lipgloss.NewStyle().Foreground(lipgloss.Color("#E2E8F0")),
	}
}

type cliUI struct {
	caps    terminalCaps
	icons   cliIcons
	styles  cliStyles
	mode    colorMode
	quiet   bool
	verbose bool
	out     io.Writer
	errOut  io.Writer
	mu      sync.Mutex
	active  *spinner
}

var ui = newCLIUI(colorAuto, false, false)

func newCLIUI(mode colorMode, quiet, verbose bool) *cliUI {
	caps := detectTerminalCaps(mode, os.Environ())
	return &cliUI{
		caps:    caps,
		icons:   newIcons(caps.unicode),
		styles:  newCLIStyles(),
		mode:    mode,
		quiet:   quiet,
		verbose: verbose,
		out:     os.Stdout,
		errOut:  os.Stderr,
	}
}

func (u *cliUI) stdoutColor() bool {
	return u.caps.outProfile > colorprofile.ASCII
}

func (u *cliUI) stderrColor() bool {
	return u.caps.errProfile > colorprofile.ASCII
}

func (u *cliUI) showLogs() bool {
	return !u.quiet && (u.caps.stderrTTY || u.verbose)
}

func (u *cliUI) outWriter() io.Writer {
	if !u.stdoutColor() {
		return u.out
	}
	return &colorprofile.Writer{Forward: u.out, Profile: u.caps.outProfile}
}

func (u *cliUI) errWriter() io.Writer {
	if !u.stderrColor() {
		return u.errOut
	}
	return &colorprofile.Writer{Forward: u.errOut, Profile: u.caps.errProfile}
}

func (u *cliUI) styleOut(st lipgloss.Style, text string) string {
	if !u.stdoutColor() {
		return text
	}
	return st.Render(text)
}

func (u *cliUI) styleErr(st lipgloss.Style, text string) string {
	if !u.stderrColor() {
		return text
	}
	return st.Render(text)
}

// Link wraps label in an OSC 8 hyperlink when the target stream supports it.
func (u *cliUI) Link(label, targetURL string, toStderr bool) string {
	if targetURL == "" || !u.caps.osc8 {
		return label
	}
	if toStderr {
		if !u.caps.stderrTTY || !u.stderrColor() {
			return label
		}
	} else {
		if !u.caps.stdoutTTY || !u.stdoutColor() {
			return label
		}
	}
	return ansi.SetHyperlink(targetURL) + label + ansi.ResetHyperlink()
}

// FileLink turns a filesystem path into a clickable OSC 8 file:// link when supported.
func (u *cliUI) FileLink(path string, toStderr bool) string {
	return u.Link(path, fileURL(path), toStderr)
}

// Progress emits an OSC 9;4 progress bar sequence on Ghostty / Windows Terminal.
// state: 0=clear, 1=normal, 2=error, 3=indeterminate.
func (u *cliUI) Progress(state, percent int) {
	if !u.caps.osc94 || !u.caps.stderrTTY || u.quiet {
		return
	}
	percent = max(0, min(100, percent))
	fmt.Fprintf(u.errOut, "\x1b]9;4;%d;%d\x1b\\", state, percent)
}

func (u *cliUI) ClearProgress() {
	u.Progress(0, 0)
}

// Cleanup stops any active spinner and resets terminal progress state (safe for signal handlers).
func (u *cliUI) Cleanup() {
	u.mu.Lock()
	sp := u.active
	u.mu.Unlock()
	if sp != nil {
		sp.Stop()
	}
	u.ClearProgress()
}

func (u *cliUI) writeErrLine(line string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	fmt.Fprintln(u.errWriter(), line)
}

func (u *cliUI) Step(action, detail string) {
	if !u.showLogs() {
		return
	}
	icon := u.styleErr(u.styles.info, u.icons.step)
	msg := u.styleErr(u.styles.strong, action)
	if detail != "" {
		msg += " " + u.styleErr(u.styles.muted, detail)
	}
	u.writeErrLine(icon + " " + msg)
}

func (u *cliUI) Verbose(action, detail string) {
	if !u.verbose || u.quiet {
		return
	}
	ts := u.styleErr(u.styles.muted, time.Now().Format("15:04:05.000"))
	icon := u.styleErr(u.styles.muted, u.icons.bullet)
	msg := u.styleErr(u.styles.code, action)
	if detail != "" {
		msg += " " + u.styleErr(u.styles.muted, detail)
	}
	u.writeErrLine(ts + " " + icon + " " + msg)
}

func (u *cliUI) Success(action, detail string, elapsed time.Duration) {
	if !u.showLogs() {
		return
	}
	icon := u.styleErr(u.styles.success, u.icons.ok)
	parts := []string{icon, u.styleErr(u.styles.strong, action)}
	if detail != "" {
		parts = append(parts, u.styleErr(u.styles.muted, u.icons.dot), u.styleErr(u.styles.muted, detail))
	}
	if elapsed > 0 {
		parts = append(parts, u.styleErr(u.styles.muted, "("+formatDuration(elapsed)+")"))
	}
	u.writeErrLine(strings.Join(parts, " "))
}

func (u *cliUI) Info(action, detail string) {
	if !u.showLogs() {
		return
	}
	icon := u.styleErr(u.styles.info, u.icons.info)
	line := icon + " " + action
	if detail != "" {
		line += " " + u.styleErr(u.styles.muted, detail)
	}
	u.writeErrLine(line)
}

func (u *cliUI) Warn(message string) {
	if u.quiet {
		return
	}
	icon := u.styleErr(u.styles.warn, u.icons.warn)
	u.writeErrLine(icon + " " + u.styleErr(u.styles.warn, "warning:") + " " + message)
}

func (u *cliUI) Error(err error) {
	if err == nil {
		return
	}
	u.Cleanup()
	var hinted hintError
	hasHint := errors.As(err, &hinted)
	msg := err.Error()
	if !u.stderrColor() {
		fmt.Fprintln(u.errOut, "showme:", msg)
		if hasHint {
			fmt.Fprintln(u.errOut, "hint:", hinted.hint)
		}
		return
	}
	icon := u.styleErr(u.styles.err, u.icons.fail)
	prefix := u.styleErr(u.styles.err, "error:")
	u.writeErrLine(icon + " " + prefix + " " + msg)
	if hasHint {
		u.writeErrLine("  " + u.styleErr(u.styles.info, u.icons.arrow) + " " + u.styleErr(u.styles.muted, hinted.hint))
	}
}

func (u *cliUI) VerdictBadge(verdict string, toStderr bool) string {
	styleFn := u.styleOut
	if toStderr {
		styleFn = u.styleErr
	}
	label := strings.ToUpper(verdict)
	if label == "" {
		label = "UNVERIFIED"
	}
	switch strings.ToLower(verdict) {
	case "verified", "passed", "pass":
		return styleFn(u.styles.success, label)
	case "failed", "fail":
		return styleFn(u.styles.err, label)
	case "partial", "warn", "warning":
		return styleFn(u.styles.warn, label)
	default:
		return styleFn(u.styles.muted, label)
	}
}

func (u *cliUI) HTTPRequest(method string, status int, route string, elapsed time.Duration) {
	if !u.showLogs() {
		return
	}
	ts := u.styleErr(u.styles.muted, time.Now().Format("15:04:05"))
	methodStyled := u.styleErr(u.styles.info, fmt.Sprintf("%-4s", method))
	statusStyle := u.styles.success
	switch {
	case status >= 500:
		statusStyle = u.styles.err
	case status >= 400:
		statusStyle = u.styles.warn
	case status >= 300:
		statusStyle = u.styles.info
	}
	statusStyled := u.styleErr(statusStyle, strconv.Itoa(status))
	dur := u.styleErr(u.styles.muted, formatDuration(elapsed))
	u.writeErrLine(fmt.Sprintf("%s %s %s %s %s", ts, methodStyled, statusStyled, route, dur))
}

func formatDuration(d time.Duration) string {
	switch {
	case d < time.Millisecond:
		return fmt.Sprintf("%dµs", d.Microseconds())
	case d < time.Second:
		return fmt.Sprintf("%dms", d.Milliseconds())
	case d < time.Minute:
		return fmt.Sprintf("%.2fs", d.Seconds())
	default:
		m := int(d / time.Minute)
		s := (d % time.Minute).Seconds()
		return fmt.Sprintf("%dm%.1fs", m, s)
	}
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// spinner renders an animated progress indicator on interactive stderr terminals,
// with OSC 9;4 progress bar integration for Ghostty/Windows Terminal.
type spinner struct {
	ui      *cliUI
	start   time.Time
	mu      sync.Mutex
	label   string
	stopped bool
	animate bool
	stopCh  chan struct{}
	doneCh  chan struct{}
}

func (u *cliUI) StartSpinner(label string) *spinner {
	sp := &spinner{
		ui:    u,
		start: time.Now(),
		label: label,
	}
	if u.quiet {
		return sp
	}
	if u.verbose {
		u.Verbose(label, "")
		return sp
	}
	if !u.caps.stderrTTY || !u.caps.unicode {
		return sp
	}
	sp.animate = true
	sp.stopCh = make(chan struct{})
	sp.doneCh = make(chan struct{})

	u.mu.Lock()
	u.active = sp
	u.mu.Unlock()

	u.Progress(3, 0) // indeterminate progress in Ghostty / Windows Terminal
	go sp.loop()
	return sp
}

func (s *spinner) loop() {
	defer close(s.doneCh)
	frames := s.ui.icons.frames
	idx := 0
	s.renderFrame(frames[idx])
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			s.clearLine()
			return
		case <-ticker.C:
			idx = (idx + 1) % len(frames)
			s.renderFrame(frames[idx])
		}
	}
}

func (s *spinner) renderFrame(frame string) {
	s.mu.Lock()
	label := s.label
	elapsed := time.Since(s.start)
	s.mu.Unlock()

	icon := s.ui.styleErr(s.ui.styles.brand, frame)
	msg := s.ui.styleErr(s.ui.styles.strong, label)
	suffix := ""
	if elapsed >= 250*time.Millisecond {
		suffix = " " + s.ui.styleErr(s.ui.styles.muted, formatDuration(elapsed))
	}
	s.ui.mu.Lock()
	fmt.Fprintf(s.ui.errWriter(), "\r\x1b[2K%s %s%s", icon, msg, suffix)
	s.ui.mu.Unlock()
}

func (s *spinner) clearLine() {
	s.ui.mu.Lock()
	fmt.Fprint(s.ui.errOut, "\r\x1b[2K")
	s.ui.mu.Unlock()
}

func (s *spinner) Update(label string) {
	s.mu.Lock()
	s.label = label
	s.mu.Unlock()
	if s.ui.verbose && !s.ui.quiet {
		s.ui.Verbose(label, "")
	}
}

func (s *spinner) Stop() {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return
	}
	s.stopped = true
	animate := s.animate
	s.mu.Unlock()

	if animate {
		close(s.stopCh)
		<-s.doneCh
		s.ui.mu.Lock()
		if s.ui.active == s {
			s.ui.active = nil
		}
		s.ui.mu.Unlock()
		s.ui.ClearProgress()
	}
}

func (s *spinner) Done(action, detail string) {
	elapsed := time.Since(s.start)
	s.Stop()
	s.ui.Success(action, detail, elapsed)
}

func (s *spinner) Fail(action, detail string) {
	elapsed := time.Since(s.start)
	s.Stop()
	if !s.ui.showLogs() {
		return
	}
	icon := s.ui.styleErr(s.ui.styles.err, s.ui.icons.fail)
	parts := []string{icon, s.ui.styleErr(s.ui.styles.strong, action)}
	if detail != "" {
		parts = append(parts, s.ui.styleErr(s.ui.styles.muted, s.ui.icons.dot), s.ui.styleErr(s.ui.styles.err, detail))
	}
	parts = append(parts, s.ui.styleErr(s.ui.styles.muted, "("+formatDuration(elapsed)+")"))
	s.ui.writeErrLine(strings.Join(parts, " "))
}
