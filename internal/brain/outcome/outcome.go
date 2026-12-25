package outcome

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// stayHitsMax bounds the monsters a stay follows from the bot's first landed
// hit to their death: a monster past it is not followed (botclient's
// stayHitsMax).
const stayHitsMax = 256

// Hooks are what the outcome reads from features above it (docs/new-brain.md
// section 5, the upward pairs of outcome). Each is a fact of the feature that
// owns it, set by that feature's wire and read when it is called, not when the
// outcome is wired: a feature above is wired after it. A nil one is that
// feature off, and its comment gives the answer then.
type Hooks struct {
	// Fought is the minutes of fighting the use meter has counted (usemeter's
	// Fought): 0, so a record has no fighting minutes.
	Fought func() float64
	// SummonOwner is the name of the player who owns summon id, as the pvp's
	// table of owners knows it (pvp's owners, filled from NPCInfo titles), ""
	// for none: a summon's hits are no player's, so a bot a summon alone
	// killed counts as killed by a monster only when a monster also hit it.
	SummonOwner func(id int32) string
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the outcome queue (cfg.Outcomes) and the spot table
	// (cfg.SpotTable); with neither no stay is recorded.
	Cfg *botclient.BrainConfig
	// Spots is the spot the bot farms and the model that prices it; nil is
	// spots off, which opens no stay.
	Spots *spots.Spots
	// Build is the kernel's build fact.
	Build func() facts.Build
	// EnteredDie reports whether the event being handled is the bot's own Die
	// as it entered the world dead (the kernel's record): not a death of the
	// stay.
	EnteredDie func() bool
}

// Outcome is the stay record of one bot: the stay it keeps while it farms a
// spot, owned by the brain's goroutine.
type Outcome struct {
	w     *botclient.World
	p     *botclient.Persona
	cfg   *botclient.BrainConfig
	spots *spots.Spots
	build func() facts.Build
	// entered is Deps.EnteredDie.
	entered func() bool
	hooks   Hooks
	stay    stay
}

// New returns the outcome of one bot.
func New(d Deps) *Outcome {
	return &Outcome{w: d.World, p: d.Persona, cfg: d.Cfg, spots: d.Spots, build: d.Build, entered: d.EnteredDie}
}

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (o *Outcome) Hooks() *Hooks {
	if o == nil {
		return nil
	}
	return &o.hooks
}

// active reports whether o has a world, a persona and a configuration to
// record by.
func (o *Outcome) active() bool { return o != nil && o.w != nil && o.p != nil && o.cfg != nil }

// recording reports whether a stay has anywhere to go: an outcome queue or a
// spot table.
func (o *Outcome) recording() bool { return o.cfg.Outcomes != nil || o.cfg.SpotTable != nil }

// stay is the spot stay the brain records (botclient.Outcome), owned by the
// brain goroutine. It opens when the bot first arrives at its spot, runs while
// the spot's arrived is set, pauses on a teleport and resumes on the next
// arrival at the same spot, and ends when the bot gives the spot up.
type stay struct {
	open bool
	idx  int
	rec  botclient.Outcome
	// since is when the running stretch began, zero while paused; fought, exp
	// and adena are the use meter's fighting minutes, the bot's experience and
	// its adena then, hp its HP at the last event.
	since  time.Time
	fought float64
	exp    int64
	adena  int64
	hp     int32
	// killSum and soloSum are the seconds from first hit to death of the
	// kills, all and not shared.
	killSum, soloSum float64
	// hits are the monsters the bot landed a hit on in the running stretch, at
	// most stayHitsMax.
	hits map[int32]stayHit
	// others are the monsters another attacker hit in the running stretch
	// before the bot landed a hit on them, at most stayHitsMax: a kill the bot
	// finishes on one of them is shared.
	others map[int32]struct{}
	// The spot table's feed (feed): fedMin the minutes of the stay fed so far,
	// deaths the monster deaths not yet fed, monsterDied that the Die being
	// applied is one (Dying) and grouped that the bot was in a party during the
	// stay, which feeds nothing more.
	fedMin      float64
	deaths      int
	monsterDied bool
	grouped     bool
}

