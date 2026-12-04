package main

import (
	"strings"
	"testing"
	"time"
)

// These tests drive the game's rules directly, without a window: crop growth, the seasons, the villagers' schedules, the shop's hours, shipping, gifts and staying up too late.

// newTestGame returns a new game with no save, on the first morning.
func newTestGame(t *testing.T) *Game {
	t.Helper()
	c, err := loadContent()
	if err != nil {
		t.Fatal(err)
	}
	return newGame(c, nil)
}

// at puts the player on c facing d, holding item.
func (g *Game) at(t *testing.T, c Cell, d dir, item string) {
	t.Helper()
	g.pos, g.from, g.facing, g.walk = c, c, d, 0
	for i := range g.bag.Len() {
		if g.bag.Slot(i).Item == item {
			g.selected = i
			return
		}
	}
	t.Fatalf("the bag has no %q", item)
}

// sleepNow ends the day in bed and closes the earnings.
func (g *Game) sleepNow(t *testing.T) {
	t.Helper()
	g.endDay(false)
	if g.mode != modeMenu || g.menu.kind != menuEarnings {
		t.Fatalf("mode %v after sleeping", g.mode)
	}
	g.pick("continue")
}

// plantTurnip tills and plants the tile below stand.
func plantTurnip(t *testing.T, g *Game) *plot {
	t.Helper()
	g.at(t, stand, dirDown, itemHoe)
	g.use()
	g.at(t, stand, dirDown, "turnip-seeds")
	g.use()
	p := g.plots[field]
	if p == nil || p.crop == nil {
		t.Fatalf("no turnip planted: %+v", p)
	}
	return p
}

// waterField waters the tile below stand.
func waterField(t *testing.T, g *Game) {
	t.Helper()
	g.at(t, stand, dirDown, itemWateringCan)
	g.use()
	if !g.plots[field].watered {
		t.Fatal("the field is not watered")
	}
}

func TestCropsGrowOnlyOnWateredDays(t *testing.T) {
	g := newTestGame(t)
	p := plantTurnip(t, g)
	turnip := g.c.crop("turnip")
	// Day 1 dry, day 2 watered, day 3 dry, days 4 and 5 watered.
	for day, watered := range []bool{false, true, false, true, true} {
		before := p.crop.Stage
		if watered {
			waterField(t, g)
		}
		g.sleepNow(t)
		want := before
		if watered {
			want++
		}
		if p.crop.Stage != want {
			t.Fatalf("day %d (watered %v): stage %d, want %d", day+1, watered, p.crop.Stage, want)
		}
		if p.watered {
			t.Fatalf("day %d: the soil stayed watered overnight", day+1)
		}
	}
	if !ripe(p.crop, turnip) {
		t.Fatalf("the turnip is not ripe after three watered days: %+v", p.crop)
	}
	// A ripe crop stays ripe and waits for the sickle.
	waterField(t, g)
	g.sleepNow(t)
	if p.crop.Stage != turnip.Stages-1 {
		t.Fatalf("a ripe turnip grew to stage %d", p.crop.Stage)
	}
	g.at(t, stand, dirDown, itemSickle)
	g.use()
	if p.crop != nil || g.bag.Count("turnip") != 1 {
		t.Fatalf("after harvesting: %+v, %d turnips", p.crop, g.bag.Count("turnip"))
	}
}

func TestCropsWitherWhenTheirSeasonEnds(t *testing.T) {
	g := newTestGame(t)
	days := g.c.calendar.DaysPerSeason
	g.clock.Day, g.day = days, days
	p := plantTurnip(t, g)
	waterField(t, g)
	g.sleepNow(t)
	if g.seasonDef().ID != "summer" || g.day != 1 {
		t.Fatalf("after the last day of spring: %s %d", g.seasonDef().ID, g.day)
	}
	if p.crop != nil || !p.dead {
		t.Fatalf("a turnip survived into summer: %+v", p)
	}
	g.at(t, stand, dirDown, "turnip-seeds")
	g.use()
	if p.crop != nil {
		t.Fatal("a turnip was planted in a withered plot")
	}
	g.at(t, stand, dirDown, itemSickle)
	g.use()
	if p.dead {
		t.Fatal("the sickle did not clear the withered crop")
	}
	g.at(t, stand, dirDown, "turnip-seeds")
	g.use()
	if p.crop != nil || !strings.Contains(g.message, "does not grow in Summer") {
		t.Fatalf("planted a turnip in summer: %+v, %q", p.crop, g.message)
	}
}

