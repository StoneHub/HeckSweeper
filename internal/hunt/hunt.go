// Package hunt is the "Something Moves" mode: the mines stay still, but one
// hunter slips through the hidden cells. It counts toward the numbers beside
// it, so any number that changes gives it away.
//
// The package is pure and seeded: the same seed and actions always replay the
// same hunt.
package hunt

import (
	"math/rand"

	"github.com/stonehub/hecksweeper/internal/game"
)

const (
	Width  = 14
	Height = 10

	StartHearts = 3
	StartSnares = 5
	// FullOil is how many turns your light lasts without opening a cell.
	FullOil = 6
	// WoundsToKill is how many times it must be snared.
	WoundsToKill = 3
)

// Temper is how the hunter moves. It gets worse with every wound.
type Temper struct {
	Wander float64 // chance a step is random instead of toward your light
	Double float64 // chance it takes a second step this turn
	Strike int     // turns running beside your light before it strikes
}

var tempers = [WoundsToKill]Temper{
	{Wander: 0.30, Double: 0, Strike: 2},
	{Wander: 0.30, Double: 0.35, Strike: 2},
	{Wander: 0.20, Double: 0.60, Strike: 1}, // no warning
}

// MineDensity is a variable so huntsim can try others.
var MineDensity = 0.15

type State int

const (
	Playing State = iota
	Killed        // snared WoundsToKill times
	Escaped       // every safe cell opened, so it slipped away
	Dead
)

// Event is what the player notices on a turn.
type Event int

const (
	Quiet    Event = iota
	Stirred        // a number changed
	Beside         // it is next to your light and will strike next turn
	Struck         // it hit you, then fled
	Opened         // you opened the cell it was in; it hit you, then fled
	HitMine        // you opened a mine
	WentDark       // your light burned out; it hit you, then fled
	Snared         // it stepped in a snare, tore loose and fled
)

type Hunt struct {
	Board  *game.Board
	Cursor game.Position
	Light  int // the last cell you opened; it hunts this
	Hearts int
	Snares int // in hand
	Oil    int // turns of light left; opening a cell fills it
	Set    map[int]bool
	Wounds int
	Turn   int
	State  State
	Last   Event
	Seed   int64

	// Changed holds the numbers that rose (+1) or fell (-1) this turn.
	Changed map[int]int
	// Trail is every cell the hunter has been in, oldest first.
	Trail []int

	hunter int
	beside int
	rng    *rand.Rand
}

func New(seed int64) *Hunt {
	cx, cy := Width/2, Height/2
	h := &Hunt{
		Board:   game.GenerateBoardWithExclusion(Width, Height, MineDensity, seed, cx, cy),
		Cursor:  game.Position{X: cx, Y: cy},
		Hearts:  StartHearts,
		Snares:  StartSnares,
		Oil:     FullOil,
		Set:     map[int]bool{},
		Changed: map[int]int{},
		Seed:    seed,
		rng:     rand.New(rand.NewSource(seed ^ 0x5ca1ab1e)),
	}
	h.Light = h.Board.GetIndex(cx, cy)
	h.hunter = -1
	h.open(h.Light)
	h.flee()
	return h
}

// Hunter is where it is. The UI must not show this until the hunt is over.
func (h *Hunt) Hunter() int { return h.hunter }

func (h *Hunt) hidden(i int) bool { return !h.Board.Cells[i].Revealed }

// Adjacent reports whether two cells touch.
func (h *Hunt) Adjacent(a, b int) bool {
	p, q := h.Board.GetPosition(a), h.Board.GetPosition(b)
	dx, dy := p.X-q.X, p.Y-q.Y
	return a != b && dx*dx <= 1 && dy*dy <= 1
}

// Number is what an open cell shows: its mines, plus one if the hunter is beside it.
func (h *Hunt) Number(i int) int {
	n := h.Board.Cells[i].ThreatCount
	if h.hunter >= 0 && h.Adjacent(i, h.hunter) {
		n++
	}
	return n
}

