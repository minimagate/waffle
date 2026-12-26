package greetings

import (
	"math"
	"os"
	"strings"
	"time"
)

const synodicMonth = 29.530588853

var newMoonEpoch = time.Date(2000, 1, 6, 18, 14, 0, 0, time.UTC)

var phaseTerms = [2][15]float64{
	{-0.40720, 0.17241, 0.01608, 0.01039, 0.00739, -0.00514, 0.00208, -0.00111, -0.00057, 0.00056, -0.00042, 0.00042, 0.00038, -0.00024, -0.00017},
	{-0.40614, 0.17302, 0.01614, 0.01043, 0.00734, -0.00515, 0.00209, -0.00111, -0.00057, 0.00056, -0.00042, 0.00042, 0.00038, -0.00024, -0.00017},
}

func lunation(k int, full bool) time.Time {
	kf := float64(k)
	c := phaseTerms[0]
	if full {
		kf += 0.5
		c = phaseTerms[1]
	}
	t := kf / 1236.85
	rad := func(deg float64) float64 { return math.Mod(deg, 360) * math.Pi / 180 }
	jde := 2451550.09766 + 29.530588861*kf + 0.00015437*t*t - 0.000000150*t*t*t + 0.00000000073*t*t*t*t
	e := 1 - 0.002516*t - 0.0000074*t*t
	sun := rad(2.5534 + 29.10535670*kf - 0.0000014*t*t - 0.00000011*t*t*t)
	moon := rad(201.5643 + 385.81693528*kf + 0.0107582*t*t + 0.00001238*t*t*t - 0.000000058*t*t*t*t)
	f := rad(160.7108 + 390.67050284*kf - 0.0016118*t*t - 0.00000227*t*t*t + 0.000000011*t*t*t*t)
	node := rad(124.7746 - 1.56375588*kf + 0.0020672*t*t + 0.00000215*t*t*t)
	sin := math.Sin
	jde += c[0]*sin(moon) + c[1]*e*sin(sun) + c[2]*sin(2*moon) + c[3]*sin(2*f) +
		c[4]*e*sin(moon-sun) + c[5]*e*sin(moon+sun) + c[6]*e*e*sin(2*sun) +
		c[7]*sin(moon-2*f) + c[8]*sin(moon+2*f) + c[9]*e*sin(2*moon+sun) +
		c[10]*sin(3*moon) + c[11]*e*sin(sun+2*f) + c[12]*e*sin(sun-2*f) +
		c[13]*e*sin(2*moon-sun) + c[14]*sin(node) -
		0.00007*sin(moon+2*sun) + 0.00004*sin(2*moon-2*f) + 0.00004*sin(3*sun) +
		0.00003*sin(moon+sun-2*f) + 0.00003*sin(2*moon+2*f) - 0.00003*sin(moon+sun+2*f) +
		0.00003*sin(moon-sun+2*f) - 0.00002*sin(moon-sun-2*f) - 0.00002*sin(3*moon+sun) +
		0.00002*sin(4*moon)
	return julian(jde)
}

func julian(jde float64) time.Time {
	return time.Unix(int64(math.Round((jde-2440587.5)*86400)), 0).UTC()
}

func lunationNear(t time.Time) int {
	return int(math.Floor(t.Sub(newMoonEpoch).Hours() / 24 / synodicMonth))
}

func nearestPhase(t time.Time, full bool) time.Time {
	k := lunationNear(t)
	best := lunation(k, full)
	for _, j := range []int{k - 1, k + 1} {
		if p := lunation(j, full); absDur(p.Sub(t)) < absDur(best.Sub(t)) {
			best = p
		}
	}
	return best
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

const phaseWindow = 18 * time.Hour

func fullMoon(t time.Time) bool { return absDur(nearestPhase(t, true).Sub(t)) <= phaseWindow }

func newMoon(t time.Time) bool { return absDur(nearestPhase(t, false).Sub(t)) <= phaseWindow }

var beijing = time.FixedZone("China", 8*3600)

func lunarNewYearOf(year int) time.Time {
	from := time.Date(year, time.January, 21, 0, 0, 0, 0, beijing)
	k := lunationNear(from) - 1
	for lunation(k, false).Before(from) {
		k++
	}
	y, m, d := lunation(k, false).In(beijing).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

var lunarAnimals = []string{"Rat", "Ox", "Tiger", "Rabbit", "Dragon", "Snake", "Horse", "Goat", "Monkey", "Rooster", "Dog", "Pig"}

func lunarAnimal(t time.Time) string {
	y, mo, d := t.Date()
	localDate := time.Date(y, mo, d, 0, 0, 0, 0, time.UTC)
	if localDate.Before(lunarNewYearOf(y)) {
		y--
	}
	return lunarAnimals[((y-4)%12+12)%12]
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
	return julian(c[0] + c[1]*y + c[2]*y*y + c[3]*y*y*y + c[4]*y*y*y*y)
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
