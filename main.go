package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type procStat struct {
	name string
	pid  string
	in   int64
	out  int64
}

type snapshotMsg struct {
	procs []procStat
	err   error
}

type model struct {
	table  table.Model
	procs  []procStat
	err    error
	ready  bool
	width  int
	height int
}

func splitNamePid(raw string) (string, string) {
	idx := strings.LastIndex(raw, ".")
	if idx == -1 {
		return raw, ""
	}
	return raw[:idx], raw[idx+1:]
}

func parseLine(line string) (procStat, bool) {
	fields := strings.Split(line, ",")
	if len(fields) < 3 || fields[0] == "" {
		return procStat{}, false
	}
	in, err1 := strconv.ParseInt(fields[1], 10, 64)
	out, err2 := strconv.ParseInt(fields[2], 10, 64)
	if err1 != nil || err2 != nil {
		return procStat{}, false
	}
	name, pid := splitNamePid(fields[0])
	return procStat{name: name, pid: pid, in: in, out: out}, true
}

func startNettop(snapshots chan<- snapshotMsg) {
	cmd := exec.Command("script", "-q", "/dev/null", "nettop", "-P", "-x", "-d", "-L", "0", "-J", "bytes_in,bytes_out", "-t", "external")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		snapshots <- snapshotMsg{err: err}
		return
	}
	if err := cmd.Start(); err != nil {
		snapshots <- snapshotMsg{err: err}
		return
	}

	scanner := bufio.NewScanner(stdout)
	var current []procStat
	sawHeader := false
	skipFirstSample := true

	flush := func() {
		if skipFirstSample {
			skipFirstSample = false
			current = nil
			return
		}
		batch := make([]procStat, len(current))
		copy(batch, current)
		snapshots <- snapshotMsg{procs: batch}
		current = nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, ",bytes_in") {
			if sawHeader {
				flush()
			}
			sawHeader = true
			continue
		}
		if ps, ok := parseLine(line); ok {
			current = append(current, ps)
		}
	}
	if sawHeader {
		flush()
	}
	if err := scanner.Err(); err != nil {
		snapshots <- snapshotMsg{err: err}
	}
}

func newModel(snapshots chan snapshotMsg) model {
	columns := []table.Column{
		{Title: "PID", Width: 8},
		{Title: "Process", Width: 28},
		{Title: "Down/s", Width: 12},
		{Title: "Up/s", Width: 12},
	}
	t := table.New(
		table.WithColumns(columns),
		table.WithFocused(false),
		table.WithHeight(20),
	)
	s := table.DefaultStyles()
	s.Header = s.Header.Bold(true).Foreground(lipgloss.Color("212"))
	s.Selected = s.Selected.Foreground(lipgloss.Color("229")).Background(lipgloss.Color("57"))
	t.SetStyles(s)

	return model{table: t}
}

func humanRate(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B/s", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB/s", float64(b)/float64(div), "KMGTPE"[exp])
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		}
	case snapshotMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, tea.Quit
		}
		m.ready = true
		m.procs = msg.procs
		sort.Slice(m.procs, func(i, j int) bool {
			return (m.procs[i].in + m.procs[i].out) > (m.procs[j].in + m.procs[j].out)
		})
		rows := make([]table.Row, 0, len(m.procs))
		for _, p := range m.procs {
			if p.in == 0 && p.out == 0 {
				continue
			}
			rows = append(rows, table.Row{p.pid, p.name, humanRate(p.in), humanRate(p.out)})
		}
		m.table.SetRows(rows)
	}
	return m, nil
}

func (m model) View() string {
	if m.err != nil {
		return fmt.Sprintf("error: %v\n", m.err)
	}
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212")).Render("netwatch-tui — process bandwidth monitor (q to quit)")
	if !m.ready {
		hint := lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render("nettopの初回サンプル取得中… 10秒ほどお待ちください")
		return lipgloss.JoinVertical(lipgloss.Left, title, "", hint)
	}
	return lipgloss.JoinVertical(lipgloss.Left, title, "", m.table.View())
}

func main() {
	snapshots := make(chan snapshotMsg, 8)
	go startNettop(snapshots)

	m := newModel(snapshots)
	p := tea.NewProgram(m)

	go func() {
		for {
			msg := <-snapshots
			p.Send(msg)
		}
	}()

	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
