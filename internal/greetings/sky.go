package greetings

import (
	"math"
	"os"
	"strings"
	"time"
)

const synodicMonth = 29.530588853

var newMoonEpoch = time.Date(2000, 1, 6, 18, 14, 0, 0, time.UTC)

func moonAge(t time.Time) float64 {
	days := t.Sub(newMoonEpoch).Hours() / 24
	age := math.Mod(days, synodicMonth)
	if age < 0 {
		age += synodicMonth
	}
	return age
}

func fullMoon(t time.Time) bool {
	return math.Abs(moonAge(t)-synodicMonth/2) <= 1
}

func newMoon(t time.Time) bool {
	a := moonAge(t)
	return a <= 1 || a >= synodicMonth-1
}

type turning int

const (
	marchEquinox turning = iota
	juneSolstice
	septemberEquinox
	decemberSolstice
)

var turningTerms = [4][5]float64{
	{2451623.80984, 365242.37404, 0.05169, -0.00411, -0.00057},
	{2451716.56767, 365241.62603, 0.00325, 0.00888, -0.00030},
	{2451810.21715, 365242.01767, -0.11575, 0.00337, 0.00078},
	{2451900.05952, 365242.74049, -0.06223, -0.00823, 0.00032},
}

func turningOf(year int, k turning) time.Time {
	y := float64(year-2000) / 1000
	c := turningTerms[k]
	jde := c[0] + c[1]*y + c[2]*y*y + c[3]*y*y*y + c[4]*y*y*y*y
	return time.Unix(int64(math.Round((jde-2440587.5)*86400)), 0).UTC()
}

func sameDay(a, b time.Time) bool {
	b = b.In(a.Location())
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

func turningToday(t time.Time) (turning, bool) {
	for k := marchEquinox; k <= decemberSolstice; k++ {
		if sameDay(t, turningOf(t.Year(), k)) {
			return k, true
		}
	}
	return 0, false
}

func daysSince(t, event time.Time) int {
	y, m, d := event.In(t.Location()).Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, t.Location())
	return int(t.Sub(start).Hours() / 24)
}

func clockShift(t time.Time) int {
	_, now := t.Zone()
	_, before := t.Add(-36 * time.Hour).Zone()
	switch {
	case now > before:
		return 1
	case now < before:
		return -1
	}
	return 0
}

var southernZones = []string{
	"Australia/", "Antarctica/", "America/Argentina/", "America/Sao_Paulo", "America/Santiago",
	"America/Montevideo", "America/Asuncion", "America/La_Paz", "America/Lima", "America/Cuiaba",
	"America/Campo_Grande", "America/Recife", "America/Bahia", "America/Fortaleza", "America/Maceio",
	"America/Punta_Arenas", "Africa/Johannesburg", "Africa/Maputo", "Africa/Harare", "Africa/Lusaka",
	"Africa/Windhoek", "Africa/Gaborone", "Africa/Maseru", "Africa/Mbabane", "Africa/Luanda",
	"Africa/Lubumbashi", "Africa/Blantyre", "Africa/Dar_es_Salaam", "Indian/Mauritius", "Indian/Reunion",
	"Indian/Antananarivo", "Pacific/Auckland", "Pacific/Chatham", "Pacific/Fiji", "Pacific/Tongatapu",
	"Pacific/Apia", "Pacific/Noumea", "Pacific/Efate", "Pacific/Port_Moresby", "Pacific/Tahiti",
	"Pacific/Rarotonga", "Pacific/Easter", "Atlantic/Stanley", "Atlantic/South_Georgia",
}

func Southern(zone string) bool {
	for _, z := range southernZones {
		if strings.HasPrefix(zone, z) {
			return true
		}
	}
	return false
}

func LocalZone() string {
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" {
		return tz
	}
	if p, err := os.Readlink("/etc/localtime"); err == nil {
		if _, name, ok := strings.Cut(p, "zoneinfo/"); ok {
			return name
		}
	}
	return ""
}