func TestVillagerFollowsItsSchedule(t *testing.T) {
	g := newTestGame(t)
	var ollie *villager
	for _, v := range g.people {
		if v.def.ID == "ollie" {
			ollie = v
		}
	}
	home, square, fieldEdge := Cell{22, 12}, Cell{24, 7}, Cell{15, 9}
	if ollie.at != home {
		t.Fatalf("Ollie wakes at %v, want %v", ollie.at, home)
	}
	// Each stop gives Ollie half an in-game hour to walk there.
	for _, want := range []struct {
		hour int
		at   Cell
	}{{8, home}, {9, square}, {12, square}, {13, fieldEdge}, {17, fieldEdge}, {18, home}} {
		for g.clock.Minute < want.hour*60+30 {
			g.update(time.Second/60, intent{})
		}
		if ollie.at != want.at || ollie.walk != 0 {
			t.Fatalf("at %s Ollie is at %v (walking %v), want %v", TimeOfDay(g.clock.Minute), ollie.at, ollie.walk, want.at)
		}
	}
	// Before the first stop of a day, a villager stays where the last stop of the day before left them.
	if got := ollie.def.target(3 * 60); got != home {
		t.Fatalf("at 03:00 Ollie's schedule says %v, want %v", got, home)
	}
}

func TestShopKeepsItsHours(t *testing.T) {
	g := newTestGame(t)
	counter := g.c.farm.find(tileCounter)
	g.at(t, counter.step(dirDown), dirUp, itemHoe)
	for _, tc := range []struct {
		minute int
		open   bool
	}{{8*60 + 59, false}, {9 * 60, true}, {16*60 + 59, true}, {17 * 60, false}} {
		g.clock.Minute = tc.minute
		g.use()
		if open := g.mode == modeMenu; open != tc.open {
			t.Fatalf("at %s the shop is open %v, want %v", TimeOfDay(tc.minute), open, tc.open)
		}
		if g.mode == modeMenu {
			g.closeMenu()
		}
	}
}

func TestShippingPaysOutAtNight(t *testing.T) {
	g := newTestGame(t)
	check(g.bag.AddAll("turnip", 3))
	bin := g.c.farm.find(tileBin)
	g.at(t, bin.step(dirDown), dirUp, "turnip")
	g.use()
	if g.coins != startCoins || g.bag.Count("turnip") != 0 {
		t.Fatalf("shipping paid at once or left turnips: %d coins, %d turnips", g.coins, g.bag.Count("turnip"))
	}
	g.at(t, bin.step(dirDown), dirUp, itemHoe)
	g.use()
	if len(g.shipped) != 1 {
		t.Fatalf("a tool went into the bin: %v", g.shipped)
	}
	g.endDay(false)
	if g.coins != startCoins+3*35 || g.menu.lines[0] != "3 × Turnip: 105g" || g.menu.lines[1] != "Total: 105g" || len(g.shipped) != 0 {
		t.Fatalf("after the night: %d coins, earnings %q, bin %v", g.coins, g.menu.lines, g.shipped)
	}
}