// stayHit is a monster the bot landed a hit on: when it first did and whether
// another attacker hit the monster too.
type stayHit struct {
	first  time.Time
	shared bool
}

func (st *stay) running() bool { return st.open && !st.since.IsZero() }

// fought is the use meter's fighting minutes, 0 without it.
func (o *Outcome) fought() float64 {
	if o.hooks.Fought == nil {
		return 0
	}
	return o.hooks.Fought()
}

// Arrive opens the stay at the spot the bot just arrived at, or resumes the one
// open there, at now (spots' StayArrive). Nothing without an outcome queue or a
// spot table, or a spot farmed.
func (o *Outcome) Arrive(now time.Time) {
	if !o.active() || !o.recording() {
		return
	}
	st, farm := &o.stay, o.spots.Farm()
	if o.spots.Spot(farm.Spot) == nil {
		return
	}
	if st.open && st.idx != farm.Spot {
		o.End(now)
	}
	if !st.open {
		*st = stay{open: true, idx: farm.Spot, rec: o.record(farm, now)}
	}
	if st.since.IsZero() {
		s := &o.w.Self
		st.since, st.fought, st.exp, st.adena, st.hp = now, o.fought(), s.Exp, view.Adena(o.w), s.HP
	}
	if o.w.Party.In() {
		// Not a solo stay: the spot table takes nothing of it from now on.
		st.grouped = true
	}
}

// record is the record of a stay opening at now: the spot, the bot and the
// model's estimate at arrival.
func (o *Outcome) record(farm spots.Farm, now time.Time) botclient.Outcome {
	s := &o.w.Self
	sp := o.spots.Spot(farm.Spot)
	var bd facts.Build
	if o.build != nil {
		bd = o.build()
	}
	margin := o.spots.SpotMargin(&bd)
	r := botclient.Outcome{
		Start: now.UTC(), Spot: sp.Maker, X: sp.Center.X, Y: sp.Center.Y,
		Class: s.ClassID, Level: s.Level, Role: o.p.Role.String(), Margin: max(margin, 0),
		Party:  1,
		Beside: farm.Beside, Earning: farm.Earning, Lower: farm.Lower,
	}
	if o.w.Party.In() {
		r.Party = 1 + len(o.w.Party.Members)
	}
	if margin > 0 {
		var c spots.Crew
		if h := o.spots.Hooks(); h != nil && h.Crew != nil {
			c = h.Crew(now)
		}
		if kill, die, ok := o.spots.PackFight(sp, &bd, margin, c); ok {
			r.ModelKill, r.ModelDie = &kill, &die
		}
	}
	return r
}

// Pause folds the running stretch into the record at now: the bot left the
// spot's centre by a teleport.
func (o *Outcome) Pause(now time.Time) {
	if !o.active() {
		return
	}
	st := &o.stay
	if !st.running() {
		return
	}
	s, r := &o.w.Self, &st.rec
	r.Minutes += max(now.Sub(st.since).Minutes(), 0)
	r.Combat += o.fought() - st.fought
	r.Exp += s.Exp - st.exp
	r.Adena += view.Adena(o.w) - st.adena
	st.since, st.hits, st.others = time.Time{}, nil, nil
	o.feed(now, true)
}

// End ends the stay at now and hands its record to the outcome queue: the bot
// gave its spot up (spots' StayEnd).
func (o *Outcome) End(now time.Time) {
	if !o.active() || !o.stay.open {
		return
	}
	st := &o.stay
	o.Pause(now)
	r := &st.rec
	if r.Combat > 0 {
		r.HPPerCombatMinute = float64(r.HPLost) / r.Combat
	}
	if r.Kills > 0 {
		r.KillSeconds = st.killSum / float64(r.Kills)
	}
	if solo := r.Kills - r.Shared; solo > 0 {
		r.SoloKillSeconds = st.soloSum / float64(solo)
	}
	if o.cfg.Spots != nil {
		// The fleet's record: the kills of the stay weigh the deaths at the spot.
		o.cfg.Spots.NoteStay(st.idx, r.Level, o.w.Self.ObjectID, r.Kills, now)
	}
	if o.cfg.Outcomes != nil {
		o.cfg.Outcomes.Put(*r)
	}
	*st = stay{}
}

