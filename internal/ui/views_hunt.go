package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stonehub/hecksweeper/internal/constants"
	"github.com/stonehub/hecksweeper/internal/hunt"
)

var (
	huntRose   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ffffff")).Background(lipgloss.Color("#c81e1e"))
	huntFell   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ffffff")).Background(lipgloss.Color("#1f5fbf"))
	huntSnare  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ff66ff"))
	huntTrail  = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff7777"))
	huntDark   = lipgloss.NewStyle().Foreground(lipgloss.Color("#6a6a6a"))
	huntGlow   = lipgloss.Color("#3d2f00") // cells beside your light
	huntLight  = lipgloss.Color("#8a6a00") // your light
	huntCursor = lipgloss.Color("#00d7d7")

	huntPanel = lipgloss.NewStyle().Padding(0, 0, 0, 3).Width(42)
	huntText  = lipgloss.NewStyle().Foreground(lipgloss.Color("#bbbbbb"))
	huntHeart = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ff5555"))
	huntAlarm = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ff5555"))
)

func (m *Model) startHunt() {
	m.hunt = hunt.New(m.seed)
	m.runState = constants.RunStateHunt
}

func (m Model) handleHuntKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	h := m.hunt
	switch msg.String() {
	case "up", "k", "w":
		h.Move(0, -1)
	case "down", "j", "s":
		h.Move(0, 1)
	case "left", "h", "a":
		h.Move(-1, 0)
	case "right", "l", "d":
		h.Move(1, 0)
	case " ", "enter":
		h.Reveal()
	case "t":
		h.Snare()
	case ".", "e":
		h.Wait()
	case "f":
		h.Flag()
	case "r":
		m.seed++
		m.startHunt()
	case "q", "esc":
		m.hunt = nil
		m.runState = constants.RunStateTitle
	}
	return m, nil
}

func (m Model) renderHunt() string {
	return boardContainerStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render("SOMETHING MOVES"),
		"",
		lipgloss.JoinHorizontal(lipgloss.Top, m.huntBoard(), huntPanel.Render(m.huntSide())),
		helpStyle.Render("Arrows: move  Space: open  T: snare  E: listen  F: flag  R: new  Esc: quit"),
	))
}

func (m Model) huntBoard() string {
	h, g := m.hunt, m.glyphs
	edge := strings.Repeat(g.BorderHoriz, hunt.Width*2)
	rows := []string{borderStyle.Render(g.BorderTL + edge + g.BorderTR)}
	for y := 0; y < hunt.Height; y++ {
		row := borderStyle.Render(g.BorderVert)
		for x := 0; x < hunt.Width; x++ {
			row += m.huntCell(h.Board.GetIndex(x, y))
		}
		rows = append(rows, row+borderStyle.Render(g.BorderVert))
	}
	return strings.Join(append(rows, borderStyle.Render(g.BorderBL+edge+g.BorderBR)), "\n")
}

func (m Model) huntCell(i int) string {
	h, c := m.hunt, m.hunt.Board.Cells[i]
	over := h.State != hunt.Playing
	text, style := " ", huntDark

	switch {
	case over && i == h.Hunter():
		text, style = m.beast(), huntRose
	case over && m.onTrail(i):
		text, style = "*", huntTrail
	case c.HasMonster && (c.Revealed || over):
		text, style = m.glyphs.Monster, monsterCellStyle.UnsetWidth()
	case h.Set[i]:
		text, style = "^", huntSnare
	case c.Flagged:
		text, style = m.glyphs.Flagged, flaggedCellStyle.UnsetWidth()
	case !c.Revealed:
		text = m.glyphs.Hidden
	default:
		n := h.Number(i)
		if n > 0 {
			text = fmt.Sprint(n)
		}
		style = lipgloss.NewStyle().Foreground(GetThreatColor(n))
		if d := h.Changed[i]; d > 0 {
			style = huntRose
		} else if d < 0 {
			text, style = fmt.Sprint(n), huntFell
		}
	}

	if !over && h.Changed[i] == 0 {
		if i == h.Light {
			style = style.Background(huntLight)
		} else if h.Adjacent(i, h.Light) {
			style = style.Background(huntGlow)
		}
	}
	p := h.Board.GetPosition(i)
	if !over && p == h.Cursor {
		mark := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#000000")).Background(huntCursor)
		return style.Render(text) + mark.Render("<")
	}
	return style.Render(text + " ")
}

