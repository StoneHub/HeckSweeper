package ui

import (
	"flag"
	"fmt"
	"maps"
	"math/rand"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/stonehub/hecksweeper/internal/constants"
	"github.com/stonehub/hecksweeper/internal/game"
	"github.com/stonehub/hecksweeper/internal/hunt"
)

// Robots press keys on the real screens and check the game after every one.
// A few seeds run with the other tests. For a long session, or to replay the
// seed a failure printed:
//
//	go test ./internal/ui -run Soak -soak 1000 -v
//	go test ./internal/ui -run Soak -seed 17 -player clumsy -v
var (
	soakRuns   = flag.Int("soak", 20, "seeds per robot")
	soakSeed   = flag.Int64("seed", 0, "play only this seed")
	soakPlayer = flag.String("player", "", "play only this robot")
)

const soakFloors = 25 // deep enough for the biggest board at its fullest

// robot picks the next keys to press.
type robot struct {
	name string
	keys func(m Model, r *rand.Rand) []string
	max  int // key presses before it gives up
	slow int // plays one seed in this many, because each run is long
}

var anyKey = []string{"up", "down", "left", "right", "h", "j", "k", "l", "w", "a", "s", " ", " ", " ", " ", "enter",
	"f", "f", "u", "u", "t", "t", "e", ".", "r", "1", "2", "3", "n", "m", "b", "q", "esc", "tab", "x", "é"}

var robots = []robot{
	{"sensible", func(m Model, r *rand.Rand) []string { return play(m, r, 0, false) }, 20000, 1},
	{"clumsy", func(m Model, r *rand.Rand) []string { return play(m, r, 0.1, false) }, 20000, 1},
	{"all-seeing", func(m Model, r *rand.Rand) []string { return play(m, r, 0.1, true) }, 60000, 10},
	{"odd", func(m Model, r *rand.Rand) []string { return []string{anyKey[r.Intn(len(anyKey))]} }, 1500, 1},
	{"hunter", playHunt, 1500, 1},
}

