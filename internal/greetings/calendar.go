package greetings

import "time"

func on(month time.Month, day int) func(Moment) bool {
	return func(m Moment) bool { return m.Now.Month() == month && m.Now.Day() == day }
}

func between(month time.Month, from, to int) func(Moment) bool {
	return func(m Moment) bool { return m.Now.Month() == month && m.Now.Day() >= from && m.Now.Day() <= to }
}

func hours(from, to int) func(Moment) bool {
	return func(m Moment) bool { h := m.Now.Hour(); return h >= from && h < to }
}

func at(p ...period) func(Moment) bool {
	return func(m Moment) bool {
		now := periodOf(m.Now)
		for _, q := range p {
			if q == now {
				return true
			}
		}
		return false
	}
}

func weekday(d time.Weekday) func(Moment) bool {
	return func(m Moment) bool { return m.Now.Weekday() == d }
}

func all(conds ...func(Moment) bool) func(Moment) bool {
	return func(m Moment) bool {
		for _, c := range conds {
			if !c(m) {
				return false
			}
		}
		return true
	}
}

func night(m Moment) bool { h := m.Now.Hour(); return h >= 21 || h < 4 }

func greeting(m Moment) bool { return m.Turns == 0 }

type season int

const (
	winter season = iota
	spring
	summer
	autumn
)

func seasonOf(m Moment) season {
	s := season((int(m.Now.Month()) % 12) / 3)
	if m.South {
		s = (s + 2) % 4
	}
	return s
}

func inSeason(s season) func(Moment) bool {
	return func(m Moment) bool { return seasonOf(m) == s }
}

func turnedToday(north, south turning) func(Moment) bool {
	return func(m Moment) bool {
		k, ok := turningToday(m.Now)
		if m.South {
			return ok && k == south
		}
		return ok && k == north
	}
}

func afterTurning(north, south turning, from, to int) func(Moment) bool {
	return func(m Moment) bool {
		k := north
		if m.South {
			k = south
		}
		year := m.Now.Year()
		if k == decemberSolstice && m.Now.Month() < time.June {
			year--
		}
		d := daysSince(m.Now, turningOf(year, k))
		return d >= from && d <= to
	}
}

var lunarNewYears = map[int]struct {
	day    time.Time
	animal string
}{
	2027: {time.Date(2027, 2, 6, 0, 0, 0, 0, time.UTC), "Goat"},
	2028: {time.Date(2028, 1, 26, 0, 0, 0, 0, time.UTC), "Monkey"},
	2029: {time.Date(2029, 2, 13, 0, 0, 0, 0, time.UTC), "Rooster"},
	2030: {time.Date(2030, 2, 3, 0, 0, 0, 0, time.UTC), "Dog"},
	2031: {time.Date(2031, 1, 23, 0, 0, 0, 0, time.UTC), "Pig"},
	2032: {time.Date(2032, 2, 11, 0, 0, 0, 0, time.UTC), "Rat"},
	2033: {time.Date(2033, 1, 31, 0, 0, 0, 0, time.UTC), "Ox"},
	2034: {time.Date(2034, 2, 19, 0, 0, 0, 0, time.UTC), "Tiger"},
	2035: {time.Date(2035, 2, 8, 0, 0, 0, 0, time.UTC), "Rabbit"},
	2036: {time.Date(2036, 1, 28, 0, 0, 0, 0, time.UTC), "Dragon"},
}

func lunarDaysIn(m Moment) int {
	ny, ok := lunarNewYears[m.Now.Year()]
	if !ok {
		return -1
	}
	y, mo, d := m.Now.Date()
	return int(time.Date(y, mo, d, 0, 0, 0, 0, time.UTC).Sub(ny.day).Hours() / 24)
}

func lunarAnimal(t time.Time) string { return lunarNewYears[t.Year()].animal }

func lunarNewYear(from, to int) func(Moment) bool {
	return func(m Moment) bool { d := lunarDaysIn(m); return d >= from && d <= to }
}

func secondTuesdayOfOctober(m Moment) bool {
	return m.Now.Month() == time.October && m.Now.Weekday() == time.Tuesday && m.Now.Day() > 7 && m.Now.Day() <= 14
}

func lastDayOfMonth(m Moment) bool {
	return m.Now.AddDate(0, 0, 1).Day() == 1 && m.Now.Month() != time.December
}

func awayFor(from, to time.Duration) func(Moment) bool {
	return func(m Moment) bool { return m.Turns == 0 && m.Away >= from && m.Away < to }
}

