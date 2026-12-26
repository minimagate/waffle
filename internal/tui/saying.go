package tui

import (
	"errors"
	"image/color"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/michelangelogubinelli/waffle/internal/greetings"
)

const (
	sayingFade   = 900 * time.Millisecond
	sayingRest   = 2 * time.Minute
	sayingDrift  = 25 * time.Minute
	sayingLong   = 5 * time.Minute
	sayingMemory = 16
)

type saying struct {
	text     string
	at       time.Time
	period   string
	recent   []string
	rng      *rand.Rand
	south    bool
	firstRun bool
	away     time.Duration
	greeted  bool
	born     time.Time
	turns    int
}

func newSaying(dataDir string) saying {
	s := saying{
		rng:   rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
		south: greetings.Southern(greetings.LocalZone()),
		born:  time.Now(),
	}
	fi, err := os.Stat(filepath.Join(dataDir, "history.jsonl"))
	switch {
	case err == nil:
		s.away = time.Since(fi.ModTime())
	case errors.Is(err, os.ErrNotExist):
		s.firstRun = true
	}
	return s
}

func (s *saying) next(lastTurn time.Duration) {
	now := time.Now()
	m := greetings.Moment{Now: now, South: s.south, Session: now.Sub(s.born), Turns: s.turns, LastTurn: lastTurn}
	if !s.greeted {
		m.FirstRun, m.Away, s.greeted = s.firstRun, s.away, true
	}
	s.text = greetings.Pick(m, s.recent, s.rng)
	s.at, s.period = now, greetings.Period(now)
	s.recent = append(s.recent, s.text)
	if len(s.recent) > sayingMemory {
		s.recent = s.recent[len(s.recent)-sayingMemory:]
	}
}

func (s *saying) turnDone(took time.Duration) {
	s.turns++
	if time.Since(s.at) >= sayingRest || took >= sayingLong {
		s.next(took)
	}
}

func (s *saying) drift() {
	if s.text != "" && (greetings.Period(time.Now()) != s.period || time.Since(s.at) >= sayingDrift) {
		s.next(0)
	}
}

func (s *saying) fading() bool { return s.text != "" && time.Since(s.at) < sayingFade }

func (m *model) sayingLine() string {
	s := m.saying
	if s.text == "" {
		return ""
	}
	k := min(1, float64(time.Since(s.at))/float64(sayingFade))
	k = 1 - math.Pow(1-k, 3)
	from, to := rgb(m.th.boxBg), rgb(m.th.faint.GetForeground())
	var c [3]uint8
	for i := range c {
		c[i] = uint8(math.Round(from[i] + (to[i]-from[i])*k))
	}
	st := lipgloss.NewStyle().Foreground(color.RGBA{c[0], c[1], c[2], 0xff}).Italic(true)
	return margin + " " + st.Render(clip(s.text, m.width-gutterWidth))
}
