package main

import (
	"flag"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stonehub/hecksweeper/internal/storage"
	"github.com/stonehub/hecksweeper/internal/ui"
)

func main() {
	seed := flag.Int64("seed", 0, "Random seed (0 for random)")
	useUnicode := flag.Bool("unicode", true, "Use Unicode glyphs (false for ASCII)")
	flag.Parse()

	if *seed == 0 {
		*seed = time.Now().UnixNano()
	}

	store, err := openScores()
	model := ui.NewModelWithStore(*seed, *useUnicode, store, "local", playerName())

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running game: %v\n", err)
		os.Exit(1)
	}
	if store != nil {
		err = store.Err()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Your scores were not saved: %v\n", err)
	}
}

// openScores opens the scores kept for this user on this computer. If it cannot,
// the game still plays, and the file stays as it is.
func openScores() (*storage.Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "hecksweeper")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "scores.json")
	store, err := storage.NewStore(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return store, nil
}

func playerName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return filepath.Base(u.Username) // Windows puts the computer in front
	}
	return "Player"
}
