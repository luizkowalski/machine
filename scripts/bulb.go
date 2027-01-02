package main

import (
	"fmt"
	"os"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	white  = lipgloss.Color("#FAFAFA")
	purple = lipgloss.Color("#7D56F4")

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(white).
			Background(purple).
			Padding(0, 2).
			MarginBottom(1)

	statusStyle  = lipgloss.NewStyle().Foreground(white).PaddingLeft(2)
	spinnerStyle = lipgloss.NewStyle().Foreground(purple)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#F27E8D"))
	onStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#73F59F")).Bold(true)
	offStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5555")).Bold(true)
	arrowStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#5CADF0")).Bold(true)
)

type phase int

const (
	checking phase = iota
	switching
	switched
)

type model struct {
	spinner spinner.Model
	phase   phase
	wasOn   bool
	err     error
}

type (
	checkedMsg  struct{ on bool }
	switchedMsg struct{}
	errMsg      struct{ err error }
)

func check() tea.Msg {
	on, err := isOn()
	if err != nil {
		return errMsg{err}
	}
	return checkedMsg{on}
}

func switchTo(on bool) tea.Cmd {
	return func() tea.Msg {
		if err := setOn(on); err != nil {
			return errMsg{err}
		}
		return switchedMsg{}
	}
}

func newModel() model {
	return model{spinner: spinner.New(
		spinner.WithSpinner(spinner.Dot),
		spinner.WithStyle(spinnerStyle),
	)}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, check)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case checkedMsg:
		m.phase = switching
		m.wasOn = msg.on
		return m, switchTo(!msg.on)

	case switchedMsg:
		m.phase = switched
		return m, tea.Quit

	case errMsg:
		m.err = msg.err
		return m, tea.Quit
	}

	return m, nil
}

func (m model) View() tea.View {
	title := titleStyle.Render("💡 Smart Bulb Controller 💡")
	if m.err != nil {
		return tea.NewView(fmt.Sprintf("%s\n\n%s\n\n", title, errorStyle.Render(fmt.Sprintf("Error: %v", m.err))))
	}
	return tea.NewView(fmt.Sprintf("%s\n\n%s\n", title, statusStyle.Render(m.status())))
}

func (m model) status() string {
	before, arrow, after := stateLabel(m.wasOn), arrowStyle.Render("→"), stateLabel(!m.wasOn)

	switch m.phase {
	case switching:
		return fmt.Sprintf("%s Current state: %s %s Changing to: %s", m.spinner.View(), before, arrow, after)
	case switched:
		return fmt.Sprintf("Changed state from %s %s %s", before, arrow, after)
	default:
		return fmt.Sprintf("%s Checking bulb status...", m.spinner.View())
	}
}

func stateLabel(on bool) string {
	if on {
		return onStyle.Render("ON")
	}
	return offStyle.Render("OFF")
}

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Printf("Error running program: %v\n", err)
		os.Exit(1)
	}
}
