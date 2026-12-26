package greetings

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Moment struct {
	Now      time.Time
	South    bool
	FirstRun bool
	Away     time.Duration
	Session  time.Duration
	Turns    int
	LastTurn time.Duration
}

type rule struct {
	name   string
	weight int
	when   func(Moment) bool
	lines  []string
}

func Pick(m Moment, recent []string, r *rand.Rand) string {
	type option struct {
		weight int
		lines  []string
	}
	var pool []option
	total := 0
	for _, ru := range rules {
		if !ru.when(m) {
			continue
		}
		var fresh []string
		for _, l := range ru.lines {
			if text := fill(l, m); !slices.Contains(recent, text) {
				fresh = append(fresh, text)
			}
		}
		if len(fresh) > 0 {
			pool = append(pool, option{ru.weight, fresh})
			total += ru.weight
		}
	}
	if total == 0 {
		return fill(anytime[r.IntN(len(anytime))], m)
	}
	n := r.IntN(total)
	for _, o := range pool {
		if n < o.weight {
			return o.lines[r.IntN(len(o.lines))]
		}
		n -= o.weight
	}
	return ""
}

func active(m Moment) []string {
	var names []string
	for _, ru := range rules {
		if ru.when(m) {
			names = append(names, ru.name)
		}
	}
	return names
}

func fill(line string, m Moment) string {
	if !strings.Contains(line, "{") {
		return line
	}
	return strings.NewReplacer(
		"{year}", strconv.Itoa(m.Now.Year()),
		"{next}", strconv.Itoa(m.Now.Year()+1),
		"{month}", m.Now.Month().String(),
		"{weekday}", m.Now.Weekday().String(),
		"{days}", strconv.Itoa(int(m.Away.Hours()/24)),
		"{hours}", hoursWord(m.Session),
		"{animal}", lunarAnimal(m.Now),
	).Replace(line)
}

var numberWords = []string{"Zero", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve"}

func hoursWord(d time.Duration) string {
	if h := int(d.Hours()); h < len(numberWords) {
		return numberWords[h]
	}
	return strconv.Itoa(int(d.Hours()))
}

type period int

const (
	smallHours period = iota
	dawn
	morning
	midday
	afternoon
	goldenHour
	evening
	lateNight
)

func periodOf(t time.Time) period {
	switch h := t.Hour(); {
	case h < 1:
		return lateNight
	case h < 5:
		return smallHours
	case h < 8:
		return dawn
	case h < 12:
		return morning
	case h < 14:
		return midday
	case h < 17:
		return afternoon
	case h < 18:
		return goldenHour
	case h < 22:
		return evening
	}
	return lateNight
}

func Period(t time.Time) string {
	return t.Format("2006-01-02") + "/" + strconv.Itoa(int(periodOf(t)))
}