func (m Model) beast() string {
	if m.useUnicode {
		return "Ω"
	}
	return "@"
}

// onTrail is true for the last few places it stood, shown once the hunt is over.
func (m Model) onTrail(i int) bool {
	t := m.hunt.Trail
	for _, k := range t[max(0, len(t)-6):] {
		if k == i {
			return true
		}
	}
	return false
}

func (m Model) huntSide() string {
	h := m.hunt
	full, empty, wound := "♥ ", "· ", "✗ "
	if !m.useUnicode {
		full, empty, wound = "O ", ". ", "X "
	}
	meter := func(n, of int, mark string) string {
		return huntHeart.Render(strings.Repeat(mark, max(0, n))) + huntDark.Render(strings.Repeat(empty, max(0, of-n)))
	}
	lines := []string{
		huntText.Render("Hearts  ") + meter(h.Hearts, hunt.StartHearts, full),
		huntText.Render("Wounds  ") + meter(h.Wounds, hunt.WoundsToKill, wound),
		huntText.Render("Snares  ") + huntSnare.Render(strings.Repeat("^ ", h.Snares)),
		huntText.Render("Oil     ") + lipgloss.NewStyle().Foreground(lipgloss.Color("#ffcc33")).Render(strings.Repeat("| ", max(0, h.Oil))),
		huntText.Render(fmt.Sprintf("Safe cells left  %d", h.Board.RemainingSafe)),
		"",
		m.huntMessage(),
		"",
	}
	if h.State == hunt.Playing {
		lines = append(lines, huntText.Render(strings.Join([]string{
			"Mines never move. If a number changes,",
			"it is beside that cell (" + huntRose.Render("rose") + huntText.Render(") or just left (") + huntFell.Render("fell") + huntText.Render(")."),
			"It comes for your light. Snare where it",
			"will step, three times. Opening a cell",
			"fills your oil, but open every safe one",
			"and it escapes.",
		}, "\n")))
	} else {
		lines = append(lines, huntText.Render(fmt.Sprintf("Turn %d.  %s it, * where it had been.", h.Turn, m.beast())), "", huntText.Render("R: hunt again   Esc: title"))
	}
	return strings.Join(lines, "\n")
}

func (m Model) huntMessage() string {
	h := m.hunt
	switch h.State {
	case hunt.Killed:
		return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#00ff00")).Render("The third snare holds. It is dead.")
	case hunt.Dead:
		return huntAlarm.Render("It got you.")
	case hunt.Escaped:
		return huntAlarm.Render("No dark left to hunt in. It escaped.")
	}
	switch h.Last {
	case hunt.Snared:
		if h.Wounds == hunt.WoundsToKill-1 {
			return huntAlarm.Render("SNARED! It tears loose, furious. Next time it reaches your light, it won't wait.")
		}
		return huntAlarm.Render("SNARED! It tears loose and flees. It is faster now.")
	case hunt.Beside:
		return huntAlarm.Render("It is beside your light. Move the light or snare it NOW.")
	case hunt.WentDark:
		return huntAlarm.Render("Your light went out. It strikes, and is gone.")
	case hunt.Struck:
		return huntAlarm.Render("It strikes, and is gone.")
	case hunt.Opened:
		return huntAlarm.Render("You opened its hiding place. It strikes and flees.")
	case hunt.HitMine:
		return huntAlarm.Render("A mine. That cost a heart.")
	case hunt.Stirred:
		return huntText.Render("Something moved.")
	}
	if h.Turn == 0 {
		return huntText.Render("Something is in here with you.")
	}
	return huntText.Render("Silence.")
}
