package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/stonehub/hecksweeper/internal/constants"
	"github.com/stonehub/hecksweeper/internal/game"
)

// View renders the UI (required by bubbletea)
func (m Model) View() string {
	return m.fit(m.screen())
}

// fit drops empty lines from a screen taller than the terminal, last ones
// first. Otherwise bubbletea cuts off the top, and with it the first choice.
func (m Model) fit(screen string) string {
	lines := strings.Split(screen, "\n")
	over := len(lines) - m.height
	if m.height == 0 || over <= 0 {
		return screen
	}
	empties := []string{" "}
	if m.runState == constants.RunStatePowerUp {
		empties = append(empties, " │║") // the padding inside its boxes
	}
	for _, empty := range empties {
		for i := len(lines) - 1; i >= 0 && over > 0; i-- {
			if strings.Trim(ansi.Strip(lines[i]), empty) == "" {
				lines = slices.Delete(lines, i, i+1)
				over--
			}
		}
	}
	return strings.Join(lines, "\n")
}

// powerUpLine lists the power-ups in hand, wrapped to the terminal. Deep runs
// collect several Shields, so repeats are counted.
func (m Model) powerUpLine(label string) string {
	names, count := []string{}, map[string]int{}
	for _, name := range m.run.PowerUpNames() {
		if count[name]++; count[name] == 1 {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	for i, name := range names {
		if count[name] > 1 {
			names[i] = fmt.Sprintf("%s x%d", name, count[name])
		}
	}
	style := statsStyle
	line := label + strings.Join(names, ", ")
	if room := m.width - 4; m.width > 0 && lipgloss.Width(line)+2 > room {
		style = style.Width(max(room, 20))
	}
	return style.Render(line) + "\n"
}

func (m Model) screen() string {
	if m.quitting {
		return ""
	}

	switch m.runState {
	case constants.RunStateTitle:
		return m.renderTitle()
	case constants.RunStatePlaying:
		return m.renderPlaying()
	case constants.RunStateCleared:
		return m.renderCleared()
	case constants.RunStatePowerUp:
		return m.renderPowerUpSelection()
	case constants.RunStateDeathReveal:
		return m.renderDeathReveal()
	case constants.RunStateDead:
		return m.renderDead()
	case constants.RunStateSummary:
		return m.renderSummary()
	case constants.RunStateLeaderboard:
		return m.renderLeaderboard()
	case constants.RunStateTransition:
		return m.renderTransition()
	case constants.RunStateHunt:
		return m.renderHunt()
	}

	return ""
}

// renderPlaying renders the active gameplay screen
func (m Model) renderPlaying() string {
	var b strings.Builder

	g := m.run.CurrentGame
	cfg := game.GetFloorConfig(m.run.FloorNum)

	// Floor header
	floorHeader := fmt.Sprintf(
		"Floor %d  |  Board: %d×%d  |  Score: %d",
		m.run.FloorNum, cfg.Width, cfg.Height, m.run.TotalScore,
	)
	b.WriteString(titleStyle.Render(floorHeader))
	b.WriteString("\n\n")

	// Stats bar
	stats := fmt.Sprintf(
		"Moves: %d  |  Flags: %d  |  Remaining: %d  |  Seed: %d",
		g.MoveCount,
		g.FlagCount,
		g.Board.RemainingSafe,
		m.run.Seed,
	)
	b.WriteString(statsStyle.Render(stats))
	b.WriteString("\n\n")

	// Render the board
	b.WriteString(m.renderBoard())
	b.WriteString("\n")

	// Active power-ups
	b.WriteString(m.powerUpLine("Power-ups: "))

	// Help text (show undo key when Time Warp is available)
	helpText := "Arrow/WASD: Move  |  Space/Enter: Reveal  |  F: Flag  |  Esc: Quit run"
	if m.run.HasPowerUp(game.PowerUpTimeWarp) && m.run.UndoUsedFloor != m.run.FloorNum {
		helpText = "Arrow/WASD: Move  |  Space/Enter: Reveal  |  F: Flag  |  U: Undo  |  Esc: Quit"
	}
	b.WriteString(helpStyle.Render(helpText))

	return boardContainerStyle.Render(b.String())
}

// renderDeathReveal renders the board during mine cascade animation
func (m Model) renderDeathReveal() string {
	var b strings.Builder

	header := "  YOU HIT A MINE!  "
	b.WriteString(gameOverStyle.Render(header))
	b.WriteString("\n\n")

	// Show the board with mines being revealed
	b.WriteString(m.renderBoard())
	b.WriteString("\n")

	remaining := len(m.deathMonsters) - m.deathRevealIdx
	if remaining > 0 {
		b.WriteString(statsStyle.Render(fmt.Sprintf("  Revealing mines... %d remaining", remaining)))
	} else {
		b.WriteString(helpStyle.Render("Press Enter for run summary  |  Esc to quit"))
	}

	return boardContainerStyle.Render(b.String())
}

// renderTransition renders the floor transition animation
func (m Model) renderTransition() string {
	var b strings.Builder

	dots := strings.Repeat(".", (m.transitionTicks%3)+1)
	header := fmt.Sprintf("  DESCENDING%s  ", dots)
	b.WriteString(titleStyle.Render(header))
	b.WriteString("\n\n")

	cfg := game.GetFloorConfig(m.run.FloorNum)
	info := strings.Join([]string{
		fmt.Sprintf("  Floor %d", m.run.FloorNum),
		fmt.Sprintf("  Board: %d×%d", cfg.Width, cfg.Height),
		fmt.Sprintf("  Score: %d", m.run.TotalScore),
	}, "\n")
	b.WriteString(statsStyle.Render(info))
	b.WriteString("\n\n")

	b.WriteString(m.powerUpLine("  Power-ups: "))

	b.WriteString(helpStyle.Render("Press any key to skip"))

	return boardContainerStyle.Render(b.String())
}

// renderBoard renders the game board
func (m Model) renderBoard() string {
	var b strings.Builder

	g := m.run.CurrentGame

	// Top border
	b.WriteString(borderStyle.Render(m.glyphs.BorderTL))
	for x := 0; x < g.Board.Width; x++ {
		b.WriteString(borderStyle.Render(m.glyphs.BorderHoriz + m.glyphs.BorderHoriz))
	}
	b.WriteString(borderStyle.Render(m.glyphs.BorderTR))
	b.WriteString("\n")

	// Board cells
	for y := 0; y < g.Board.Height; y++ {
		b.WriteString(borderStyle.Render(m.glyphs.BorderVert))

		for x := 0; x < g.Board.Width; x++ {
			cell := g.Board.GetCell(x, y)
			isCursor := (x == g.CursorPos.X && y == g.CursorPos.Y)
			cellStr := m.renderCell(cell, isCursor)
			b.WriteString(cellStr)
		}

		b.WriteString(borderStyle.Render(m.glyphs.BorderVert))
		b.WriteString("\n")
	}

	// Bottom border
	b.WriteString(borderStyle.Render(m.glyphs.BorderBL))
	for x := 0; x < g.Board.Width; x++ {
		b.WriteString(borderStyle.Render(m.glyphs.BorderHoriz + m.glyphs.BorderHoriz))
	}
	b.WriteString(borderStyle.Render(m.glyphs.BorderBR))

	return b.String()
}

// renderCell renders a single cell
func (m Model) renderCell(cell *game.Cell, isCursor bool) string {
	if cell == nil {
		return "  "
	}

	var content string
	var style lipgloss.Style

	if cell.Revealed {
		if cell.HasMonster {
			content = m.glyphs.Monster + " "
			style = monsterCellStyle
		} else if cell.ThreatCount > 0 {
			content = fmt.Sprintf("%d ", cell.ThreatCount)
			style = cellStyle.Foreground(GetThreatColor(cell.ThreatCount))
		} else {
			content = "  "
			style = revealedCellStyle
		}
	} else if cell.Flagged {
		content = m.glyphs.Flagged + " "
		style = flaggedCellStyle
	} else {
		content = m.glyphs.Hidden + " "
		style = hiddenCellStyle
	}

	if isCursor && m.run != nil && m.run.CurrentGame.State == constants.GameStatePlaying {
		style = style.
			Background(lipgloss.Color("#003300")).
			Underline(true)
	}

	return style.Render(content)
}