func key(s string) tea.KeyMsg {
	switch s {
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// play is a floor-by-floor player. It slips (opens or presses something at
// random) with the given chance, and peeks at the mines if it is all-seeing.
func play(m Model, r *rand.Rand, slip float64, peek bool) []string {
	switch m.runState {
	case constants.RunStateTitle, constants.RunStateCleared, constants.RunStateDead, constants.RunStateDeathReveal, constants.RunStateTransition:
		return []string{"enter"}
	case constants.RunStatePowerUp:
		return []string{fmt.Sprint(1 + r.Intn(3))}
	case constants.RunStateSummary:
		return nil // the run is over
	}
	if r.Float64() < slip {
		return []string{[]string{"u", "f", " ", "x"}[r.Intn(4)]}
	}
	b := m.run.CurrentGame.Board
	target := -1
	if peek {
		for i, c := range b.Cells {
			if !c.Revealed && !c.HasMonster {
				target = i
				break
			}
		}
	} else {
		target = deduce(b, r)
	}
	if target < 0 {
		return []string{"f"}
	}
	keys := walk(m.run.CurrentGame.CursorPos, b.GetPosition(target))
	if b.Cells[target].Flagged {
		keys = append(keys, "f")
	}
	return append(keys, " ")
}

func walk(from, to game.Position) []string {
	keys := []string{}
	for ; from.X < to.X; from.X++ {
		keys = append(keys, "right")
	}
	for ; from.X > to.X; from.X-- {
		keys = append(keys, "left")
	}
	for ; from.Y < to.Y; from.Y++ {
		keys = append(keys, "down")
	}
	for ; from.Y > to.Y; from.Y-- {
		keys = append(keys, "up")
	}
	return keys
}

// deduce finds a cell the open numbers prove safe, or else the least risky one.
// It reads only what is on screen.
func deduce(b *game.Board, r *rand.Rand) int {
	type clue struct {
		cells map[int]bool
		mines int
	}
	clues := []clue{}
	for i, c := range b.Cells {
		if !c.Revealed || c.HasMonster || c.ThreatCount == 0 {
			continue
		}
		k := clue{map[int]bool{}, c.ThreatCount}
		for _, n := range b.GetNeighborIndices(i) {
			if !b.Cells[n].Revealed {
				k.cells[n] = true
			}
		}
		if len(k.cells) > 0 {
			clues = append(clues, k)
		}
	}
	mine, safe := map[int]bool{}, map[int]bool{}
	for again := true; again; {
		again = false
		for _, k := range clues {
			mines, open := k.mines, []int{}
			for c := range k.cells {
				if mine[c] {
					mines--
				} else if !safe[c] {
					open = append(open, c)
				}
			}
			for _, c := range open {
				if mines == 0 {
					safe[c], again = true, true
				} else if mines == len(open) {
					mine[c], again = true, true
				}
			}
		}
	}
	for i := range b.Cells {
		if safe[i] {
			return i
		}
	}
	// Zero cells opened by X-Ray leave their neighbours shut, but they are safe.
	for i, c := range b.Cells {
		if c.Revealed && !c.HasMonster && c.ThreatCount == 0 {
			for _, n := range b.GetNeighborIndices(i) {
				if !b.Cells[n].Revealed {
					return n
				}
			}
		}
	}
	risk := map[int]float64{}
	for _, k := range clues {
		for c := range k.cells {
			risk[c] = max(risk[c], float64(k.mines)/float64(len(k.cells)))
		}
	}
	best, odds := []int{}, 2.0
	for i, c := range b.Cells {
		if c.Revealed || mine[i] {
			continue
		}
		p, known := risk[i]
		if !known {
			p = 0.2
		}
		if p < odds {
			best, odds = best[:0], p
		}
		if p == odds {
			best = append(best, i)
		}
	}
	if len(best) == 0 {
		return -1
	}
	return best[r.Intn(len(best))]
}

// playHunt keeps to "Something Moves", mostly opening and snaring near its light.
func playHunt(m Model, r *rand.Rand) []string {
	if m.runState != constants.RunStateHunt {
		if m.runState == constants.RunStateTitle {
			return []string{"m"}
		}
		return []string{"esc"}
	}
	if m.hunt.State != hunt.Playing {
		if m.seed%1000 > 5 {
			return nil
		}
		return []string{"r"}
	}
	i := r.Intn(hunt.Width * hunt.Height)
	return append(walk(m.hunt.Cursor, m.hunt.Board.GetPosition(i)), []string{" ", " ", " ", "t", "t", "e", "f"}[r.Intn(7)])
}

// wrong says what is broken about the game, or nothing.
func wrong(m Model) string {
	if m.runState == constants.RunStateHunt {
		return wrongHunt(m.hunt)
	}
	if m.run == nil || m.run.CurrentGame == nil {
		return ""
	}
	g := m.run.CurrentGame
	b := g.Board
	cfg := game.GetFloorConfig(m.run.FloorNum)
	if b.Width != cfg.Width || b.Height != cfg.Height || len(b.Cells) != b.Width*b.Height {
		return fmt.Sprintf("floor %d has %d cells on a %dx%d board", m.run.FloorNum, len(b.Cells), b.Width, b.Height)
	}
	safe, flags, mines := 0, 0, 0
	for i, c := range b.Cells {
		if c.HasMonster {
			mines++
		} else if !c.Revealed {
			safe++
		}
		if c.Flagged {
			flags++
		}
		if c.HasMonster != b.Monsters[i] {
			return fmt.Sprintf("cell %d: mine lists disagree", i)
		}
		if !c.HasMonster {
			n := 0
			for _, k := range b.GetNeighborIndices(i) {
				if b.Cells[k].HasMonster {
					n++
				}
			}
			if n != c.ThreatCount {
				return fmt.Sprintf("cell %d shows %d beside %d mines", i, c.ThreatCount, n)
			}
		}
	}
	switch {
	case safe != b.RemainingSafe:
		return fmt.Sprintf("%d safe cells left, but it says %d", safe, b.RemainingSafe)
	case flags != g.FlagCount:
		return fmt.Sprintf("%d flags, but it says %d", flags, g.FlagCount)
	case m.runState == constants.RunStatePlaying && g.State != constants.GameStatePlaying:
		return "stuck: playing a floor that is " + g.State
	case m.runState == constants.RunStatePlaying && safe == 0:
		return "stuck: nothing left to open"
	case mines == 0:
		return "no mines"
	}
	total := 0
	for _, f := range m.run.FloorHistory {
		if f.Score < 0 || f.CellsRevealed < 0 || f.CellsRevealed > f.TotalSafe || f.TimeSpent < 0 {
			return fmt.Sprintf("impossible floor result %+v", f)
		}
		total += f.Score
	}
	if total != m.run.TotalScore {
		return fmt.Sprintf("floors add up to %d, total says %d", total, m.run.TotalScore)
	}
	return ""
}

func wrongHunt(h *hunt.Hunt) string {
	safe := 0
	for _, c := range h.Board.Cells {
		if !c.HasMonster && !c.Revealed {
			safe++
		}
	}
	switch {
	case safe != h.Board.RemainingSafe:
		return fmt.Sprintf("hunt: %d safe cells left, but it says %d", safe, h.Board.RemainingSafe)
	case h.Hearts < 0 || h.Hearts > hunt.StartHearts || h.Oil < 0 || h.Oil > hunt.FullOil:
		return fmt.Sprintf("hunt: %d hearts, %d oil", h.Hearts, h.Oil)
	case h.Snares+len(h.Set)+h.Wounds != hunt.StartSnares:
		return fmt.Sprintf("hunt: %d snares in hand, %d set, %d used", h.Snares, len(h.Set), h.Wounds)
	case h.State == hunt.Playing && h.Board.Cells[h.Hunter()].Revealed:
		return "hunt: it stands in the light"
	case h.Turn > 400:
		return "hunt: never ends"
	}
	return ""
}

// visible is the size of a screen without its blank right edge.
func visible(view string) (wide, high int) {
	lines := strings.Split(ansi.Strip(view), "\n")
	for _, line := range lines {
		wide = max(wide, lipgloss.Width(strings.TrimRight(line, " ")))
	}
	return wide, len(lines)
}

type outcome struct {
	fail   string
	floors int
	keys   int
	early  time.Duration // per key on floors 1-5
	late   time.Duration // per key past floor 20
}

func soak(p robot, seed int64) (out outcome) {
	r := rand.New(rand.NewSource(seed * 7919))
	m := NewModel(seed*1000, seed%2 == 0)
	m.width, m.height = 80, 24
	recent := []string{}
	mines, minesOn := map[int]bool{}, (*game.Run)(nil) // where this floor's mines were
	floor := 0
	defer func() {
		if e := recover(); e != nil {
			at := ""
			for _, line := range strings.Split(string(debug.Stack()), "\n") {
				if strings.Contains(line, "/internal/") && !strings.Contains(line, "soak_test") {
					at = strings.TrimSpace(line)
					break
				}
			}
			out.fail = fmt.Sprintf("crash: %v at %s", e, at)
		}
		if out.fail != "" {
			out.fail += fmt.Sprintf("\n  last keys %q", recent)
		}
	}()
	var spent [2]time.Duration
	var count [2]int
	for out.keys < p.max {
		keys := p.keys(m, r)
		if keys == nil {
			break
		}
		for i, k := range keys {
			recent = append(recent, k)
			recent = recent[max(0, len(recent)-12):]
			start := time.Now()
			next, _ := m.Update(key(k))
			m = next.(Model)
			if i == len(keys)-1 {
				view := m.View()
				if view == "" && !m.quitting {
					out.fail = "blank screen in state " + m.runState
					return
				}
				if wide, high := visible(view); wide > m.width || high > m.height {
					out.fail = fmt.Sprintf("%s is %dx%d on a %dx%d terminal", m.runState, wide, high, m.width, m.height)
					return
				}
				next, _ = m.Update([]tea.Msg{transitionTickMsg{}, deathRevealTickMsg{}}[r.Intn(2)])
				m = next.(Model)
			}
			if m.run != nil {
				if d := time.Since(start); m.run.FloorNum <= 5 {
					spent[0], count[0] = spent[0]+d, count[0]+1
				} else if m.run.FloorNum > 20 {
					spent[1], count[1] = spent[1]+d, count[1]+1
				}
			}
			out.keys++
		}
		if out.fail = wrong(m); out.fail != "" {
			return
		}
		if m.run != nil {
			if g := m.run.CurrentGame; m.run != minesOn || m.run.FloorNum != floor {
				mines, minesOn, floor = maps.Clone(g.Board.Monsters), m.run, m.run.FloorNum
			} else if !maps.Equal(mines, g.Board.Monsters) {
				out.fail = "the mines moved"
				return
			}
		}
		if m.quitting {
			m = NewModel(m.seed+1, m.useUnicode)
			m.width, m.height = 80, 24
		}
		if m.run != nil {
			out.floors = max(out.floors, m.run.TotalFloorsCleared())
			if m.run.FloorNum > soakFloors && m.runState == constants.RunStatePowerUp {
				if m = press(m, "esc"); lipgloss.Height(m.View()) > m.height {
					out.fail = fmt.Sprintf("the summary of %d floors is %d lines high", out.floors, lipgloss.Height(m.View()))
				}
				break
			}
		}
	}
	if out.keys >= p.max && p.name != "odd" && p.name != "hunter" {
		out.fail = fmt.Sprintf("still going after %d keys on floor %d", out.keys, m.run.FloorNum)
	}
	for i, d := range []*time.Duration{&out.early, &out.late} {
		if count[i] > 0 {
			*d = spent[i] / time.Duration(count[i])
		}
	}
	return
}

func TestSoak(t *testing.T) {
	for _, p := range robots {
		if *soakPlayer != "" && *soakPlayer != p.name {
			continue
		}
		first, last := int64(1), int64(max(1, *soakRuns/p.slow))
		if *soakSeed != 0 {
			first, last = *soakSeed, *soakSeed
		}
		out := make([]outcome, last-first+1)
		var wg sync.WaitGroup
		for w := int64(0); w < 4; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for s := first + w; s <= last; s += 4 {
					out[s-first] = soak(p, s)
				}
			}()
		}
		wg.Wait()

		fails, kinds, floors, keys := 0, map[string]int{}, []int{}, 0
		var early, late, lates time.Duration
		for i, o := range out {
			if o.fail != "" {
				fails++
				kind := strings.SplitN(o.fail, "\n", 2)[0]
				if kinds[kind]++; kinds[kind] == 1 && len(kinds) <= 10 {
					t.Errorf("%s, seed %d: %s", p.name, first+int64(i), o.fail)
				}
			}
			floors, keys, early = append(floors, o.floors), keys+o.keys, early+o.early
			if o.late > 0 {
				late, lates = late+o.late, lates+1
			}
		}
		sort.Ints(floors)
		t.Logf("%-10s %d runs, %d broken, %d keys, floors cleared: median %d, most %d, per key %v",
			p.name, len(out), fails, keys, floors[len(floors)/2], floors[len(floors)-1], early/time.Duration(len(out)))
		if lates > 0 {
			t.Logf("%-10s past floor 20: %v per key", "", late/lates)
		}
	}
}
