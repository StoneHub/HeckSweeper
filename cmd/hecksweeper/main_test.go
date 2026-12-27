package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stonehub/hecksweeper/internal/storage"
)

func TestScoresLastUntilTheNextGame(t *testing.T) {
	home := t.TempDir() // never the player's own scores
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, home)
	}
	store, err := openScores()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SubmitScore(storage.Score{PlayerID: "local", Score: 7}); err != nil {
		t.Fatal(err)
	}
	if store, err = openScores(); err != nil || len(store.GetAllTimeLeaderboard(10, "local")) != 1 {
		t.Fatalf("the score is gone: %v", err)
	}

	dir, _ := os.UserConfigDir()
	path := filepath.Join(dir, "hecksweeper", "scores.json")
	if err := os.WriteFile(path, []byte("{half"), 0644); err != nil {
		t.Fatal(err)
	}
	if store, err := openScores(); store != nil || err == nil {
		t.Fatal("it opened a damaged file")
	}
	if raw, _ := os.ReadFile(path); string(raw) != "{half" {
		t.Fatal("it wrote over a damaged file")
	}
}
