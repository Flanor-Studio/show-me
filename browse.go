package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

type reportListItem struct {
	title, detail, summary, search, path, verdict string
}

func (r reportListItem) Title() string       { return r.title }
func (r reportListItem) Description() string { return r.detail }
func (r reportListItem) FilterValue() string { return r.search }

func terminalText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return ' '
		}
		return r
	}, ansi.Strip(s))
}

func browseReports(root string, asJSON bool) error {
	entries, err := loadReportEntries(root)
	if err != nil {
		return err
	}
	if asJSON {
		type reportSummary struct {
			Title     string `json:"title"`
			Summary   string `json:"summary"`
			CreatedAt string `json:"createdAt"`
			Branch    string `json:"branch"`
			Verdict   string `json:"verdict"`
			Path      string `json:"path"`
		}
		reports := make([]reportSummary, 0, len(entries))
		for _, entry := range entries {
			reports = append(reports, reportSummary{
				Title: entry.Title, Summary: entry.Summary, CreatedAt: entry.CreatedAt,
				Branch: entry.Branch, Verdict: entry.Stats.Verdict, Path: entry.path,
			})
		}
		return json.NewEncoder(ui.out).Encode(reports)
	}
	if len(entries) == 0 {
		msg := "No reports yet. Run showme render <report.yaml> to create one."
		if ui.stdoutColor() {
			msg = ui.styles.info.Render(ui.icons.info) + " " + msg
		}
		_, err := fmt.Fprintln(ui.outWriter(), msg)
		return err
	}
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return errors.New("showme browse requires an interactive terminal. Use showme browse --json for report data")
	}
	_, err = tea.NewProgram(newReportBrowser(root, entries)).Run()
	return err
}

type reportBrowser struct {
	root    string
	reports list.Model
	preview viewport.Model
	shown   string
	status  string
	width   int
	height  int
}

type reportOpened struct{ err error }
type hubRefreshed struct {
	entries []hubEntry
	err     error
}

func buildReportListItems(entries []hubEntry) []list.Item {
	items := make([]list.Item, 0, len(entries))
	for _, entry := range entries {
		date, _, _ := strings.Cut(entry.CreatedAt, "T")
		detail := strings.Join(nonempty(date, entry.Branch, entry.Stats.Verdict), " · ")
		items = append(items, reportListItem{
			title:   strings.Join(strings.Fields(terminalText(entry.Title)), " "),
			detail:  strings.Join(strings.Fields(terminalText(detail)), " "),
			summary: strings.TrimSpace(terminalText(entry.Summary)),
			search:  terminalText(entry.Search),
			path:    entry.path,
			verdict: strings.TrimSpace(terminalText(entry.Stats.Verdict)),
		})
	}
	return items
}

func newReportBrowser(root string, entries []hubEntry) reportBrowser {
	delegate := list.NewDefaultDelegate()
	delegate.SetSpacing(0)
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(lipgloss.Color("#38BDF8")).
		BorderLeftForeground(lipgloss.Color("#38BDF8"))
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(lipgloss.Color("#94A3B8")).
		BorderLeftForeground(lipgloss.Color("#38BDF8"))

	reports := list.New(buildReportListItems(entries), delegate, 0, 0)
	reports.Title = "Show Me Reports"
	reports.Styles.Title = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#0F172A")).
		Background(lipgloss.Color("#38BDF8")).
		Padding(0, 1)
	reports.SetStatusBarItemName("report", "reports")
	reports.SetShowHelp(false)
	reports.DisableQuitKeybindings()

	preview := viewport.New()
	preview.SoftWrap = true
	return reportBrowser{root: root, reports: reports, preview: preview}
}

func (m reportBrowser) Init() tea.Cmd { return nil }

func (m reportBrowser) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.preview.SetWidth(max(1, msg.Width-4))
		m.preview.SetHeight(max(1, msg.Height/3-2))
		m.reports.SetSize(msg.Width, max(1, msg.Height-m.preview.Height()-4))
	case reportOpened:
		m.status = "Opened report"
		if msg.err != nil {
			m.status = "Could not open report: " + terminalText(msg.err.Error())
		}
	case hubRefreshed:
		if msg.err != nil {
			m.status = "Refresh failed: " + terminalText(msg.err.Error())
		} else {
			m.reports.SetItems(buildReportListItems(msg.entries))
			m.shown = ""
			m.status = fmt.Sprintf("Refreshed (%d reports)", len(msg.entries))
		}
	case tea.KeyPressMsg:
		if msg.Keystroke() == "ctrl+c" {
			return m, tea.Quit
		}
		if !m.reports.SettingFilter() {
			switch msg.Keystroke() {
			case "q":
				return m, tea.Quit
			case "pgup", "K":
				m.preview.PageUp()
				return m, nil
			case "pgdown", "J":
				m.preview.PageDown()
				return m, nil
			case "r":
				m.status = "Refreshing hub…"
				root := m.root
				return m, func() tea.Msg {
					if _, _, err := rebuildHub(root); err != nil {
						return hubRefreshed{err: err}
					}
					entries, err := loadReportEntries(root)
					return hubRefreshed{entries: entries, err: err}
				}
			case "enter":
				if item, ok := m.reports.SelectedItem().(reportListItem); ok {
					m.status = "Opening report…"
					return m, func() tea.Msg { return reportOpened{openTarget(item.path)} }
				}
			}
		}
	}
	var cmd tea.Cmd
	m.reports, cmd = m.reports.Update(msg)
	item, _ := m.reports.SelectedItem().(reportListItem)
	if item.path != m.shown && m.width > 0 {
		summary := item.summary
		switch {
		case item.path == "":
			summary = "No matching reports."
		case summary == "":
			summary = "This report has no summary."
		}
		if item.path != "" {
			summary += "\n\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("#7DD3FC")).Render(item.path)
		}
		m.preview.SetContent(summary)
		m.preview.GotoTop()
		m.shown = item.path
	}
	return m, cmd
}

func (m reportBrowser) View() tea.View {
	view := tea.NewView("")
	view.AltScreen = true
	if m.width == 0 {
		return view
	}
	if m.width < 24 || m.height < 12 {
		view.SetContent(ansi.Truncate("Resize terminal · Ctrl+C quit", m.width, "…"))
		return view
	}
	help := "↑/↓ select  / filter  Esc clear  PgUp/PgDn preview  r refresh  Enter open  q quit"
	if m.reports.SettingFilter() {
		help = "Enter apply filter   Esc cancel"
	}
	item, _ := m.reports.SelectedItem().(reportListItem)
	parts := []string{"Summary"}
	if item.verdict != "" {
		parts = append(parts, strings.ToUpper(item.verdict))
	}
	if m.status != "" {
		parts = append(parts, m.status)
	}
	headingText := ansi.Truncate(strings.Join(parts, " · "), m.preview.Width(), "…")
	headingStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#A78BFA"))
	switch strings.ToLower(item.verdict) {
	case "verified":
		headingStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#34D399"))
	case "failed":
		headingStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FB7185"))
	case "partial":
		headingStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FBBF24"))
	}
	heading := headingStyle.Render(headingText)
	panel := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#475569")).
		Padding(0, 1).
		Render(heading + "\n" + m.preview.View())
	helpLine := lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8")).Render(ansi.Truncate(help, m.width, "…"))
	view.SetContent(lipgloss.JoinVertical(lipgloss.Left, m.reports.View(), panel, helpLine))
	return view
}