func firstToday(m Moment) bool {
	if m.Turns != 0 || m.Away <= 0 || m.Away >= 3*24*time.Hour {
		return false
	}
	return !sameDay(m.Now, m.Now.Add(-m.Away))
}

func sessionLonger(d time.Duration) func(Moment) bool {
	return func(m Moment) bool { return m.Session >= d }
}

func lastTurnLonger(from, to time.Duration) func(Moment) bool {
	return func(m Moment) bool { return m.LastTurn >= from && m.LastTurn < to }
}

const day = 24 * time.Hour

var anytime = []string{
	"Ready when you are.",
	"No rush.",
	"Take it one square at a time.",
	"Whatever it is, we'll figure it out.",
	"Think out loud. I'm listening.",
	"Fresh from the iron.",
	"The batter's ready.",
	"Golden and crisp, that's the goal.",
	"A good day to make something.",
	"Simple things, done well.",
	"Small steps, warm syrup.",
	"Every pocket holds a little syrup.",
	"Breathe in, breathe out, ship it.",
	"Start anywhere. We'll find the thread.",
	"One good change at a time.",
	"Let's make something you'll be glad to read later.",
}

var rules = []rule{
	{"first run", 1000, func(m Moment) bool { return m.FirstRun && greeting(m) }, []string{
		"Welcome. The iron is warm and the batter's ready.",
		"Hello. Pull up a chair, we'll figure it out together.",
		"First waffle of many, I hope.",
		"Nice to meet you. Ask me anything about this code.",
	}},
	{"long away", 40, awayFor(14*day, 1<<62), []string{
		"It's been {days} days. Good to see you again.",
		"Welcome back. The kitchen missed you.",
		"{days} days away. Let's ease back in.",
	}},
	{"away", 25, awayFor(3*day, 14*day), []string{
		"Welcome back. It's been {days} days.",
		"A few days away. Fresh eyes are a gift.",
		"Back again. Let's see where we left off.",
	}},
	{"first today", 8, all(firstToday, hours(5, 12)), []string{
		"First session of the day. No rush.",
		"Morning. Let's start with something small.",
		"A new day, a clean iron.",
	}},

	{"long turn", 10, lastTurnLonger(5*time.Minute, 15*time.Minute), []string{
		"That was a long one. Worth the wait, I hope.",
		"Slow bake, golden edges.",
		"Long turn done. Take a breath.",
	}},
	{"marathon turn", 14, lastTurnLonger(15*time.Minute, 1<<62), []string{
		"That took a while. Thanks for your patience.",
		"A marathon of a turn. Time to look it over.",
	}},
	{"long session", 6, all(sessionLonger(90*time.Minute), func(m Moment) bool { return m.Session < 3*time.Hour }), []string{
		"Over an hour and a half in. A stretch might help.",
		"Long session. Water, maybe?",
		"You've been at it a while. Steady work.",
	}},
	{"marathon session", 12, sessionLonger(3 * time.Hour), []string{
		"{hours} hours in. You've earned a break.",
		"Marathon session. Remember to eat something.",
		"{hours} hours. Your back would like a stretch.",
	}},
	{"many turns", 5, func(m Moment) bool { return m.Turns >= 25 }, []string{
		"Lots of back and forth. We're getting somewhere.",
		"Many turns in. Good rhythm.",
	}},
	{"late and long", 10, all(sessionLonger(45*time.Minute), at(lateNight, smallHours)), []string{
		"It's late and you've been going a while. Tomorrow is fine too.",
		"The best ideas sometimes wait until morning.",
		"Late, and deep in it. Save, then sleep?",
	}},

	{"small hours", 3, at(smallHours), []string{
		"The quiet hours. Small steps only.",
		"Still up? The stars are too.",
		"The world's asleep. It's just us and the code.",
		"Small-hours ideas are best checked again in daylight.",
		"Deep night. Go gently.",
	}},
	{"dawn", 3, at(dawn), []string{
		"Early start. The world's still quiet.",
		"Up with the birds.",
		"Dawn coding. The best kind of calm.",
		"Before the day gets loud.",
	}},
	{"morning", 3, at(morning), []string{
		"Good morning.",
		"Morning. Coffee first, then code.",
		"A fresh morning, a fresh batch.",
		"Morning light, clear head.",
		"Good morning. What are we making?",
	}},
	{"midday", 3, at(midday), []string{
		"Lunchtime. Don't skip it.",
		"Midday. A good moment for a short walk.",
		"Noon already. Time flies when things compile.",
	}},
	{"afternoon", 3, at(afternoon), []string{
		"Good afternoon.",
		"Afternoon. Steady as she goes.",
		"The afternoon stretch. One thing at a time.",
		"Afternoon slump? A glass of water helps.",
		"Tea time is close.",
	}},
	{"golden hour", 3, at(goldenHour), []string{
		"Golden hour.",
		"The light's getting long.",
		"Late afternoon. Let's land something.",
	}},
	{"evening", 3, at(evening), []string{
		"Good evening.",
		"Evening. Something small and satisfying?",
		"The day is winding down.",
		"A quiet evening for quiet work.",
		"Evening light, slow pace.",
	}},
	{"late night", 3, at(lateNight), []string{
		"Late night. Let's keep it small.",
		"The night shift. Easy on the syrup.",
		"It's getting late. Save your work.",
		"Night owl mode.",
		"Quiet house, clear mind.",
	}},

	{"monday morning", 4, all(weekday(time.Monday), hours(5, 12)), []string{
		"Monday morning. Gently does it.",
		"New week, warm iron.",
		"A fresh week. Pick one thing to finish.",
	}},
	{"monday", 2, all(weekday(time.Monday), hours(12, 24)), []string{
		"Monday. It gets easier from here.",
		"Mondays are just a warm-up.",
	}},
	{"tuesday", 2, weekday(time.Tuesday), []string{
		"Tuesday. The week finds its rhythm.",
		"A good, ordinary Tuesday.",
	}},
	{"wednesday", 3, weekday(time.Wednesday), []string{
		"Wednesday. Halfway there.",
		"Midweek. Keep the pace kind.",
	}},
	{"thursday", 2, weekday(time.Thursday), []string{
		"Thursday. The weekend is in sight.",
		"Almost Friday.",
	}},
	{"friday morning", 3, all(weekday(time.Friday), hours(5, 15)), []string{
		"Friday. Let's finish something nice.",
		"Friday at last.",
	}},
	{"friday afternoon", 5, all(weekday(time.Friday), hours(15, 18)), []string{
		"Friday afternoon. Nothing risky, nothing big.",
		"The weekend is close. Ship small.",
		"Friday afternoon deploys are a bold choice.",
	}},
	{"friday evening", 6, all(weekday(time.Friday), hours(18, 24)), []string{
		"Friday evening. The weekend has officially started.",
		"It's the weekend. This can all wait until Monday.",
		"Friday night. Close the laptop soon?",
	}},
	{"saturday morning", 4, all(weekday(time.Saturday), hours(5, 12)), []string{
		"Saturday morning. Waffles taste better on weekends.",
		"A Saturday. Only fun projects allowed.",
	}},
	{"saturday", 3, all(weekday(time.Saturday), hours(12, 24)), []string{
		"Weekend coding. For the joy of it, I hope.",
		"Saturday. No standups today.",
	}},
	{"sunday morning", 4, all(weekday(time.Sunday), hours(5, 12)), []string{
		"Sunday morning. The slowest, best kind.",
		"Lazy Sunday. Let's tinker.",
	}},
	{"sunday", 3, all(weekday(time.Sunday), hours(12, 17)), []string{
		"Sunday. Keep it gentle.",
		"A Sunday afternoon project. Lovely.",
	}},
	{"sunday evening", 5, all(weekday(time.Sunday), hours(17, 24)), []string{
		"Sunday evening. Tomorrow can wait until tomorrow.",
		"The weekend's last light. Be kind to Monday you.",
	}},

	{"winter", 2, inSeason(winter), []string{
		"Winter. Warm drinks and warm waffles.",
		"Cold outside, cozy in here.",
		"Short days, long thoughts.",
		"A good season for slow, careful work.",
	}},
	{"spring", 2, inSeason(spring), []string{
		"Spring. Everything's growing, code included.",
		"Longer days, lighter moods.",
		"Windows open, fresh air, fresh ideas.",
	}},
	{"summer", 2, inSeason(summer), []string{
		"Summer. Keep the waffles crisp and the laptop cool.",
		"Long, light evenings.",
		"Summer pace. No hurry.",
	}},
	{"autumn", 2, inSeason(autumn), []string{
		"Autumn. Maple season.",
		"Crisp air, crisp edges.",
		"Leaves falling, tests passing.",
		"Sweater weather.",
	}},
	{"light returning", 3, afterTurning(decemberSolstice, juneSolstice, 1, 50), []string{
		"The days are getting a little longer now.",
		"A few more minutes of light every day.",
	}},
	{"light lingering", 3, afterTurning(juneSolstice, decemberSolstice, 1, 40), []string{
		"The evenings are still long. Enjoy them.",
		"Long light, slow evenings.",
	}},
	{"spring equinox", 20, turnedToday(marchEquinox, septemberEquinox), []string{
		"First day of spring.",
		"Equinox today. Day and night in balance, and spring ahead.",
		"Spring is officially here.",
	}},
	{"autumn equinox", 20, turnedToday(septemberEquinox, marchEquinox), []string{
		"First day of autumn. Maple season begins.",
		"Equinox today. Equal day, equal night.",
		"Autumn is officially here.",
	}},
	{"summer solstice", 20, turnedToday(juneSolstice, decemberSolstice), []string{
		"The longest day of the year. Plenty of light to work with.",
		"Summer solstice. The sun takes its time today.",
	}},
	{"winter solstice", 20, turnedToday(decemberSolstice, juneSolstice), []string{
		"The longest night of the year. From here, the light comes back.",
		"Winter solstice. Shortest day, coziest night.",
	}},
	{"full moon", 6, func(m Moment) bool { return fullMoon(m.Now) }, []string{
		"Full moon tonight.",
		"A full moon. Look up later.",
		"Full moon. Strange bugs are only folklore.",
	}},
	{"new moon", 4, func(m Moment) bool { return newMoon(m.Now) && night(m) }, []string{
		"New moon. A dark sky for stargazing.",
		"No moon tonight. A good night for the stars.",
	}},
	{"clocks forward", 12, func(m Moment) bool { return clockShift(m.Now) > 0 }, []string{
		"The clocks jumped forward. Be gentle with yourself today.",
		"Lighter evenings from here, one hour less sleep.",
	}},
	{"clocks back", 12, func(m Moment) bool { return clockShift(m.Now) < 0 }, []string{
		"The clocks went back. An extra hour, use it well.",
		"Darker evenings now. Lights on, cozy mode.",
	}},
	{"perseids", 10, all(func(m Moment) bool { return !m.South }, between(time.August, 11, 13), night), []string{
		"The Perseids are falling tonight. Look up.",
		"Shooting star season. Make a wish for green tests.",
	}},
	{"geminids", 10, all(between(time.December, 13, 14), night), []string{
		"The Geminids are out tonight. Bundle up and look up.",
		"Meteor shower tonight. Worth a peek outside.",
	}},
	{"quadrantids", 8, all(func(m Moment) bool { return !m.South }, between(time.January, 3, 4), night), []string{
		"Meteors tonight, if the sky is clear.",
	}},
	{"lyrids", 8, all(between(time.April, 21, 22), night), []string{
		"The Lyrids are falling tonight.",
	}},

	{"new year's eve", 20, all(on(time.December, 31), hours(0, 20)), []string{
		"The last day of the year. Let's end it kindly.",
		"New Year's Eve. One last commit for {year}?",
		"The final day of {year}. Thanks for building with me.",
	}},
	{"new year's night", 30, all(on(time.December, 31), hours(20, 24)), []string{
		"Almost {next}. Go celebrate, the code will keep.",
		"The year's last hours. Thank you for this one.",
		"Countdown soon. Close the laptop, raise a glass.",
	}},
	{"new year's day", 30, on(time.January, 1), []string{
		"Happy New Year.",
		"Happy {year}. Fresh batter, fresh start.",
		"A new year on the iron.",
		"Day one of {year}. No pressure.",
	}},
	{"new year's week", 8, between(time.January, 2, 7), []string{
		"New year, still finding the rhythm.",
		"Early {year}. Plenty of time ahead.",
		"A fresh year, gently.",
	}},
	{"first monday", 10, all(weekday(time.Monday), between(time.January, 2, 8)), []string{
		"First Monday of the year. Easy does it.",
	}},
	{"december", 6, between(time.December, 1, 23), []string{
		"December. Lights in every window.",
		"Holiday season is warming up.",
		"December evenings call for something warm.",
		"The year's winding down. Finish what matters.",
	}},
	{"christmas eve", 20, on(time.December, 24), []string{
		"Christmas Eve. Something small, then rest.",
		"'Twas the night before Christmas, and all through the repo...",
		"Christmas Eve. Cocoa and quiet code.",
	}},
	{"christmas", 20, on(time.December, 25), []string{
		"Merry Christmas.",
		"Merry Christmas. Thanks for spending a little of it here.",
		"Christmas waffles are the best waffles.",
		"Merry Christmas. Don't stay too long, there's pie.",
		"Snow on the roof, warmth inside. Merry Christmas.",
	}},
	{"day after christmas", 16, on(time.December, 26), []string{
		"The day after Christmas. Leftovers and light work.",
		"Still a little festive. Take it slow.",
		"Boxing Day. Leftovers for lunch, small tasks for later.",
	}},
	{"between the holidays", 14, between(time.December, 27, 30), []string{
		"The quiet days between the holidays.",
		"Nobody knows what day it is. That's fine.",
		"The strange, soft week at the end of the year.",
		"Holiday pace. Tidy things up, try something fun.",
	}},
	{"valentine's", 16, on(time.February, 14), []string{
		"Happy Valentine's Day. Be sweet to your future self.",
		"Valentine's Day. Love your code, a little.",
		"Roses are red, tests are green.",
	}},
	{"leap day", 20, on(time.February, 29), []string{
		"February 29. A bonus day, spend it well.",
		"Leap day. A whole extra day this year.",
	}},
	{"lunar new year", 20, lunarNewYear(0, 0), []string{
		"Happy Lunar New Year. Welcome, Year of the {animal}.",
		"Lunar New Year today. Wishing you a lucky year.",
	}},
	{"lunar new year days", 8, lunarNewYear(1, 3), []string{
		"The Year of the {animal} has begun.",
	}},
	{"pi day", 14, on(time.March, 14), []string{
		"Pi Day. 3.14159 and counting.",
		"Happy Pi Day. Waffles are round too, sometimes.",
	}},
	{"waffle day", 30, func(m Moment) bool { return on(time.March, 25)(m) || on(time.August, 24)(m) }, []string{
		"Waffle Day. Yes, it's a real day.",
		"Happy Waffle Day. Today's batch is on the house.",
		"It's Waffle Day. I'm feeling very celebrated.",
	}},
	{"april fools", 16, on(time.April, 1), []string{
		"April 1st. Every bug report today is suspicious.",
		"April Fools'. Trust, but verify.",
	}},
	{"earth day", 12, on(time.April, 22), []string{
		"Earth Day. Step outside for a minute.",
		"Happy Earth Day. The only planet with waffles.",
	}},
	{"may day", 10, on(time.May, 1), []string{
		"May 1st. Here's to everyone who works.",
		"May Day. A good day to rest a little.",
	}},
	{"day 100", 10, func(m Moment) bool { return m.Now.YearDay() == 100 }, []string{
		"Day 100 of {year}.",
	}},
	{"halfway", 10, func(m Moment) bool { return m.Now.Month() == time.July && m.Now.Day() == 2 }, []string{
		"Halfway through {year}.",
		"The year's halfway point. How's it going?",
	}},
	{"programmers' day", 20, func(m Moment) bool { return m.Now.YearDay() == 256 }, []string{
		"Programmers' Day, the 256th day of the year. Happy 0x100.",
		"Happy Programmers' Day. You're doing great.",
	}},
	{"pirate day", 12, on(time.September, 19), []string{
		"Talk Like a Pirate Day. Arr, let's ship it.",
	}},
	{"coffee day", 12, on(time.October, 1), []string{
		"International Coffee Day. Refill?",
		"Coffee Day. As if we needed a reason.",
	}},
	{"ada lovelace day", 14, secondTuesdayOfOctober, []string{
		"Ada Lovelace Day. To the first programmer.",
	}},
	{"spooky season", 8, between(time.October, 24, 30), []string{
		"Spooky season. Watch out for ghost processes.",
		"Halloween is close. Zombie processes are seasonal.",
	}},
	{"halloween", 20, on(time.October, 31), []string{
		"Happy Halloween.",
		"Halloween. Nothing scary here, only stack traces.",
		"Trick or treat? I'll take treat.",
		"Halloween night. Beware of off-by-one ghosts.",
	}},
	{"kindness day", 12, on(time.November, 13), []string{
		"World Kindness Day. Be kind to the next reader of this code.",
	}},
	{"friday the 13th", 12, func(m Moment) bool { return m.Now.Weekday() == time.Friday && m.Now.Day() == 13 }, []string{
		"Friday the 13th. Run the tests twice.",
		"Friday the 13th. Nothing's cursed, just untested.",
	}},
	{"new month", 6, func(m Moment) bool { return m.Now.Day() == 1 && m.Now.Month() != time.January }, []string{
		"A new month. Fresh page.",
		"{month} begins.",
	}},
	{"month's end", 5, lastDayOfMonth, []string{
		"Last day of {month}.",
		"{month} is wrapping up.",
	}},

	{"anytime", 2, func(Moment) bool { return true }, anytime},
}
