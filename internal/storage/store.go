package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"syscall"
	"time"
)

// Store provides thread-safe persistent storage for scores and players
type Store struct {
	mu       sync.RWMutex
	filePath string
	data     storeData
	waiting  []func() // changes the file does not have yet
	err      error    // why, or nil
	torn     bool     // our own last write stopped halfway through the file

	Failed func(error) // told about every save that fails, if set
}

type storeData struct {
	Players map[string]Player `json:"players"`
	Scores  []Score           `json:"scores"`
}

// NewStore creates or loads a store from disk
func NewStore(filePath string) (*Store, error) {
	data, err := load(filePath)
	if err != nil {
		return nil, err
	}
	return &Store{filePath: filePath, data: data}, nil
}

var errDamaged = errors.New("the file is damaged")

// load reads the file. One that is not there yet, or is empty, has no scores.
func load(filePath string) (storeData, error) {
	data := storeData{Players: make(map[string]Player), Scores: []Score{}}
	raw, err := os.ReadFile(filePath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return data, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &data); err != nil {
			return data, fmt.Errorf("%s: %w: %w", filePath, errDamaged, err)
		}
	}
	if data.Players == nil {
		data.Players = make(map[string]Player)
	}
	return data, nil
}

// change makes one change and saves it. It starts from the file, which a game in
// another terminal may have added to, and makes any change again that could not
// be saved before. A file it can no longer read is left alone.
func (s *Store) change(apply func()) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	unlock, err := lockFolder(filepath.Dir(s.realPath()))
	defer unlock()

	s.waiting = append(s.waiting, apply)
	var data storeData
	if err == nil {
		data, err = load(s.filePath)
	}
	if s.torn && errors.Is(err, errDamaged) {
		data, err = storeData{}, nil
	}
	if err == nil && len(data.Players)+len(data.Scores) > 0 {
		s.data = data
		for _, again := range s.waiting {
			again()
		}
	} else { // nothing to read: what we hold is all there is
		apply()
	}
	if err == nil {
		err = s.save()
	}
	if s.err = err; err == nil {
		s.waiting, s.torn = nil, false
	} else if s.Failed != nil {
		s.Failed(err)
	}
	return err
}

// Saved says whether every score is in the file.
func (s *Store) Saved() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.err == nil
}

// Flush tries once more to save what is still waiting, and returns why it cannot.
func (s *Store) Flush() error {
	if s.Saved() {
		return nil
	}
	return s.change(func() {})
}

// save persists the store to disk (caller must hold lock)
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	path, mode := s.realPath(), fs.FileMode(0644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	// Write beside it, then swap: a crash or a full disk halfway must not lose
	// every score.
	next := path + ".new"
	err = os.WriteFile(next, raw, mode)
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return s.writeOver(path, raw) // the folder is closed to us, the file is not
	}
	if err != nil {
		_ = os.Remove(next)
		return err
	}
	if os.Rename(next, path) != nil { // such as a file mounted on its own
		_ = os.Remove(next)
		return s.writeOver(path, raw)
	}
	return nil
}

// writeOver writes the file in place. If that stops halfway the file is damaged,
// but by us, so the next save may replace it.
func (s *Store) writeOver(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err // nothing touched
	}
	_, err = file.Write(raw)
	err = errors.Join(err, file.Close())
	s.torn = err != nil
	return err
}

// realPath follows links, also to a file that is not there yet.
func (s *Store) realPath() string {
	path := s.filePath
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	for range 40 { // as many links as systems follow, in case they go in circles
		to, err := os.Readlink(path)
		if err != nil {
			break
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(path), to)
		}
		path = to
	}
	return path
}

// RecordPlayer creates or updates a player record
func (s *Store) RecordPlayer(id, displayName string) {
	now := time.Now()
	_ = s.change(func() { // Failed hears of an error
		p, exists := s.data.Players[id]
		if !exists {
			p = Player{
				ID:        id,
				FirstSeen: now,
			}
		}
		if displayName != "" {
			p.DisplayName = displayName
		}
		p.LastSeen = now
		s.data.Players[id] = p
	})
}

// SubmitScore records a score. For daily challenges, only the best score per player per day is kept.
// After an error the score still shows on the leaderboard, and the next save tries it again.
func (s *Store) SubmitScore(score Score) error {
	score.SubmittedAt = time.Now()

	return s.change(func() {
		if score.IsDaily {
			// Check for existing daily score for this player+date
			for i, existing := range s.data.Scores {
				if existing.IsDaily && existing.PlayerID == score.PlayerID && existing.Date == score.Date {
					// Keep the higher score
					if score.Score > existing.Score {
						s.data.Scores[i] = score
					}
					return
				}
			}
		}

		s.data.Scores = append(s.data.Scores, score)
	})
}

// GetDailyLeaderboard returns the top N scores for a specific date
func (s *Store) GetDailyLeaderboard(date string, limit int, currentPlayerID string) []LeaderboardEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Filter to daily scores for this date
	var dailyScores []Score
	for _, sc := range s.data.Scores {
		if sc.IsDaily && sc.Date == date {
			dailyScores = append(dailyScores, sc)
		}
	}

	return s.buildLeaderboard(dailyScores, limit, currentPlayerID)
}

// GetAllTimeLeaderboard returns the top N scores overall
func (s *Store) GetAllTimeLeaderboard(limit int, currentPlayerID string) []LeaderboardEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.buildLeaderboard(s.data.Scores, limit, currentPlayerID)
}

// buildLeaderboard sorts and formats scores into leaderboard entries
func (s *Store) buildLeaderboard(scores []Score, limit int, currentPlayerID string) []LeaderboardEntry {
	// Sort a copy by score, best first: several players read at once
	scores = slices.Clone(scores)
	sort.SliceStable(scores, func(i, j int) bool {
		return scores[i].Score > scores[j].Score
	})

	if limit > 0 && len(scores) > limit {
		scores = scores[:limit]
	}

	entries := make([]LeaderboardEntry, len(scores))
	for i, sc := range scores {
		name := sc.PlayerName
		if name == "" {
			// Use truncated player ID
			if len(sc.PlayerID) > 12 {
				name = sc.PlayerID[:12] + "..."
			} else {
				name = sc.PlayerID
			}
		}
		if name == "" {
			name = "Anonymous"
		}

		entries[i] = LeaderboardEntry{
			Rank:       i + 1,
			PlayerName: name,
			Score:      sc.Score,
			Floors:     sc.Floors,
			IsYou:      sc.PlayerID == currentPlayerID && currentPlayerID != "",
		}
	}

	return entries
}

// GetPlayerCount returns the total number of players who have submitted scores for a date
func (s *Store) GetPlayerCount(date string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	players := make(map[string]bool)
	for _, sc := range s.data.Scores {
		if sc.IsDaily && sc.Date == date {
			players[sc.PlayerID] = true
		}
	}
	return len(players)
}
