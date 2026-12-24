// huntsim plays many seeded hunts with robot players and prints the balance.
package main

import (
	"flag"
	"fmt"
	"sort"

	"github.com/stonehub/hecksweeper/internal/hunt"
)

func main() {
	n := flag.Int("n", 500, "seeds per bot")
	flag.Float64Var(&hunt.MineDensity, "mines", hunt.MineDensity, "share of cells with a mine")
	flag.Parse()

	fmt.Printf("%d seeds per bot\n%-10s %7s %7s %6s %7s %7s %7s %7s\n", *n, "bot", "killed", "escaped", "died", "stalled", "turns", "hearts", "wounds")
	for _, b := range hunt.Bots {
		ends := map[hunt.State]int{}
		turns, hearts, wounds := []int{}, 0, 0
		for s := 1; s <= *n; s++ {
			h := b.Play(int64(s))
			ends[h.State]++
			turns = append(turns, h.Turn)
			hearts += h.Hearts
			wounds += h.Wounds
		}
		sort.Ints(turns)
		pct := func(s hunt.State) string { return fmt.Sprintf("%d%%", 100*ends[s] / *n) }
		avg := func(v int) float64 { return float64(v) / float64(*n) }
		fmt.Printf("%-10s %7s %7s %6s %7s %7d %7.1f %7.1f\n", b.Name, pct(hunt.Killed), pct(hunt.Escaped), pct(hunt.Dead), pct(hunt.Playing), turns[*n/2], avg(hearts), avg(wounds))
	}
}