// Reveal opens the cell under the cursor and moves your light there.
func (h *Hunt) Reveal() bool {
	i := h.cursorIndex()
	c := h.Board.Cells[i]
	if h.State != Playing || c.Revealed || c.Flagged || h.Set[i] {
		return false
	}
	before := h.numbers()
	event := Quiet
	h.Light, h.beside = i, 0
	h.Oil = FullOil + 1 // this turn burns one

	if i == h.hunter {
		event = Opened
		h.Hearts--
	}
	if c.HasMonster {
		h.Board.Cells[i].Revealed = true
		if event == Quiet {
			event = HitMine
			h.Hearts--
		}
	}
	if event == Opened {
		h.flee()
	}
	if !c.HasMonster {
		h.open(i)
	}
	h.endTurn(before, event)
	return true
}

// Snare sets a snare on the hidden cell under the cursor, or picks one back up.
// Snares stay down until it steps in one.
func (h *Hunt) Snare() bool {
	i := h.cursorIndex()
	if h.State != Playing || !h.hidden(i) || h.Board.Cells[i].Flagged {
		return false
	}
	if h.Set[i] {
		delete(h.Set, i)
		h.Snares++
	} else {
		if h.Snares == 0 {
			return false
		}
		h.Set[i] = true
		h.Snares--
	}
	h.endTurn(h.numbers(), Quiet)
	return true
}

// Wait holds still for a turn and listens.
func (h *Hunt) Wait() bool {
	if h.State != Playing {
		return false
	}
	h.endTurn(h.numbers(), Quiet)
	return true
}

// Flag marks a cell as a mine. It is free.
func (h *Hunt) Flag() bool {
	if h.State != Playing || h.Set[h.cursorIndex()] {
		return false
	}
	return h.Board.ToggleFlag(h.Cursor.X, h.Cursor.Y)
}

// Move moves the cursor. It is free.
func (h *Hunt) Move(dx, dy int) {
	if h.Board.IsValidPosition(h.Cursor.X+dx, h.Cursor.Y+dy) {
		h.Cursor.X += dx
		h.Cursor.Y += dy
	}
}

func (h *Hunt) cursorIndex() int { return h.Board.GetIndex(h.Cursor.X, h.Cursor.Y) }

// Temper is how it moves right now.
func (h *Hunt) Temper() Temper {
	if h.Wounds >= WoundsToKill {
		return tempers[WoundsToKill-1]
	}
	return tempers[h.Wounds]
}

// endTurn lets the hunter act, then works out what the player notices.
func (h *Hunt) endTurn(before map[int]int, event Event) {
	h.Turn++
	h.Oil--
	acted := event == Opened // it has already struck and fled this turn

	if !acted && h.Hearts > 0 && h.Board.RemainingSafe > 0 {
		steps := 1
		if h.rng.Float64() < h.Temper().Double {
			steps = 2
		}
		for s := 0; s < steps; s++ {
			h.moveTo(h.draw(h.StepOdds(h.hunter)))
			if h.Set[h.hunter] {
				delete(h.Set, h.hunter)
				h.Wounds++
				h.beside = 0
				event = Snared
				if h.Wounds < WoundsToKill {
					h.flee()
				}
				break
			}
		}
		if event != Snared && h.sealedIn() {
			h.flee()
		}
		if event != Snared && event != HitMine { // one blow a turn
			if h.Adjacent(h.hunter, h.Light) {
				h.beside++
			} else {
				h.beside = 0
			}
			if h.beside >= h.Temper().Strike {
				h.beside = 0
				h.Hearts--
				event = Struck
				h.flee()
			} else if h.Oil <= 0 {
				h.Oil = FullOil
				h.Hearts--
				event = WentDark
				h.flee()
			}
		}
		if event == Snared || event == Struck {
			h.Oil = max(h.Oil, 1) // one blow a turn, and time to relight
		}
	}

	h.Changed = map[int]int{}
	for i, n := range before {
		if d := h.Number(i) - n; d != 0 {
			h.Changed[i] = d
		}
	}
	if event == Quiet {
		switch {
		case h.beside > 0:
			event = Beside
		case len(h.Changed) > 0:
			event = Stirred
		}
	}
	h.Last = event

	switch {
	case h.Wounds >= WoundsToKill:
		h.State = Killed
	case h.Hearts <= 0:
		h.State = Dead
	case h.Board.RemainingSafe == 0:
		h.State = Escaped
	}
}

