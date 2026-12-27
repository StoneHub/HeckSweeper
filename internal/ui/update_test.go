package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/stonehub/hecksweeper/internal/constants"
	"github.com/stonehub/hecksweeper/internal/daily"
	"github.com/stonehub/hecksweeper/internal/game"
	"github.com/stonehub/hecksweeper/internal/storage"
)

func press(m Model, keys ...string) Model {
	for _, k := range keys {
		next, _ := m.Update(key(k))
		m = next.(Model)
	}
	return m
}

// clearFloor opens every safe cell with real key presses.
func clearFloor(m Model) Model {
	for m.runState == constants.RunStatePlaying {
		for i, c := range m.run.CurrentGame.Board.Cells {
			if !c.Revealed && !c.HasMonster {
				g := m.run.CurrentGame
				m = press(m, append(walk(g.CursorPos, g.Board.GetPosition(i)), " ")...)
				break
			}
		}
	}
	return m
}

func holding(id game.PowerUpID) Model {
	m := press(NewModel(29, true), "n")
	for _, p := range game.GetPowerUpCatalog() {
		if p.ID == id {
			m.run.AddPowerUp(p)
		}
	}
	return m
}

// Found by the all-seeing robot, seed 29: U on a fresh floor brought back the
// floor before, and crashed when that board was a different size.
func TestTimeWarpStaysOnItsFloor(t *testing.T) {
	m := clearFloor(holding(game.PowerUpTimeWarp))
	m = press(m, "enter", "1", "enter")
	mines := len(m.run.CurrentGame.Board.Monsters)
	m = press(m, "u")
	if m.View() == "" || wrong(m) != "" || len(m.run.CurrentGame.Board.Monsters) != mines {
		t.Fatalf("undo at the start of floor %d: %s", m.run.FloorNum, wrong(m))
	}
	if m.run.UndoUsedFloor == m.run.FloorNum {
		t.Fatal("there was nothing to undo, but the undo was spent")
	}
}

func TestOpeningAnOpenCellDoesNotSpendTheUndo(t *testing.T) {
	m := holding(game.PowerUpTimeWarp)
	b := m.run.CurrentGame.Board
	hidden := b.RemainingSafe
	for i, c := range b.Cells {
		if !c.HasMonster && c.ThreatCount > 0 {
			m = press(m, append(walk(m.run.CurrentGame.CursorPos, b.GetPosition(i)), " ", " ")...)
			break
		}
	}
	if m = press(m, "u"); m.run.CurrentGame.Board.RemainingSafe != hidden {
		t.Fatal("undo did not bring back the cell that was opened")
	}
}

func TestFlagMasterFlagsWhatTheNumbersProve(t *testing.T) {
	m := clearFloor(holding(game.PowerUpFlagMaster))
	m = press(m, "enter", "1", "enter")
	flagged := 0
	for m.run.CurrentGame.Board.RemainingSafe > 1 { // stop short: a cleared floor needs no flags
		g := m.run.CurrentGame
		for i, c := range g.Board.Cells {
			if !c.Revealed && !c.HasMonster {
				m = press(m, append(walk(g.CursorPos, g.Board.GetPosition(i)), " ")...)
				break
			}
		}
		if m.runState != constants.RunStatePlaying {
			break
		}
		if bad := wrong(m); bad != "" {
			t.Fatal(bad)
		}
		for i, c := range m.run.CurrentGame.Board.Cells {
			if c.Flagged && !c.HasMonster {
				t.Fatalf("flagged safe cell %d", i)
			}
		}
		flagged = m.run.CurrentGame.FlagCount
	}
	if flagged == 0 {
		t.Fatal("it never flagged anything")
	}
}

func TestPowerUpChoicesFitASmallTerminal(t *testing.T) {
	m := press(clearFloor(press(NewModel(29, true), "n")), "enter")
	m.width, m.height = 80, 24
	view := m.View()
	if n := strings.Count(view, "\n") + 1; n > 24 {
		t.Fatalf("%d lines", n)
	}
	for _, want := range []string{"[1]", "[2]", "[3]", m.powerUpChoices[0].Name, "Esc to end run"} {
		if !strings.Contains(view, want) {
			t.Fatalf("%q is missing:\n%s", want, view)
		}
	}
}

