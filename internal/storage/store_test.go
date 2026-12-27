package storage

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func tempStorePath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	return filepath.Join(dir, "test_data.json")
}

func TestNewStore(t *testing.T) {
	path := tempStorePath(t)
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if store == nil {
		t.Fatal("Store should not be nil")
	}
}

func TestRecordPlayer(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)

	store.RecordPlayer("player1", "Alice")

	// Verify data persisted
	store2, _ := NewStore(path)
	if _, ok := store2.data.Players["player1"]; !ok {
		t.Error("Player should be persisted")
	}
	if store2.data.Players["player1"].DisplayName != "Alice" {
		t.Error("Player name should be Alice")
	}
}

func TestSubmitScore(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)

	score := Score{
		PlayerID:   "player1",
		PlayerName: "Alice",
		Date:       "2026-02-06",
		Score:      1000,
		Floors:     3,
		IsDaily:    false,
	}
	store.SubmitScore(score)

	if len(store.data.Scores) != 1 {
		t.Errorf("Expected 1 score, got %d", len(store.data.Scores))
	}
}

func TestDailyScoreBestOnly(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)

	// Submit first daily score
	store.SubmitScore(Score{
		PlayerID: "player1",
		Date:     "2026-02-06",
		Score:    500,
		IsDaily:  true,
	})

	// Submit better daily score (same player, same date)
	store.SubmitScore(Score{
		PlayerID: "player1",
		Date:     "2026-02-06",
		Score:    800,
		IsDaily:  true,
	})

	// Should only keep the better score
	entries := store.GetDailyLeaderboard("2026-02-06", 10, "")
	if len(entries) != 1 {
		t.Errorf("Expected 1 entry (best only), got %d", len(entries))
	}
	if entries[0].Score != 800 {
		t.Errorf("Expected score 800 (best), got %d", entries[0].Score)
	}

	// Submit worse score — should not replace
	store.SubmitScore(Score{
		PlayerID: "player1",
		Date:     "2026-02-06",
		Score:    300,
		IsDaily:  true,
	})
	entries = store.GetDailyLeaderboard("2026-02-06", 10, "")
	if entries[0].Score != 800 {
		t.Errorf("Worse score should not replace best: got %d", entries[0].Score)
	}
}

func TestLeaderboardRanking(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)

	store.SubmitScore(Score{PlayerID: "p1", PlayerName: "Alice", Date: "2026-02-06", Score: 500, Floors: 2, IsDaily: true})
	store.SubmitScore(Score{PlayerID: "p2", PlayerName: "Bob", Date: "2026-02-06", Score: 1000, Floors: 4, IsDaily: true})
	store.SubmitScore(Score{PlayerID: "p3", PlayerName: "Charlie", Date: "2026-02-06", Score: 750, Floors: 3, IsDaily: true})

	entries := store.GetDailyLeaderboard("2026-02-06", 10, "p3")

	if len(entries) != 3 {
		t.Fatalf("Expected 3 entries, got %d", len(entries))
	}

	// Should be sorted by score descending
	if entries[0].PlayerName != "Bob" || entries[0].Score != 1000 || entries[0].Rank != 1 {
		t.Errorf("Rank 1 should be Bob with 1000, got %s with %d", entries[0].PlayerName, entries[0].Score)
	}
	if entries[1].PlayerName != "Charlie" || entries[1].Rank != 2 {
		t.Errorf("Rank 2 should be Charlie, got %s", entries[1].PlayerName)
	}
	if entries[2].PlayerName != "Alice" || entries[2].Rank != 3 {
		t.Errorf("Rank 3 should be Alice, got %s", entries[2].PlayerName)
	}

	// Charlie should be marked as "you"
	if !entries[1].IsYou {
		t.Error("Charlie should be marked as IsYou")
	}
	if entries[0].IsYou || entries[2].IsYou {
		t.Error("Others should not be IsYou")
	}
}

func TestLeaderboardLimit(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)

	for i := 0; i < 20; i++ {
		store.SubmitScore(Score{
			PlayerID: "p" + string(rune('a'+i)),
			Date:     "2026-02-06",
			Score:    i * 100,
			IsDaily:  true,
		})
	}

	entries := store.GetDailyLeaderboard("2026-02-06", 5, "")
	if len(entries) != 5 {
		t.Errorf("Expected 5 entries (limited), got %d", len(entries))
	}
}

func TestGetPlayerCount(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)

	store.SubmitScore(Score{PlayerID: "p1", Date: "2026-02-06", IsDaily: true})
	store.SubmitScore(Score{PlayerID: "p2", Date: "2026-02-06", IsDaily: true})
	store.SubmitScore(Score{PlayerID: "p3", Date: "2026-02-07", IsDaily: true})

	count := store.GetPlayerCount("2026-02-06")
	if count != 2 {
		t.Errorf("Expected 2 players for 2026-02-06, got %d", count)
	}
}

