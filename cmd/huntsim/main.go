// huntsim plays many seeded hunts with robot players and prints the balance.
package main

import (
	"flag"
	"fmt"
	"sort"
	"sync"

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
		played := make([]*hunt.Hunt, *n)
		var wg sync.WaitGroup
		for w := 0; w < 4; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := w; i < *n; i += 4 {
					played[i] = b.Play(int64(i + 1))
				}
			}()
		}
		wg.Wait()
		for _, h := range played {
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