func TestDailyCountsForTheDayItBegan(t *testing.T) {
	store, err := storage.NewStore(t.TempDir() + "/scores.json")
	if err != nil {
		t.Fatal(err)
	}
	m := press(NewModelWithStore(1, true, store, "me", "me"), "d")
	m.run.StartedAt = time.Now().Add(-24 * time.Hour)
	m.submitScore()
	yesterday := daily.DateStringFor(m.run.StartedAt)
	if len(store.GetDailyLeaderboard(yesterday, 10, "me")) != 1 || len(store.GetDailyLeaderboard(daily.DateString(), 10, "me")) != 0 {
		t.Fatal("yesterday's daily was filed under today")
	}
	m.runState = constants.RunStateSummary
	if m = press(m, "l"); len(m.leaderboardEntries) != 1 {
		t.Fatal("the summary's leaderboard does not show the run")
	}
	if m = press(m, "a", "d"); len(m.leaderboardEntries) != 1 {
		t.Fatal("it is lost after a look at the all-time tab")
	}
}

func TestDailyShowsItsOwnSeed(t *testing.T) {
	m := press(NewModel(29, true), "d")
	if !strings.Contains(m.View(), fmt.Sprintf("Seed: %d", daily.Seed())) {
		t.Fatalf("wrong seed on screen:\n%s", m.View())
	}
}

func TestEveryNewRunIsANewBoard(t *testing.T) {
	m := press(NewModel(24, true), "n")
	if m.run.Seed != 24 {
		t.Fatalf("the first run has seed %d, not the one asked for", m.run.Seed)
	}
	seen := map[int64]bool{24: true}
	for _, keys := range [][]string{{"esc", "n"}, {"esc", "d", "esc", "n"}, {"esc", "enter"}} {
		m = press(m, keys...)
		if seen[m.run.Seed] {
			t.Fatalf("%v played seed %d again", keys, m.run.Seed)
		}
		seen[m.run.Seed] = true
	}
	m.runState = constants.RunStateSummary
	if m = press(m, "n"); seen[m.run.Seed] {
		t.Fatalf("the summary played seed %d again", m.run.Seed)
	}
	next := m.seed
	if m = press(m, "esc"); !strings.Contains(m.View(), fmt.Sprintf("Seed: %d", next)) {
		t.Fatal("the title does not show the next seed")
	}
	if m = press(m, "n"); m.run.Seed != next {
		t.Fatalf("the title promised seed %d and played %d", next, m.run.Seed)
	}
}

func TestEveryHuntIsANewBoard(t *testing.T) {
	m := press(NewModel(24, true), "m")
	first := fmt.Sprint(m.hunt.Board.Monsters)
	if m = press(m, "esc", "m"); fmt.Sprint(m.hunt.Board.Monsters) == first {
		t.Fatal("the same hunt again")
	}
}

func TestSaysWhenAScoreIsNotSaved(t *testing.T) {
	path := t.TempDir() + "/scores.json"
	store, err := storage.NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	const note = "could not be saved"
	end := func(s *storage.Store) Model {
		m := press(NewModelWithStore(1, true, s, "me", "me"), "n")
		m.runState = constants.RunStateCleared
		return press(m, "esc")
	}
	if view := end(store).View(); strings.Contains(view, note) {
		t.Fatalf("it was saved:\n%s", view)
	}
	if err := os.WriteFile(path, []byte("{half"), 0644); err != nil {
		t.Fatal(err)
	}
	if view := end(store).View(); !strings.Contains(view, note) {
		t.Fatalf("a failed save goes unmentioned:\n%s", view)
	}
	m := press(NewModelWithStore(1, true, store, "me", "me"), "n")
	m.submitScore()
	m.runState = constants.RunStateDead
	if view := press(m, "esc").View(); !strings.Contains(view, note) || lipgloss.Width(view) > 80 {
		t.Fatalf("leaving past the summary hides it:\n%s", view)
	}
	m = press(m, "esc")
	if err := os.WriteFile(path, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := store.Flush(); err != nil || strings.Contains(m.View(), note) {
		t.Fatalf("saved after all, and it still complains: %v", err)
	}
	m = end(nil)
	if !strings.Contains(m.View(), note) || !strings.Contains(press(m, "l").View(), "not being saved") {
		t.Fatal("with nowhere to save, it does not say so")
	}
}

func TestLongNamesFitTheLeaderboard(t *testing.T) {
	store, err := storage.NewStore(t.TempDir() + "/scores.json")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		store.SubmitScore(storage.Score{PlayerID: fmt.Sprint(i % 2), PlayerName: "firstname.lastname.the.third", Score: 90 + i})
	}
	view := press(NewModelWithStore(1, true, store, "1", ""), "l", "a").View()
	if lipgloss.Height(view) > 24 || !strings.Contains(view, "firstname… (you)") && !strings.Contains(view, "firstname.… (you)") {
		t.Fatalf("%d lines:\n%s", lipgloss.Height(view), view)
	}
}
