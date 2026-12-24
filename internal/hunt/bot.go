package hunt

import (
	"math/rand"
)

// Bot plays a hunt to test the balance. It tracks the hunter only from the
// numbers that change, as a player would. It is told where the mines are, so a
// result measures the hunt and not the minesweeping.
type Bot struct {
	Name   string
	Tracks bool    // false: sets snares at random
	Memory int     // turns before it loses track and starts over; 0 = never
	Sure   float64 // how sure it must be before it sets a snare
}

var Bots = []Bot{
	{Name: "perfect", Tracks: true, Sure: 0.40},
	{Name: "forgetful", Tracks: true, Memory: 3, Sure: 0.30},
	{Name: "blind"},
}

const maxTurns = 300

// Play runs one hunt to its end, or to maxTurns.
func (b Bot) Play(seed int64) *Hunt {
	h := New(seed)
	rng := rand.New(rand.NewSource(seed * 31))
	belief := h.anywhere()
	for h.State == Playing && h.Turn < maxTurns {
		if b.Memory > 0 && h.Turn%b.Memory == 0 {
			belief = h.anywhere()
		}
		wounds, hearts := h.Wounds, h.Hearts
		before := map[int]bool{}
		for i, c := range h.Board.Cells {
			before[i] = c.Revealed && !c.HasMonster
		}
		b.act(h, belief, rng)
		if h.Wounds != wounds || h.Hearts != hearts {
			belief = h.anywhere() // it fled
			continue
		}
		belief = h.track(belief, before)
	}
	return h
}

func (b Bot) act(h *Hunt, belief map[int]float64, rng *rand.Rand) {
	safe, edge := []int{}, []int{}
	for i, c := range h.Board.Cells {
		if c.Revealed || h.Set[i] {
			continue
		}
		for _, k := range h.Board.GetNeighborIndices(i) {
			if h.Board.Cells[k].Revealed {
				edge = append(edge, i)
				if !c.HasMonster && (!b.Tracks || belief[i] < 0.05) {
					safe = append(safe, i)
				}
				break
			}
		}
	}

	if h.Oil <= 1 && len(safe) > 0 {
		h.at(safe[rng.Intn(len(safe))]).Reveal()
		return
	}
	if !b.Tracks {
		if h.Snares > 0 && h.Turn%4 == 3 && len(edge) > 0 {
			h.at(edge[rng.Intn(len(edge))]).Snare()
			return
		}
	} else {
		best, odds := -1, 0.0
		next := h.predict(belief)
		for i := range h.Board.Cells { // in order, so a seed always replays
			if next[i] > odds && !h.Board.Cells[i].Revealed {
				best, odds = i, next[i]
			}
		}
		if odds >= b.Sure {
			if h.Set[best] {
				h.Wait()
				return
			}
			if h.Snares == 0 {
				for i := range h.Board.Cells {
					if h.Set[i] {
						h.at(i).Snare() // pick one back up
						return
					}
				}
			}
			h.at(best).Snare()
			return
		}
		if h.Last != Beside && h.Last != Quiet && rng.Intn(2) == 0 {
			h.Wait() // listen, and save the dark for later
			return
		}
		if h.Last == Beside { // get away from it
			far := []int{}
			for _, i := range safe {
				if !h.Adjacent(i, h.Light) {
					far = append(far, i)
				}
			}
			if len(far) > 0 {
				safe = far
			}
		}
	}
	if len(safe) == 0 {
		for i := range h.Board.Cells {
			if h.Set[i] {
				h.at(i).Snare() // its own snares are in the way
				return
			}
		}
		for _, i := range edge { // take the chance
			if !h.Board.Cells[i].HasMonster {
				safe = append(safe, i)
			}
		}
	}
	if len(safe) == 0 {
		h.Wait()
		return
	}
	h.at(safe[rng.Intn(len(safe))]).Reveal()
}

func (h *Hunt) at(i int) *Hunt {
	h.Cursor = h.Board.GetPosition(i)
	return h
}

func (h *Hunt) anywhere() map[int]float64 {
	out := map[int]float64{}
	for i := range h.Board.Cells {
		if h.hidden(i) {
			out[i] = 1
		}
	}
	return normal(out)
}

// predict is where it will be after one more turn.
func (h *Hunt) predict(belief map[int]float64) map[int]float64 {
	out := map[int]float64{}
	h.eachMove(belief, func(_, to int, p float64) { out[to] += p })
	return out
}

// track keeps only the moves that explain exactly the numbers that changed.
func (h *Hunt) track(belief map[int]float64, before map[int]bool) map[int]float64 {
	out := map[int]float64{}
	h.eachMove(belief, func(from, to int, p float64) {
		for i := range h.Board.Cells {
			if !before[i] {
				continue
			}
			d := 0
			if h.Adjacent(i, to) {
				d++
			}
			if h.Adjacent(i, from) {
				d--
			}
			if d != h.Changed[i] {
				return
			}
		}
		out[to] += p
	})
	if len(out) == 0 {
		return h.anywhere()
	}
	return normal(out)
}

func (h *Hunt) eachMove(belief map[int]float64, visit func(from, to int, p float64)) {
	double := h.Temper().Double
	steps := map[int][]Odd{}
	odds := func(i int) []Odd {
		if steps[i] == nil {
			steps[i] = h.StepOdds(i)
		}
		return steps[i]
	}
	for from := range h.Board.Cells { // in order, so a seed always replays
		p := belief[from]
		if p == 0 || !h.hidden(from) {
			continue
		}
		for _, a := range odds(from) {
			visit(from, a.Cell, p*a.P*(1-double))
			if double > 0 {
				for _, c := range odds(a.Cell) {
					visit(from, c.Cell, p*a.P*double*c.P)
				}
			}
		}
	}
}

func normal(m map[int]float64) map[int]float64 {
	total := 0.0
	for i := 0; i < Width*Height; i++ {
		total += m[i]
	}
	for i := range m {
		m[i] /= total
	}
	return m
}