func TestStorePersistence(t *testing.T) {
	path := tempStorePath(t)

	// Create store, add data
	store1, _ := NewStore(path)
	store1.SubmitScore(Score{PlayerID: "p1", Score: 500})

	// Reload from disk
	store2, _ := NewStore(path)
	if len(store2.data.Scores) != 1 {
		t.Error("Data should persist across store instances")
	}
	if store2.data.Scores[0].Score != 500 {
		t.Error("Score should persist correctly")
	}
}

func TestStoreEmptyFile(t *testing.T) {
	path := tempStorePath(t)

	// Create empty file
	os.WriteFile(path, []byte{}, 0644)

	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("Should handle empty file: %v", err)
	}
	if store == nil {
		t.Fatal("Store should not be nil")
	}
}

// Run with -race: two players opening the leaderboard sorted the same list at
// once, which could lose scores.
func TestLeaderboardLeavesTheScoresAlone(t *testing.T) {
	store, _ := NewStore(tempStorePath(t))
	for i := 0; i < 50; i++ {
		store.SubmitScore(Score{PlayerID: "p", Score: i})
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			store.GetAllTimeLeaderboard(10, "p")
		}()
	}
	wg.Wait()
	for i, s := range store.data.Scores {
		if s.Score != i {
			t.Fatalf("score %d moved: now %d", i, s.Score)
		}
	}
}

func TestSaveKeepsLinksAndModes(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.json"), filepath.Join(dir, "link.json")
	if err := os.WriteFile(real, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	store, _ := NewStore(link)
	store.SubmitScore(Score{PlayerID: "p", Score: 7})
	info, err := os.Lstat(real)
	if err != nil || info.Size() == 0 || info.Mode().Perm() != 0600 {
		t.Fatalf("real file: %v, %v", info, err)
	}
	if again, _ := NewStore(link); len(again.data.Scores) != 1 {
		t.Fatal("the score did not reach the linked file")
	}
}

func TestSaveWorksInAFolderItCannotWrite(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)
	store.SubmitScore(Score{PlayerID: "p", Score: 1})
	if err := os.Chmod(filepath.Dir(path), 0500); err != nil {
		t.Skip(err)
	}
	defer os.Chmod(filepath.Dir(path), 0700)
	store.SubmitScore(Score{PlayerID: "p", Score: 2})
	if again, _ := NewStore(path); len(again.data.Scores) != 2 {
		t.Fatalf("%d scores saved, want 2", len(again.data.Scores))
	}
}

// A crash halfway through writing the old file would leave it cut short, so
// the old file has to stay whole until the new one is ready.
func TestSaveSwapsInAWholeFile(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)
	store.SubmitScore(Score{PlayerID: "p", Score: 1})
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	store.SubmitScore(Score{PlayerID: "p", Score: 2})
	was, _ := old.Stat()
	now, _ := os.Stat(path)
	if os.SameFile(was, now) {
		t.Fatal("it wrote over the only copy")
	}
}

// A full disk cannot be faked here, but a blocked spare file fails the same way:
// the write goes wrong for a reason other than permission.
func TestAFailedSaveKeepsTheOldScores(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)
	store.SubmitScore(Score{PlayerID: "p", Score: 1})
	if err := os.MkdirAll(path+".new/in-the-way", 0755); err != nil {
		t.Fatal(err)
	}
	store.SubmitScore(Score{PlayerID: "p", Score: 2})
	if again, err := NewStore(path); err != nil || len(again.data.Scores) != 1 {
		t.Fatalf("the old scores are gone: %v", err)
	}
}

func TestFirstSaveFollowsALinkToANewFile(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.json"), filepath.Join(dir, "link.json")
	if err := os.Symlink("between.json", link); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(real, filepath.Join(dir, "between.json")); err != nil {
		t.Skip(err)
	}
	store, _ := NewStore(link)
	store.SubmitScore(Score{PlayerID: "p", Score: 7})
	if info, err := os.Lstat(real); err != nil || info.Size() == 0 {
		t.Fatalf("real file: %v, %v", info, err)
	}
}

// Two terminals share one file, so neither may write over what the other saved.
func TestTwoGamesKeepEachOthersScores(t *testing.T) {
	path := tempStorePath(t)
	a, _ := NewStore(path)
	b, _ := NewStore(path)
	a.SubmitScore(Score{PlayerID: "p", Score: 1})
	b.SubmitScore(Score{PlayerID: "p", Score: 2})
	a.SubmitScore(Score{PlayerID: "p", Score: 3})
	if again, _ := NewStore(path); len(again.data.Scores) != 3 {
		t.Fatalf("%d scores saved, want 3", len(again.data.Scores))
	}
}