// sealedIn reports whether it is stuck in a lone hidden cell away from your
// light. It gets out, so a hunt can never stall.
func (h *Hunt) sealedIn() bool {
	if h.Adjacent(h.hunter, h.Light) {
		return false
	}
	for _, k := range h.Board.GetNeighborIndices(h.hunter) {
		if h.hidden(k) {
			return false
		}
	}
	return true
}

// numbers is what every open cell shows right now.
func (h *Hunt) numbers() map[int]int {
	out := map[int]int{}
	for i, c := range h.Board.Cells {
		if c.Revealed && !c.HasMonster {
			out[i] = h.Number(i)
		}
	}
	return out
}

// open reveals a safe cell and floods outward from cells that show nothing.
func (h *Hunt) open(start int) {
	queue := []int{start}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		c := &h.Board.Cells[i]
		if c.Revealed || c.Flagged || c.HasMonster || h.Set[i] || i == h.hunter {
			continue
		}
		c.Revealed = true
		h.Board.RemainingSafe--
		if h.Number(i) == 0 {
			queue = append(queue, h.Board.GetNeighborIndices(i)...)
		}
	}
}

func (h *Hunt) moveTo(i int) {
	h.hunter = i
	h.Trail = append(h.Trail, i)
}

// flee sends it to a random hidden cell far from your light.
func (h *Hunt) flee() {
	light := h.Board.GetPosition(h.Light)
	best, spots := 0, []int{}
	for i := range h.Board.Cells {
		if !h.hidden(i) || i == h.hunter || h.Set[i] {
			continue
		}
		p := h.Board.GetPosition(i)
		d := min(5, max(abs(p.X-light.X), abs(p.Y-light.Y))) // 5 away is far enough
		if d > best {
			best, spots = d, spots[:0]
		}
		if d == best {
			spots = append(spots, i)
		}
	}
	h.beside = 0
	if len(spots) > 0 {
		h.moveTo(spots[h.rng.Intn(len(spots))])
	}
}

// Odd is one place it might step next.
type Odd struct {
	Cell int
	P    float64
}

// StepOdds is where it goes from a cell in one step: usually along the
// shortest hidden path to your light, sometimes anywhere.
func (h *Hunt) StepOdds(from int) []Odd {
	near := []int{}
	for _, k := range h.Board.GetNeighborIndices(from) {
		if h.hidden(k) {
			near = append(near, k)
		}
	}
	if len(near) == 0 {
		return []Odd{{from, 1}}
	}

	dist := h.pathToLight()
	toward := []int{}
	if d, ok := dist[from]; !ok {
		toward = near // cut off from your light, so it paces
	} else {
		for _, k := range near {
			// Closer, or once it is beside your light, around it.
			if kd, ok := dist[k]; ok && kd == max(0, d-1) {
				toward = append(toward, k)
			}
		}
		if len(toward) == 0 {
			toward = append(toward, from) // no room to circle: it is pinned
		}
	}

	wander := h.Temper().Wander
	odds := []Odd{}
	for _, k := range toward {
		odds = append(odds, Odd{k, (1 - wander) / float64(len(toward))})
	}
	for _, k := range near {
		odds = append(odds, Odd{k, wander / float64(len(near))})
	}
	return odds
}

// pathToLight maps each hidden cell to its steps from the dark nearest your light.
func (h *Hunt) pathToLight() map[int]int {
	dist, queue, nearest := map[int]int{}, []int{}, Width
	light := h.Board.GetPosition(h.Light)
	for i := range h.Board.Cells {
		if !h.hidden(i) {
			continue
		}
		p := h.Board.GetPosition(i)
		d := max(abs(p.X-light.X), abs(p.Y-light.Y))
		if d < nearest {
			nearest, queue = d, queue[:0]
		}
		if d == nearest {
			queue = append(queue, i)
		}
	}
	for _, i := range queue {
		dist[i] = 0
	}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for _, k := range h.Board.GetNeighborIndices(i) {
			if _, seen := dist[k]; !seen && h.hidden(k) {
				dist[k] = dist[i] + 1
				queue = append(queue, k)
			}
		}
	}
	return dist
}

func (h *Hunt) draw(odds []Odd) int {
	r := h.rng.Float64()
	for _, o := range odds {
		if r -= o.P; r < 0 {
			return o.Cell
		}
	}
	return odds[len(odds)-1].Cell
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
