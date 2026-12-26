package greetings

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

func local(y int, mo time.Month, d, h int) time.Time {
	return time.Date(y, mo, d, h, 0, 0, 0, time.UTC)
}

func TestTurningsLandOnTheRightDay(t *testing.T) {
	cases := []struct {
		k    turning
		want time.Time
	}{
		{marchEquinox, time.Date(2026, 3, 20, 14, 46, 0, 0, time.UTC)},
		{juneSolstice, time.Date(2026, 6, 21, 8, 24, 0, 0, time.UTC)},
		{septemberEquinox, time.Date(2026, 9, 23, 0, 5, 0, 0, time.UTC)},
		{decemberSolstice, time.Date(2026, 12, 21, 20, 50, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		got := turningOf(2026, c.k)
		if d := got.Sub(c.want); d > 30*time.Minute || d < -30*time.Minute {
			t.Errorf("turning %d: got %v, want about %v", c.k, got, c.want)
		}
	}
}

func TestMoonPhases(t *testing.T) {
	cases := []struct {
		at   time.Time
		full bool
	}{
		{time.Date(2024, 1, 25, 17, 54, 0, 0, time.UTC), true},
		{time.Date(2024, 4, 8, 18, 21, 0, 0, time.UTC), false},
		{time.Date(2026, 12, 24, 1, 28, 0, 0, time.UTC), true},
	}
	for _, c := range cases {
		got := nearestPhase(c.at.Add(5*24*time.Hour), c.full)
		if d := absDur(got.Sub(c.at)); d > 10*time.Minute {
			t.Errorf("phase near %v: got %v", c.at, got)
		}
		if c.full && (!fullMoon(c.at) || newMoon(c.at)) || !c.full && (!newMoon(c.at) || fullMoon(c.at)) {
			t.Errorf("%v: wrong phase flags", c.at)
		}
	}
}

func TestLunarNewYear(t *testing.T) {
	want := map[int]string{
		2020: "01-25 Rat", 2021: "02-12 Ox", 2022: "02-01 Tiger", 2023: "01-22 Rabbit",
		2024: "02-10 Dragon", 2025: "01-29 Snake", 2026: "02-17 Horse", 2027: "02-06 Goat",
		2028: "01-26 Monkey", 2029: "02-13 Rooster", 2030: "02-03 Dog", 2031: "01-23 Pig",
		2032: "02-11 Rat", 2033: "01-31 Ox", 2034: "02-19 Tiger", 2035: "02-08 Rabbit", 2036: "01-28 Dragon",
	}
	for year, w := range want {
		day := lunarNewYearOf(year)
		if got := day.Format("01-02") + " " + lunarAnimal(day); got != w {
			t.Errorf("%d: got %s, want %s", year, got, w)
		}
	}
	if got := lunarAnimal(time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)); got != "Horse" {
		t.Errorf("before the new year the animal is still the old one, got %s", got)
	}
}

func TestOccasions(t *testing.T) {
	cases := []struct {
		m    Moment
		want []string
		not  []string
	}{
		{Moment{Now: local(2027, 12, 25, 10)}, []string{"christmas", "winter", "morning"}, []string{"december", "summer"}},
		{Moment{Now: local(2027, 12, 25, 10), South: true}, []string{"christmas", "summer"}, []string{"winter"}},
		{Moment{Now: local(2027, 12, 31, 22)}, []string{"new year's night", "late night"}, []string{"new year's eve"}},
		{Moment{Now: local(2027, 3, 20, 9)}, []string{"spring equinox"}, []string{"autumn equinox"}},
		{Moment{Now: local(2027, 3, 20, 9), South: true}, []string{"autumn equinox"}, []string{"spring equinox"}},
		{Moment{Now: local(2027, 12, 22, 9)}, []string{"winter solstice"}, []string{"light returning"}},
		{Moment{Now: local(2028, 1, 10, 9)}, []string{"light returning"}, nil},
		{Moment{Now: local(2027, 2, 6, 15)}, []string{"lunar new year"}, nil},
		{Moment{Now: local(2027, 3, 25, 15)}, []string{"waffle day"}, nil},
		{Moment{Now: local(2027, 9, 13, 15)}, []string{"programmers' day"}, nil},
		{Moment{Now: local(2028, 9, 12, 15)}, []string{"programmers' day"}, nil},
		{Moment{Now: local(2027, 10, 12, 15)}, []string{"ada lovelace day"}, nil},
		{Moment{Now: local(2027, 8, 13, 15)}, []string{"friday the 13th", "friday afternoon"}, nil},
		{Moment{Now: local(2027, 1, 4, 9)}, []string{"first monday", "monday morning", "new year's week"}, nil},
		{Moment{Now: local(2027, 4, 30, 9)}, []string{"month's end"}, nil},
		{Moment{Now: local(2027, 5, 2, 9), FirstRun: true}, []string{"first run"}, nil},
		{Moment{Now: local(2027, 5, 2, 9), FirstRun: true, Turns: 1}, nil, []string{"first run"}},
		{Moment{Now: local(2027, 5, 2, 9), Away: 20 * day}, []string{"long away"}, []string{"away", "first today"}},
		{Moment{Now: local(2027, 5, 2, 9), Away: 10 * time.Hour}, []string{"first today"}, []string{"away"}},
		{Moment{Now: local(2027, 5, 2, 23), Away: 2 * time.Hour}, nil, []string{"first today"}},
		{Moment{Now: local(2027, 5, 2, 23), Session: 4 * time.Hour}, []string{"marathon session", "late and long"}, []string{"long session"}},
		{Moment{Now: local(2027, 5, 2, 15), LastTurn: 7 * time.Minute}, []string{"long turn"}, []string{"marathon turn"}},
	}
	for _, c := range cases {
		got := active(c.m)
		for _, w := range c.want {
			if !slices.Contains(got, w) {
				t.Errorf("%v: missing %q in %v", c.m.Now, w, got)
			}
		}
		for _, n := range c.not {
			if slices.Contains(got, n) {
				t.Errorf("%v: unexpected %q in %v", c.m.Now, n, got)
			}
		}
	}
}

func TestClockShift(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	if got := clockShift(time.Date(2027, 3, 14, 12, 0, 0, 0, ny)); got != 1 {
		t.Errorf("spring forward: got %d", got)
	}
	if got := clockShift(time.Date(2027, 11, 7, 12, 0, 0, 0, ny)); got != -1 {
		t.Errorf("fall back: got %d", got)
	}
	if got := clockShift(time.Date(2027, 7, 1, 12, 0, 0, 0, ny)); got != 0 {
		t.Errorf("summer: got %d", got)
	}
}

func TestEveryHourOfTheYearHasAFreshLine(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	start := local(2027, 1, 1, 0)
	var recent []string
	for h := 0; h < 366*24; h += 5 {
		m := Moment{Now: start.Add(time.Duration(h) * time.Hour), Session: time.Duration(h%300) * time.Minute, Turns: h % 30}
		line := Pick(m, recent, r)
		if line == "" || strings.ContainsAny(line, "{}") || len(line) > 72 {
			t.Fatalf("%v: bad line %q", m.Now, line)
		}
		if slices.Contains(recent, line) {
			t.Fatalf("%v: %q repeated within the recent window", m.Now, line)
		}
		recent = append(recent, line)
		if len(recent) > 12 {
			recent = recent[1:]
		}
	}
}

func TestSouthernZones(t *testing.T) {
	if !Southern("Australia/Sydney") || !Southern("America/Argentina/Buenos_Aires") || Southern("Europe/Rome") || Southern("America/New_York") {
		t.Error("hemisphere detection is off")
	}
}