func TestAFailedSaveIsReportedAndTriedAgain(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)
	failures := 0
	store.Failed = func(error) { failures++ }
	store.SubmitScore(Score{PlayerID: "p", Score: 1})
	blocked := path + ".new/in-the-way"
	if err := os.MkdirAll(blocked, 0755); err != nil {
		t.Fatal(err)
	}
	if store.SubmitScore(Score{PlayerID: "p", Score: 2}) == nil || store.Flush() == nil || failures != 2 {
		t.Fatalf("the failed save went by in silence (%d reported)", failures)
	}
	if len(store.GetAllTimeLeaderboard(10, "p")) != 2 {
		t.Fatal("the score left the leaderboard")
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path + ".new"); err != nil {
		t.Fatal(err)
	}
	other, _ := NewStore(path)
	other.SubmitScore(Score{PlayerID: "q", Score: 3})
	if err := store.SubmitScore(Score{PlayerID: "p", Score: 4}); err != nil || store.Flush() != nil {
		t.Fatal(err)
	}
	if again, _ := NewStore(path); len(again.data.Scores) != 4 {
		t.Fatalf("%d scores saved, want all 4", len(again.data.Scores))
	}
}

func TestADamagedFileIsLeftAlone(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)
	store.SubmitScore(Score{PlayerID: "p", Score: 1})
	if err := os.WriteFile(path, []byte("{half a fi"), 0644); err != nil {
		t.Fatal(err)
	}
	if store.SubmitScore(Score{PlayerID: "p", Score: 2}) == nil {
		t.Fatal("it says it saved")
	}
	if raw, _ := os.ReadFile(path); string(raw) != "{half a fi" {
		t.Fatalf("it wrote over the damaged file: %q", raw)
	}
}

func TestALostFileIsWrittenAgainInFull(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)
	store.SubmitScore(Score{PlayerID: "p", Score: 1})
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	store.SubmitScore(Score{PlayerID: "p", Score: 2})
	if again, _ := NewStore(path); len(again.data.Scores) != 2 {
		t.Fatalf("%d scores saved, want 2", len(again.data.Scores))
	}
}

// Each goroutine is a game of its own, as in two terminals.
func TestGamesSavingAtOnceKeepEveryScore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no lock there")
	}
	path := tempStorePath(t)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		store, _ := NewStore(path)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if err := store.SubmitScore(Score{PlayerID: "p", Score: 1}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	if again, err := NewStore(path); err != nil || len(again.data.Scores) != 160 {
		t.Fatalf("%d scores saved, want 160 (%v)", len(again.data.Scores), err)
	}
}

// A disk that fills up halfway through leaves half a file, which is ours to mend.
func TestMendsAFileItDamagedItself(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)
	store.SubmitScore(Score{PlayerID: "p", Score: 1})
	if err := os.WriteFile(path, []byte("{half a fi"), 0644); err != nil {
		t.Fatal(err)
	}
	store.torn = true
	if err := store.SubmitScore(Score{PlayerID: "p", Score: 2}); err != nil {
		t.Fatal(err)
	}
	if again, err := NewStore(path); err != nil || len(again.data.Scores) != 2 {
		t.Fatalf("not mended: %v", err)
	}
}

func TestFlushSavesTheLastScore(t *testing.T) {
	path := tempStorePath(t)
	store, _ := NewStore(path)
	if err := os.MkdirAll(path+".new/in-the-way", 0755); err != nil {
		t.Fatal(err)
	}
	if store.SubmitScore(Score{PlayerID: "p", Score: 1}) == nil {
		t.Fatal("the first save failed in silence")
	}
	if err := os.RemoveAll(path + ".new"); err != nil {
		t.Fatal(err)
	}
	if err := store.Flush(); err != nil {
		t.Fatal(err)
	}
	if again, _ := NewStore(path); len(again.data.Scores) != 1 {
		t.Fatalf("%d scores saved, want 1", len(again.data.Scores))
	}
}

// Another program may sit on the folder for good. The game must not hang with it.
func TestALockedFolderDoesNotStopTheGame(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no lock there")
	}
	path := tempStorePath(t)
	store, _ := NewStore(path)
	unlock, err := lockFolder(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	begun := time.Now()
	err = store.SubmitScore(Score{PlayerID: "p", Score: 1})
	if waited := time.Since(begun); err == nil || waited > 5*time.Second {
		t.Fatalf("waited %v, then %v", waited, err)
	}
	if len(store.GetAllTimeLeaderboard(10, "p")) != 1 {
		t.Fatal("the score is not on the leaderboard")
	}
	unlock()
	if err := store.Flush(); err != nil {
		t.Fatal(err)
	}
	if again, _ := NewStore(path); len(again.data.Scores) != 1 {
		t.Fatalf("%d scores saved, want 1", len(again.data.Scores))
	}
}
