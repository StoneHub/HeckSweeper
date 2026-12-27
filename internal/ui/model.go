package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stonehub/hecksweeper/internal/constants"
	"github.com/stonehub/hecksweeper/internal/daily"
	"github.com/stonehub/hecksweeper/internal/game"
	"github.com/stonehub/hecksweeper/internal/hunt"
	"github.com/stonehub/hecksweeper/internal/storage"
)

// Model represents the UI state for bubbletea
type Model struct {
	run            *game.Run
	runState       string // Current run state (title, playing, cleared, dead, summary, leaderboard)
	lastResult     game.FloorResult
	powerUpChoices []game.PowerUpDef // Current power-up options being offered
	glyphs         constants.GlyphSet
	seed           int64 // the next run's or hunt's, unless it is a daily
	useUnicode     bool
	quitting       bool
	width, height  int        // the terminal's, or 0 until it tells us
	hunt           *hunt.Hunt // The "Something Moves" hunt, when one is on

	// Animation state
	deathMonsters  []game.Position // Monster positions for cascade reveal
	deathRevealIdx int             // How many monsters have been revealed so far
	transitionTicks int            // Counter for transition animation

	// Leaderboard and persistence
	store              *storage.Store // nil when scores cannot be kept
	notSaved           bool           // the last score did not reach the store's file
	playerID           string
	playerName         string
	leaderboardEntries []storage.LeaderboardEntry
	leaderboardDate    string
	leaderboardTab     string // "daily" or "alltime"
}

// NewModel creates a new UI model starting at the title screen
func NewModel(seed int64, useUnicode bool) Model {
	glyphs := constants.ASCIIGlyphs
	if useUnicode {
		glyphs = constants.UnicodeGlyphs
	}

	return Model{
		runState:   constants.RunStateTitle,
		glyphs:     glyphs,
		seed:       seed,
		useUnicode: useUnicode,
		quitting:   false,
	}
}

// NewModelWithStore creates a model that keeps its scores
func NewModelWithStore(seed int64, useUnicode bool, store *storage.Store, playerID, playerName string) Model {
	m := NewModel(seed, useUnicode)
	m.store = store
	m.playerID = playerID
	m.playerName = playerName
	return m
}

// Init initializes the model (required by bubbletea)
func (m Model) Init() tea.Cmd {
	return nil
}

// startNewRun begins a new roguelite run and starts floor 1
func (m *Model) startNewRun(isDaily bool) {
	seed := m.seed
	if isDaily {
		seed = daily.Seed()
	} else {
		m.seed++
	}
	m.run = game.NewRun(seed, m.useUnicode, isDaily)
	m.run.StartNextFloor()
	m.runState = constants.RunStatePlaying
}

// lostScore says whether the last score is still not in the store's file. A later
// save may have put it there.
func (m Model) lostScore() bool {
	return m.notSaved && (m.store == nil || !m.store.Saved())
}

// submitScore saves the run score to the store (if available)
func (m *Model) submitScore() {
	m.notSaved = m.store == nil
	if m.store == nil || m.run == nil {
		return
	}

	score := storage.Score{
		PlayerID:   m.playerID,
		PlayerName: m.playerName,
		Date:       daily.DateStringFor(m.run.StartedAt), // a daily belongs to the day it began
		Score:      m.run.TotalScore,
		Floors:     m.run.TotalFloorsCleared(),
		DurationMs: m.run.TotalTime().Milliseconds(),
		Seed:       m.run.Seed,
		IsDaily:    m.run.IsDaily,
	}
	m.notSaved = m.store.SubmitScore(score) != nil
}
