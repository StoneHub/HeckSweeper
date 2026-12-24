package hunt

import (
	"reflect"
	"testing"
)

func TestSameSeedReplays(t *testing.T) {
	for _, b := range Bots {
		for seed := int64(1); seed <= 5; seed++ {
			x, y := b.Play(seed), b.Play(seed)
			if !reflect.DeepEqual(x.Trail, y.Trail) || x.State != y.State || x.Turn != y.Turn {
				t.Fatalf("%s seed %d did not replay", b.Name, seed)
			}
		}
	}
}

func TestStartIsSafeAndItStartsFarAway(t *testing.T) {
	for seed := int64(1); seed <= 200; seed++ {
		h := New(seed)
		if !h.Board.Cells[h.Light].Revealed || h.Number(h.Light) != 0 {
			t.Fatalf("seed %d: no safe opening", seed)
		}
		if !h.hidden(h.hunter) || h.Adjacent(h.hunter, h.Light) {
			t.Fatalf("seed %d: hunter starts at %d", seed, h.hunter)
		}
	}
}

// The promise of the mode: a number changes only because the hunter moved.
func TestNumbersOnlyChangeBecauseOfTheHunter(t *testing.T) {
	for seed := int64(1); seed <= 100; seed++ {
		h := New(seed)
		for n := 0; n < 20 && h.State == Playing; n++ {
			before := h.numbers()
			h.Wait()
			for i, was := range before {
				if d := h.Number(i) - was; d != h.Changed[i] {
					t.Fatalf("seed %d: cell %d changed by %d, reported %d", seed, i, d, h.Changed[i])
				}
				if h.Changed[i] > 0 && !h.Adjacent(i, h.hunter) {
					t.Fatalf("seed %d: cell %d rose with nothing beside it", seed, i)
				}
			}
		}
	}
}

func TestItStaysHidden(t *testing.T) {
	for seed := int64(1); seed <= 40; seed++ {
		h := New(seed)
		for i := range h.Board.Cells {
			if h.State != Playing {
				break
			}
			if h.hidden(i) && !h.Board.Cells[i].HasMonster {
				h.at(i).Reveal()
				if h.State == Playing && !h.hidden(h.hunter) {
					t.Fatalf("seed %d turn %d: standing in the light", seed, h.Turn)
				}
			}
		}
	}
}

func TestSnareWoundsItAndIsUsedUp(t *testing.T) {
	h := New(1)
	for i := range h.Board.Cells { // snares everywhere it could step
		if h.hidden(i) && i != h.hunter {
			h.Set[i] = true
		}
	}
	set := len(h.Set)
	h.Wait()
	if h.Wounds != 1 || h.Last != Snared || len(h.Set) != set-1 {
		t.Fatalf("wounds %d, event %v, snares %d of %d", h.Wounds, h.Last, len(h.Set), set)
	}
}

func TestSnaresCanBePickedBackUp(t *testing.T) {
	h := New(2)
	i := 0
	for ; !h.hidden(i) || h.Adjacent(i, h.hunter) || i == h.hunter; i++ {
	}
	h.at(i).Snare()
	h.at(i).Snare()
	if h.Snares != StartSnares || len(h.Set) != 0 || h.Turn != 2 {
		t.Fatalf("snares %d, set %d, turn %d", h.Snares, len(h.Set), h.Turn)
	}
}

func TestMinesAndTheHunterCostAHeart(t *testing.T) {
	h := New(3)
	for i, c := range h.Board.Cells {
		if c.HasMonster && i != h.hunter {
			h.at(i).Reveal()
			break
		}
	}
	if h.Hearts != StartHearts-1 || h.Last != HitMine {
		t.Fatalf("mine: hearts %d, event %v", h.Hearts, h.Last)
	}
	h = New(3)
	was := h.hunter
	h.at(was).Reveal()
	if h.Hearts != StartHearts-1 || h.Last != Opened || h.hunter == was {
		t.Fatalf("hunter: hearts %d, event %v", h.Hearts, h.Last)
	}
}

func TestStandingStillGetsYouKilled(t *testing.T) {
	for seed := int64(1); seed <= 50; seed++ {
		h := New(seed)
		for h.State == Playing && h.Turn < 500 {
			h.Wait()
		}
		if h.State != Dead {
			t.Fatalf("seed %d: still %v after %d turns", seed, h.State, h.Turn)
		}
	}
}

func TestOpeningEverythingLetsItEscape(t *testing.T) {
	h := New(4)
	h.Hearts = 1000
	for i, c := range h.Board.Cells {
		if !c.HasMonster && h.State == Playing {
			h.at(i).Reveal()
		}
	}
	if h.State != Escaped {
		t.Fatalf("state %v, %d safe cells left", h.State, h.Board.RemainingSafe)
	}
}

func TestReadingTheNumbersBeatsGuessing(t *testing.T) {
	kills := map[string]int{}
	for _, b := range Bots {
		for seed := int64(1); seed <= 60; seed++ {
			if b.Play(seed).State == Killed {
				kills[b.Name]++
			}
		}
	}
	if kills["forgetful"] < 3*kills["blind"] {
		t.Fatalf("kills out of 60: %v", kills)
	}
}
