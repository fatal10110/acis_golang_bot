package botclient

import (
	"slices"
	"sync"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The fleet's memory of deadly spots (#1564): what the stays and the deaths of
// every bot of the process at a spot gave within a window, and the bar a spot
// earns by it. Both brains write the record (NoteDeath, NoteStay); only the
// new brain reads the bar (FleetBar, PQ11). The per-bot repeated-death breaker
// (#773) bars a spot that spawns the monster that killed the bot, so each of
// 297 bots learned the five azit spots alone; this is the memory it lacks.
//
// The thresholds were chosen by replaying the outcome log and the "bot: died"
// lines (every monster death with a spot held, the way there included, which is
// what NoteDeath records) of runs 54a3822 (2026-12-23T17:10Z to 2026-12-24T17:14Z,
// 27,953 stays, 10,636 deaths) and a0f1252 (2026-12-21T21:19Z to 12-22T21:15Z, 15,309
// stays, 5,401 deaths): the rule below bars the five azit spots and no other spot
// in either run. In 54a3822 the 427 stays it forgoes gave 2.6 M exp, no adena, 23
// kills and 300 deaths; in a0f1252 the 65 stays gave 1.4 M exp, no adena, 8 kills
// and 59 deaths. With three stays (the first guess) nine more spots were barred in
// 54a3822, among them schuttgart14_2214_03m1: three stays worth 24 M exp and 94 kills.
const (
	// FleetWindow is how long an event counts: a spot's evidence ages out after
	// it, so a bar lasts at most this long past the last death. Six hours is
	// long enough for ten deaths at a spot the fleet visits a few times an
	// hour, short enough for a changed server or a stronger fleet to be tried.
	FleetWindow = 6 * time.Hour
	// FleetMinDeaths are the deaths (monsters', not players') of the bots in
	// reach of the asking bot's level a spot needs in the window to be barred:
	// below it a hard day at a good spot (oren22_2219_p15m1: 152 deaths over
	// 1161 kills) is no evidence.
	FleetMinDeaths = 10
	// FleetMinBots are the distinct bots among those deaths: one bot that dies
	// again and again is the breaker's, not the fleet's.
	FleetMinBots = 3
	// FleetMinStays are the stays of the window the spot's record holds: the
	// kills are counted at a stay's end, so a record with no stays has no
	// kills to weigh the deaths by (a process with no outcome log or spot
	// table reports none) and bars nothing. Deaths on the way there reach the
	// record before the stays that would show the kills, so with fewer stays a
	// good spot is barred on the first deaths of the fleet's visit: ten.
	FleetMinStays = 10
	// FleetKillsPerDeath is the most kills per death a barred spot shows: the
	// azit spots 0.00 to 0.14, the spots that earn 4 and more. A kill count
	// is what separates them, not the number of deaths. At 0.2 two more spots
	// were barred in 54a3822 (3 stays, 3 kills), at 0.15 none.
	FleetKillsPerDeath = 0.15
	// FleetBand is how many levels apart an event and the bot asking may be to
	// count for it: a spot good for level 76 may be deadly at 67 (and the
	// deaths of the 67s say nothing of the 76s), so a bot reads the events of
	// bots within the band of its own level (the width of the spot table's
	// bands, tableBandWidth).
	FleetBand = 5
	// FleetWipe is how close two deaths of party members at a spot are one
	// event: a party's wipe is one event, not nine.
	FleetWipe = 30 * time.Second

	// fleetProbeDeaths and fleetProbeBots are the evidence that lets a spot in
	// at one claim at a time: as the deaths of a barred spot age out of the
	// window and its tally falls under a bar's, it is tried again by few while
	// at least these remain. Deaths that came close together age out
	// together, so the phase can be short; the bar is back when the deaths of
	// the probe bring the tally to a bar's again.
	fleetProbeDeaths = FleetMinDeaths / 2
	fleetProbeBots   = 2
	// fleetRing is how many events a spot keeps: the latest ones, which bounds
	// the record at spots times fleetRing events, whatever the traffic.
	fleetRing = 64
)

// fleetEvent is one event of a spot's record: a death of a bot at it (kills
// unused) or the end of a stay (kills the monsters the bot killed in it).
type fleetEvent struct {
	at    time.Time
	level int32
	bot   int32
	// npc is the template of the monster that killed the bot, 0 for a stay.
	npc   int32
	kills int32
	death bool
}

// spotLedger is a spot's record: a ring of its latest events.
type spotLedger struct {
	ring [fleetRing]fleetEvent
	next int
	n    int
	// wiped is when the latest party death was counted (FleetWipe).
	wiped time.Time
}

func (l *spotLedger) add(e fleetEvent) {
	l.ring[l.next] = e
	l.next = (l.next + 1) % fleetRing
	l.n = min(l.n+1, fleetRing)
}

// fleetTally is what the events of a spot in reach of a bot's level hold.
type fleetTally struct {
	Deaths, Bots, Stays, Kills int
	// Killer is the template of the monster that killed most of the bots, 0
	// with no death.
	Killer int32
}

// tally counts the events within FleetWindow of now by bots within FleetBand
// levels of level.
func (l *spotLedger) tally(level int32, now time.Time) fleetTally {
	var t fleetTally
	var bots [fleetRing]int32
	var npcs [fleetRing]int32
	var counts [fleetRing]int
	nb, nn, most := 0, 0, 0
	for i := range l.n {
		e := &l.ring[i]
		if age := now.Sub(e.at); age < 0 || age >= FleetWindow || max(e.level-level, level-e.level) > FleetBand {
			continue
		}
		if !e.death {
			t.Stays++
			t.Kills += int(e.kills)
			continue
		}
		t.Deaths++
		if !slices.Contains(bots[:nb], e.bot) {
			bots[nb] = e.bot
			nb++
		}
		k := 0
		for k < nn && npcs[k] != e.npc {
			k++
		}
		if k == nn {
			npcs[nn], counts[nn] = e.npc, 0
			nn++
		}
		counts[k]++
		if counts[k] > most {
			most, t.Killer = counts[k], e.npc
		}
	}
	t.Bots = nb
	return t
}

// fewKills is whether the tally shows next to no kills for its deaths.
func (t fleetTally) fewKills() bool { return float64(t.Kills) <= FleetKillsPerDeath*float64(t.Deaths) }

func (t fleetTally) barred() bool {
	return t.Deaths >= FleetMinDeaths && t.Bots >= FleetMinBots && t.Stays >= FleetMinStays && t.fewKills()
}

func (t fleetTally) probe() bool {
	return t.Deaths >= fleetProbeDeaths && t.Bots >= fleetProbeBots && t.Stays >= FleetMinStays && t.fewKills()
}

// spotDeaths is the process's record of its spots' deaths and stays, owned by
// the SpotRegistry that holds it: mu guards every field, and no other lock is
// taken under it. Its map is keyed by the spot's maker, filled lazily, so it
// holds at most one ledger of fleetRing events per spot of the registry.
type spotDeaths struct {
	mu      sync.RWMutex
	ledgers map[string]*spotLedger
	// noted are the lines logged once a spot (FleetNoted).
	noted map[string]bool
}

// NoteDeath records a death of the bot of object id bot at level at spot i, to
// the monster of template npc, while it held the spot's claim or farmed beside
// it (the way there included): the caller counts only a monster's death, never
// a player's or a GM's, nor one the bot entered the world with. A party's
// member deaths within FleetWipe of the latest one at the spot are the same
// event (party). An index out of the registry is no spot.
func (r *SpotRegistry) NoteDeath(i int, level, bot, npc int32, party bool, now time.Time) {
	if i < 0 || i >= len(r.spots) {
		return
	}
	d := &r.fleet
	d.mu.Lock()
	defer d.mu.Unlock()
	l := d.ledger(r.spots[i].Maker)
	if party {
		if !l.wiped.IsZero() && now.Sub(l.wiped) < FleetWipe && now.Sub(l.wiped) >= 0 {
			return
		}
		l.wiped = now
	}
	l.add(fleetEvent{at: now, level: level, bot: bot, npc: npc, death: true})
}

// NoteStay records the end of a stay of the bot of object id bot at level at
// spot i, in which it killed kills monsters. An index out of the registry is no
// spot.
func (r *SpotRegistry) NoteStay(i int, level, bot int32, kills int, now time.Time) {
	if i < 0 || i >= len(r.spots) {
		return
	}
	d := &r.fleet
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ledger(r.spots[i].Maker).add(fleetEvent{at: now, level: level, bot: bot, kills: int32(min(kills, 1<<20))})
}

func (d *spotDeaths) ledger(maker string) *spotLedger {
	if d.ledgers == nil {
		d.ledgers = make(map[string]*spotLedger)
	}
	l := d.ledgers[maker]
	if l == nil {
		l = new(spotLedger)
		d.ledgers[maker] = l
	}
	return l
}

// FleetVerdict is what the record says of a spot to a bot: Barred when it
// holds no claim of the bot's level may take, with the evidence it rests on
// (Deaths, Bots, Stays and Kills of the bots within FleetBand levels of the
// bot, Killer the monster that killed most of them).
type FleetVerdict struct {
	Barred bool
	// Probe is set when the spot is barred only because the evidence is half
	// of a bar's and a bot holds it: tried again by few, one claim at a time.
	Probe  bool
	Deaths int
	Bots   int
	Stays  int
	Kills  int
	Killer int32
}

// FleetBar is what the fleet's record says of spot sp to a bot of level level
// at now. holds is whether the bot holds sp's claim itself: a claim already
// held is never taken from it by the record, and does not count against a
// spot's probe. A spot with no events, or one this registry does not hold, is
// open. Only the new brain reads it (PQ11); the present brain picks as before.
func (r *SpotRegistry) FleetBar(sp *datapack.Spot, level int32, holds bool, now time.Time) FleetVerdict {
	if sp == nil || holds {
		return FleetVerdict{}
	}
	d := &r.fleet
	d.mu.RLock()
	l := d.ledgers[sp.Maker]
	var t fleetTally
	if l != nil {
		t = l.tally(level, now)
	}
	d.mu.RUnlock()
	v := FleetVerdict{Deaths: t.Deaths, Bots: t.Bots, Stays: t.Stays, Kills: t.Kills, Killer: t.Killer}
	switch {
	case t.barred():
		v.Barred = true
	case t.probe():
		// Tried again by few: one bot at a time. The registry's counts are read
		// apart from the record's lock, so two bots picking at once can both pass
		// this check: the probe is few, not one.
		if i, ok := r.Index(sp.Maker); ok && r.Held(i)+r.Beside(i) > 0 {
			v.Barred, v.Probe = true, true
		}
	}
	return v
}

// FleetNoted reports whether the line named kind about spot maker is logged for
// the first time: the fleet bar's lines go out once a spot, not once a pick.
func (r *SpotRegistry) FleetNoted(maker, kind string) bool {
	d := &r.fleet
	d.mu.Lock()
	defer d.mu.Unlock()
	key := kind + "/" + maker
	if d.noted[key] {
		return false
	}
	if d.noted == nil {
		d.noted = make(map[string]bool)
	}
	d.noted[key] = true
	return true
}