// Event feeds the open stay with ev at now, once the world applied it: the
// bot's deaths, and while the stay runs the drops in its HP and the monsters
// it hits and sees die.
func (o *Outcome) Event(ev botclient.Event, now time.Time) {
	if !o.active() || !o.stay.open {
		return
	}
	st, self := &o.stay, o.w.Self.ObjectID
	if d, ok := ev.(botclient.Die); ok && d.ObjectID == self && !o.enteredDie() {
		st.rec.Deaths++
		if st.monsterDied && st.running() {
			st.deaths++
		}
		st.monsterDied = false
		o.feed(now, true)
	}
	if !st.running() {
		return
	}
	o.feed(now, false)
	if hp := o.w.Self.HP; hp < st.hp {
		st.rec.HPLost += int64(st.hp - hp)
	}
	st.hp = o.w.Self.HP
	switch e := ev.(type) {
	case botclient.Attack:
		for _, h := range e.Hits {
			if e.AttackerID == self {
				if !h.Missed() {
					o.hit(h.TargetID, now)
				}
			} else {
				o.otherHit(e.AttackerID, h.TargetID)
			}
		}
	case botclient.MagicSkillUse:
		if e.CasterID == self {
			o.hit(e.TargetID, now.Add(e.HitTime))
		} else {
			o.otherHit(e.CasterID, e.TargetID)
		}
	case botclient.Die:
		delete(st.others, e.ObjectID)
		h, ok := st.hits[e.ObjectID]
		if !ok {
			return
		}
		delete(st.hits, e.ObjectID)
		sec := max(now.Sub(h.first).Seconds(), 0)
		st.rec.Kills++
		st.killSum += sec
		if h.shared {
			st.rec.Shared++
		} else {
			st.soloSum += sec
		}
	case botclient.DeleteObject:
		delete(st.hits, e.ObjectID)
		delete(st.others, e.ObjectID)
	}
}

// enteredDie reports whether the event being handled is the bot's own Die as
// it entered the world dead.
func (o *Outcome) enteredDie() bool { return o.entered != nil && o.entered() }

// hit follows monster id from the bot's first landed hit at at.
func (o *Outcome) hit(id int32, at time.Time) {
	st := &o.stay
	if _, ok := st.hits[id]; ok {
		return
	}
	if ob := o.w.Objects[id]; ob == nil || ob.Kind != botclient.KindNPC || ob.Dead || len(st.hits) >= stayHitsMax {
		return
	}
	if st.hits == nil {
		st.hits = make(map[int32]stayHit)
	}
	_, shared := st.others[id]
	delete(st.others, id)
	st.hits[id] = stayHit{first: at, shared: shared}
}

// otherHit notes that attacker, not the bot, hit or cast on monster target: the
// bot's kill of it is shared, whether the bot hit it first or hits it later in
// the running stretch. A cast on itself and a monster's hit or cast (a monster
// healing or buffing another) share nothing; a summon's do.
func (o *Outcome) otherHit(attacker, target int32) {
	if attacker == target {
		return
	}
	if ob := o.w.Objects[attacker]; ob != nil && ob.Kind == botclient.KindNPC && !ob.Summon {
		return
	}
	st := &o.stay
	if h, ok := st.hits[target]; ok {
		h.shared = true
		st.hits[target] = h
		return
	}
	if _, ok := st.others[target]; ok {
		return
	}
	if ob := o.w.Objects[target]; ob == nil || ob.Kind != botclient.KindNPC || ob.Dead || len(st.others) >= stayHitsMax {
		return
	}
	if st.others == nil {
		st.others = make(map[int32]struct{})
	}
	st.others[target] = struct{}{}
}

// Drank counts n of template id spent in combat (usemeter's meter) when it is
// an HP potion and the stay runs.
func (o *Outcome) Drank(id, n int32) {
	if !o.active() {
		return
	}
	if o.stay.running() && slices.Contains(o.p.Potions, id) {
		o.stay.rec.Potions += int64(n)
	}
}
