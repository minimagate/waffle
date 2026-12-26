package delight

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"
)

type Moment struct {
	Now        time.Time
	Repo       string
	FirstToday bool
	Returning  bool
	Away       time.Duration
}

func (m Moment) Hour() int { return m.Now.Hour() }

func (m Moment) Night() bool { h := m.Hour(); return h >= 22 || h < 5 }

func (m Moment) Season() string {
	switch m.Now.Month() {
	case time.December, time.January, time.February:
		return "winter"
	case time.March, time.April, time.May:
		return "spring"
	case time.June, time.July, time.August:
		return "summer"
	}
	return "autumn"
}

func (m Moment) Christmas() bool {
	return m.Now.Month() == time.December && m.Now.Day() >= 24 && m.Now.Day() <= 26
}

func (m Moment) NewYear() bool {
	mo, d, h := m.Now.Month(), m.Now.Day(), m.Hour()
	return (mo == time.December && d == 31 && h >= 23) || (mo == time.January && d == 1 && h < 2)
}

func (m Moment) Halloween() bool { return m.Now.Month() == time.October && m.Now.Day() == 31 }

func (m Moment) Variant(frame int) Variant {
	return Variant{Hat: m.Christmas(), Moon: m.Night(), Steam: m.Hour() >= 6 && m.Hour() < 11, Frame: frame}
}

type memory struct {
	LastSeen time.Time            `json:"last_seen"`
	Repos    map[string]time.Time `json:"repos"`
	Greeting string               `json:"greeting"`
}

func memPath(dataDir string) string { return filepath.Join(dataDir, "delight.json") }

func Remember(dataDir, repo string, now time.Time) Moment {
	var mem memory
	if b, err := os.ReadFile(memPath(dataDir)); err == nil {
		_ = json.Unmarshal(b, &mem)
	}
	if mem.Repos == nil {
		mem.Repos = map[string]time.Time{}
	}
	m := Moment{Now: now, Repo: repo}
	y1, m1, d1 := mem.LastSeen.Date()
	y2, m2, d2 := now.Date()
	m.FirstToday = mem.LastSeen.IsZero() || y1 != y2 || m1 != m2 || d1 != d2
	if last, ok := mem.Repos[repo]; ok {
		m.Away = now.Sub(last)
		m.Returning = m.Away > 3*24*time.Hour
	}
	return m
}

func Save(dataDir, repo, greeting string, now time.Time) {
	var mem memory
	if b, err := os.ReadFile(memPath(dataDir)); err == nil {
		_ = json.Unmarshal(b, &mem)
	}
	if mem.Repos == nil {
		mem.Repos = map[string]time.Time{}
	}
	mem.LastSeen = now
	mem.Repos[repo] = now
	if greeting != "" {
		mem.Greeting = greeting
	}
	b, _ := json.MarshalIndent(mem, "", "  ")
	_ = os.MkdirAll(dataDir, 0o755)
	_ = os.WriteFile(memPath(dataDir), b, 0o644)
}

func lastGreeting(dataDir string) string {
	var mem memory
	if b, err := os.ReadFile(memPath(dataDir)); err == nil {
		_ = json.Unmarshal(b, &mem)
	}
	return mem.Greeting
}

func pick(options []string, avoid string) string {
	if len(options) == 0 {
		return ""
	}
	for range 6 {
		s := options[rand.IntN(len(options))]
		if s != avoid {
			return s
		}
	}
	return options[0]
}

func Greeting(m Moment, dataDir string) string {
	var opts []string
	switch {
	case m.NewYear():
		opts = []string{"Happy new year. Fresh batter, fresh start.", "A new year on the griddle."}
	case m.Christmas() && m.Night():
		opts = []string{"A quiet Christmas night. Warm waffles, slow code.", "Silent night, compiling bright."}
	case m.Christmas():
		opts = []string{"Merry Christmas. Something small and good today?", "Christmas waffles are the best waffles.", "Happy holidays. The griddle is warm."}
	case m.Halloween():
		opts = []string{"Spooky batter tonight.", "Nothing scary here, only stack traces."}
	case m.Returning:
		opts = []string{"Back to " + m.Repo + ". It has been a while.", "Welcome back to " + m.Repo + ".", m.Repo + " missed you."}
	case m.Night():
		opts = []string{"Late night. Let's keep it small.", "The kitchen is quiet. Good time to think.", "Night shift. Easy on the syrup."}
	case m.Now.Weekday() == time.Monday && m.Hour() < 12:
		opts = []string{"Monday morning. One thing at a time.", "New week, warm griddle."}
	case m.Now.Weekday() == time.Friday && m.Hour() >= 14:
		opts = []string{"Friday afternoon. Nothing risky, nothing big.", "Almost the weekend. Let's finish something."}
	case m.Hour() < 12 && m.FirstToday:
		opts = []string{"Good morning. Coffee first, then code.", "Morning. The griddle is heating up.", "First batch of the day."}
	case m.Hour() < 12:
		opts = []string{"Morning again.", "Another round before lunch."}
	case m.Hour() < 18:
		opts = []string{"Good afternoon.", "Afternoon batch.", "Steady afternoon. What are we making?"}
	default:
		opts = []string{"Good evening.", "Evening. Something small and satisfying?", "Golden hour for code."}
	}
	switch m.Season() {
	case "spring":
		opts = append(opts, "Spring batter, light and quick.")
	case "summer":
		opts = append(opts, "Summer heat. Keep the waffles crisp.")
	case "autumn":
		opts = append(opts, "Autumn. Maple season.")
	}
	return pick(opts, lastGreeting(dataDir))
}

var words = []string{"whisking", "griddling", "buttering", "drizzling", "pressing", "toasting", "flipping", "folding", "crisping", "sifting", "glazing", "stacking", "pouring", "warming", "dusting"}

func Word(prev string) string { return pick(words, prev) }

func EndLine(kind string) string {
	switch kind {
	case "syrup":
		return pick([]string{"golden.", "perfectly crisp.", "served."}, "")
	case "burnt":
		return pick([]string{"a little burnt.", "stuck to the griddle.", "overcooked."}, "")
	}
	return ""
}