func TestGiftsOncePerDay(t *testing.T) {
	g := newTestGame(t)
	var ollie *villager
	for _, v := range g.people {
		if v.def.ID == "ollie" {
			ollie = v
		}
	}
	check(g.bag.AddAll("melon", 2))
	g.at(t, ollie.at.step(dirUp), dirDown, "melon")
	g.use()
	if g.friendship["ollie"] != giftLoved || g.bag.Count("melon") != 1 {
		t.Fatalf("after a loved gift: friendship %d, %d melons", g.friendship["ollie"], g.bag.Count("melon"))
	}
	g.use()
	if g.friendship["ollie"] != giftLoved || g.bag.Count("melon") != 1 {
		t.Fatalf("a second gift on the same day was taken: friendship %d", g.friendship["ollie"])
	}
	g.sleepNow(t)
	g.at(t, ollie.at.step(dirUp), dirDown, itemHoe)
	g.use()
	if g.friendship["ollie"] != giftLoved || !strings.Contains(g.message, "Nice to see you again") {
		t.Fatalf("a tool was given as a gift: friendship %d, %q", g.friendship["ollie"], g.message)
	}
}

func TestStayingUpTooLateEndsTheDay(t *testing.T) {
	g := newTestGame(t)
	cal := g.c.calendar
	step := time.Second / 60
	for g.day == 1 {
		g.update(step, intent{})
	}
	if g.mode != modeMenu || !strings.Contains(g.menu.lines[0], "collapsed") {
		t.Fatalf("after staying up: mode %v, menu %+v", g.mode, g.menu)
	}
	if g.clock.Minute != cal.WakeHour*60 || g.pos != g.c.farm.Start {
		t.Fatalf("woke at %s on %v", TimeOfDay(g.clock.Minute), g.pos)
	}
}

func TestWateringCanEmptiesAndRefills(t *testing.T) {
	g := newTestGame(t)
	g.water = 0
	plantTurnip(t, g)
	g.at(t, stand, dirDown, itemWateringCan)
	g.use()
	if g.plots[field].watered {
		t.Fatal("an empty can watered the field")
	}
	pond := Cell{3, 11}
	g.at(t, pond, dirDown, itemWateringCan)
	g.use()
	if g.water != g.c.canCapacity() {
		t.Fatalf("water %d after filling at the pond", g.water)
	}
}

func TestWalkingTurnsBeforeMoving(t *testing.T) {
	g := newTestGame(t)
	step := time.Second / 60
	start := g.pos
	g.update(step, intent{dir: dirRight, turned: true})
	g.update(step, intent{})
	if g.pos != start || g.facing != dirRight {
		t.Fatalf("a tap moved the player to %v facing %v", g.pos, g.facing)
	}
	for range 10 {
		g.update(step, intent{dir: dirRight})
	}
	if g.pos != start.step(dirRight) {
		t.Fatalf("holding right left the player at %v", g.pos)
	}
}

// TestMidnightWakeHourKeepsTheDate checks that a calendar waking at hour 0 starts a new game on day 1, loads a save on its own day and still moves one day per night.
func TestMidnightWakeHourKeepsTheDate(t *testing.T) {
	c, err := loadContent()
	if err != nil {
		t.Fatal(err)
	}
	cal := *c.calendar
	cal.WakeHour, cal.PassOutHour = 0, 22
	if err := cal.validate(); err != nil {
		t.Fatal(err)
	}
	c.calendar = &cal
	g := newGame(c, nil)
	if g.day != 1 || g.clock.Day != 1 || g.clock.Minute != 0 {
		t.Fatalf("new game on day %d (clock day %d, minute %d)", g.day, g.clock.Day, g.clock.Minute)
	}
	g.sleepNow(t)
	if g.day != 2 || g.clock.Minute != 0 {
		t.Fatalf("after one night: day %d, minute %d", g.day, g.clock.Minute)
	}
	s := g.snapshot()
	if err := g.checkSave(&s); err != nil {
		t.Fatal(err)
	}
	g.restore(&s)
	if g.day != 2 || g.season != 0 || g.clock.Minute != 0 {
		t.Fatalf("loaded the day-2 save on season %d day %d, minute %d", g.season, g.day, g.clock.Minute)
	}
}
