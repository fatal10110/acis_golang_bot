package training

import (
	"log/slog"
	"math"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// Point and Action are botclient's, named here for the signatures.
type (
	Point  = botclient.Point
	Action = botclient.Action
)

// Trainer visit timing.
const (
	// errandFor bounds a trainer errand from its start (the first walk leg or
	// click) to its end, at one level: one not finished by then, at any step
	// (walk, talk, skill list or learning), gives up until the next level
	// (giveUp). A walk across TrainerReach takes about a minute and a half, the
	// clicks of a visit two minutes at most (the visit's clicks of
	// errand.TalkWait each); the home run of #1049 had Gludio's fighters
	// looping 10 hours on a visit that never got there, each try's shun
	// (errand.ShunFor) running out into the next try.
	errandFor = 5 * time.Minute
	// replyWait is how long a bypass or a skill request waits for its answer.
	// The server answers nothing to one it refuses (out of reach, not the next
	// level of the skill), so the visit talks again.
	replyWait = errand.ReplyWait
)

// acquireSkillUsual is the list type of the class trainer's skills
// (skill_acquisition.go acquireSkillTypeUsual).
const acquireSkillUsual int32 = 0

// skillListCommand is the trainer page's link to its skill list
// (model/actor/npc/folk_bypass.go BypassSkillList).
const skillListCommand = "SkillList"

// spellbookRequirement is the requirement type of a spellbook
// (serverpackets/acquireskill.go).
const spellbookRequirement int32 = 99

// Skill ids of the crafts (data/xml/classes/dwarfFighter.xml): Create Item,
// which a kit learns, and Crystallize, which the visit adds (crystallizeTop).
const (
	skillCreateItem  int32 = 172
	skillCrystallize int32 = 248
)

// crystallizeCAfter is the Create Item level the visit learns before Crystallize
// 2: the C-grade armor recipes take Create Item 4 to 6 (data/xml/recipes.xml),
// and 5 is the one a Warsmith still waits for when level 2 is first offered.
const crystallizeCAfter int32 = 5

// trainStep is where a trainer visit stands.
type trainStep uint8

const (
	// stepTalk selects the trainer and talks to it until its page opens.
	stepTalk trainStep = iota
	// stepOpen sends the page's skill list link.
	stepOpen
	// stepPick asks the cost of the next wanted skill the list offers.
	stepPick
	// stepLearn learns the skill whose cost came back affordable.
	stepLearn
)

// errandStep is the give-up step of a visit whose page opened.
func (s trainStep) errandStep() errand.Step {
	switch s {
	case stepOpen:
		return errand.StepLink
	case stepPick:
		return errand.StepList
	case stepLearn:
		return errand.StepRequest
	}
	return errand.StepTalk
}

// Hooks are what the trainer reads of the features above it (docs/new-brain.md
// section 5): set by the feature that owns it when the kernel wires that feature,
// read when called. A nil field is that feature off, and its comment gives the
// answer then.
type Hooks struct {
	// Held reports whether the bot's party needs it elsewhere, so it holds no
	// trainer errand, one under way dropped (#1049): it leads a party that
	// carries a stranded member and farms no spot yet, its party waiting on it
	// for one, or it is a member its party carries, which its leader takes to a
	// spot of its level (party's trainHeld). False.
	Held func() bool
}

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: TrainerReach, and the trip and spot policies
	// the hop reads.
	Persona *botclient.Persona
	// Cfg is the bot's configuration: its travel map and its party slot.
	Cfg *botclient.BrainConfig
	// Build is the build fact (the kernel's built): the skills its kit wants and
	// the trainers of its class. nil is the zero build, which wants none.
	Build func() facts.Build
	// Visitor picks and approaches the trainer, and walks to a spawn.
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	// Walker is the kernel's walker: the hop asks its planner about routes.
	Walker *walk.Walker
	// Trip and Spots are the gatekeeper trip and the spots below it, which the
	// hop plans and runs through. Either nil is no hop.
	Trip  *trip.Trip
	Spots *spots.Spots
	// Shop is told of a spellbook a skill needs (WantBook); nil is told none.
	Shop *shop.Shop
	// Following reports whether the bot was told to follow a commander (the
	// orders' follow); nil is not told.
	Following func() bool
	Log       *slog.Logger
}

// Training is the trainer errand of one bot, owned by the brain's goroutine.
type Training struct {
	d     Deps
	hooks Hooks
	// npc is the trainer's object id while a visit runs, 0 otherwise.
	npc int32
	// v is the way to the trainer's page (the approach): the stand point, the
	// clicks and their wait, at trainer npc.
	v    errand.Visit
	step trainStep
	// waitUntil, when set, is when the answer to the last packet of the visit
	// after the page (the skill list link, a skill request) is given up on.
	waitUntil time.Time
	// offer is the trainer's last list; pending is the skill asked about or
	// learned and not yet answered.
	offer   []botclient.AcquirableSkill
	pending botclient.AcquirableSkill
	// skipped are the skills of this visit that failed to learn or cost more
	// than the bot has; short is the cheapest of those it could not afford.
	skipped map[int32]bool
	short   int32
	// again makes the visit end due again: a spellbook it may have skipped a
	// skill for arrived while it ran (BooksBought).
	again bool
	// doneLevel is the bot's level at the end of its last visit, 0 before the
	// first; needSP, when set, makes a visit due again at that SP.
	doneLevel, needSP int32
	// shunned are the trainers that taught the bot nothing, by object id,
	// until a time.
	shunned kit.Holds[int32]
	// walk is the walk to a trainer's spawn while none is in sight (zero for
	// none); walkShunned are the trainer templates whose spawn the bot reached
	// without finding one or that no route reaches, until a time.
	walk        errand.Visit
	walkShunned kit.Holds[int32]
	// since is when the errand began: the first decision a visit or walk ran in
	// since the last visit finished or gave up, zero for none. It outlives the
	// shuns between tries, so an errand that keeps failing gives up at
	// errandFor. sinceLevel is the level it began at: a new level starts the
	// bound again.
	since      time.Time
	sinceLevel int32
	// hop is the errand's gatekeeper trip to a trainer no walk reaches, and its
	// way back (hop.go).
	hop trainerHop
}

// New is the trainer errand of the bot d describes.
func New(d Deps) *Training {
	return &Training{d: d, shunned: make(kit.Holds[int32]), walkShunned: make(kit.Holds[int32])}
}

// Hooks are the hooks the features above set: nil on a nil Training, whose
// callers check.
func (t *Training) Hooks() *Hooks {
	if t == nil {
		return nil
	}
	return &t.hooks
}

// on reports whether the errand can run.
func (t *Training) on() bool {
	return t != nil && t.d.World != nil && t.d.Persona != nil && t.d.Visitor != nil && t.d.Walker != nil
}

// Active reports whether a visit to a trainer runs (the walk to a spawn is no
// visit).
func (t *Training) Active() bool { return t != nil && t.npc != 0 }

// build is the build fact, the zero build without one.
func (t *Training) build() facts.Build {
	if t.d.Build == nil {
		return facts.Build{}
	}
	return t.d.Build()
}

func (t *Training) log() *slog.Logger {
	if t.d.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return t.d.Log
}

// held is Hooks.Held, false when off.
func (t *Training) held() bool { return t.hooks.Held != nil && t.hooks.Held() }

// following reports whether the bot was told to follow a commander.
func (t *Training) following() bool { return t.d.Following != nil && t.d.Following() }

// reset ends the visit in progress.
func (t *Training) reset() {
	t.npc, t.step, t.waitUntil = 0, stepTalk, time.Time{}
	t.offer, t.pending, t.skipped, t.short, t.again = nil, botclient.AcquirableSkill{}, nil, 0, false
	t.v, t.walk = errand.Visit{}, errand.Visit{}
}

// finish ends a visit that got the trainer's list as far as it could go at
// level.
func (t *Training) finish(level int32) {
	t.doneLevel, t.needSP = level, t.short
	if t.again {
		t.doneLevel, t.needSP = 0, 0
	}
	t.since = time.Time{}
	t.reset()
}

// ClassChanged makes a visit due at once: the new class learns its own skills
// there, even at the level the last visit was at (the handler trainClassChanged
// of the class change's derived event).
func (t *Training) ClassChanged() {
	if t != nil {
		t.doneLevel, t.needSP = 0, 0
	}
}

// BooksBought is the shop's derived event of a spellbook that arrived (the
// handler booksBought): a visit is due again for it, and one under way may have
// skipped the book's skill already, so it ends due again.
func (t *Training) BooksBought() {
	if t != nil {
		t.doneLevel = 0
		t.again = t.npc != 0
	}
}

// giveUp ends an errand that ran errandFor short of its trainer's list (#1049):
// no visit is due again before the next level, the SP threshold of an earlier
// visit dropped with it, and an INFO line says where it stalled.
func (t *Training) giveUp(now time.Time) {
	s := &t.d.World.Self
	why, step := "each trainer it tried failed it", errand.StepStart
	switch {
	case t.walk.Active():
		why, step = "its walk to a trainer's spawn got nowhere", errand.StepWalk
	case t.npc != 0 && t.step == stepTalk:
		why, step = "the trainer's page never opened", errand.StepTalk
	case t.npc != 0:
		why, step = "the trainer's skill list or answers never came", t.step.errandStep()
	}
	t.d.Recorder.GiveUp(errand.Trainer, step, errand.ReasonTimeout)
	t.log().Info("trainer: giving up until the next level", append([]any{
		"level", s.Level, "sp", s.SP,
		"after", now.Sub(t.since).Round(time.Second), "why", why,
	}, t.where(now)...)...)
	t.doneLevel, t.needSP, t.since = s.Level, 0, time.Time{}
	t.reset()
}

// giveUpTry records that one try of the errand stopped at step, and why, before
// the try is dropped: the errand's give-up line and counter, and a line with
// the trainer and the place (where), which that line lacks (#1051).
func (t *Training) giveUpTry(step errand.Step, why errand.Reason, now time.Time) {
	s := &t.d.World.Self
	t.d.Recorder.GiveUp(errand.Trainer, step, why)
	t.log().Info("trainer: try failed", append([]any{
		"step", step.String(), "reason", why.String(),
		"char_level", s.Level, "sp", s.SP,
	}, t.where(now)...)...)
}

// where are the log attributes of where the trainer errand stands at now: the
// bot's class and position and, while a trainer is pursued, its template (npc)
// and where it stands (npc_x, npc_y, npc_z: its spawn on the walk there, else
// where it stood when the visit picked it), the point the bot walks to for it
// (aim_x, aim_y, aim_z), the clicks spent on it in sight, and the walker's reason
// (walk) when the walk there ended unreachable.
func (t *Training) where(now time.Time) []any {
	s := &t.d.World.Self
	from := s.Position(now)
	attrs := []any{"class", s.ClassID, "x", from.X, "y", from.Y, "z", from.Z}
	v := &t.walk
	if t.npc != 0 {
		v = &t.v
		attrs = append(attrs, "clicks", v.Clicks())
	}
	if !v.Active() {
		return attrs
	}
	at := v.At()
	attrs = append(attrs, "npc", v.NPCID(), "npc_x", at.X, "npc_y", at.Y, "npc_z", at.Z)
	// The stand point once the trainer is in sight, else the walk's aim.
	aim := v.Stand()
	if aim == (Point{}) {
		aim = v.WalkAt()
	}
	if aim == (Point{}) {
		return attrs
	}
	attrs = append(attrs, "aim_x", aim.X, "aim_y", aim.Y, "aim_z", aim.Z)
	// The walker serves every rule: its reason is the errand's only while it
	// still holds the errand's destination.
	if why := t.d.Walker.Failed(); why != "" && dist2(t.d.Walker.Dest(), aim) <= walk.SameDest*walk.SameDest {
		attrs = append(attrs, "walk", why)
	}
	return attrs
}

// shun ends the visit and leaves its trainer alone, by object id, until now plus
// errand.ShunFor: a second trainer of the class in sight is still picked.
func (t *Training) shun(now time.Time) {
	t.shunned.Set(t.npc, now.Add(errand.ShunFor))
	t.reset()
}

// skip leaves skill s out of the rest of the visit; one the bot could not afford
// at cost makes the next visit due at that SP.
func (t *Training) skip(s botclient.AcquirableSkill, cost, sp int32) {
	if t.skipped == nil {
		t.skipped = make(map[int32]bool)
	}
	t.skipped[s.ID] = true
	if cost > sp && (t.short == 0 || cost < t.short) {
		t.short = cost
	}
}

// Sent records a packet of the visit that went out at now (the sent hook
// trainSent): a click or a bypass acting on the trainer, or a skill request
// (which only the trainer visit sends). Another row's click or bypass on another
// NPC counts for nothing here.
func (t *Training) Sent(a Action, now time.Time) {
	if !t.on() || t.npc == 0 {
		return
	}
	switch a.Kind() {
	case botclient.ActSelect, botclient.ActTalk:
		t.v.Sent(a, now)
	case botclient.ActBypass:
		if a.Object() == t.npc {
			t.waitUntil = now.Add(replyWait)
		}
	case botclient.ActSkillInfo, botclient.ActLearnSkill:
		t.waitUntil = now.Add(replyWait)
	}
}

// skillRequest is the request of kind for skill sk of the trainer's list.
func skillRequest(kind botclient.ActionKind, op byte, sk botclient.AcquirableSkill) Action {
	var a Action
	a.SetKind(kind)
	a.SetPayload(botwire.EncodeSkillRequest(op, sk.ID, sk.Level, acquireSkillUsual))
	return a
}

// Rule is rule "train", an errand: with a visit due, the bot walks to the nearest
// spawn of a trainer of its class until one is in sight, talks to the trainer,
// opens its skill list and learns the wanted skills it can afford, one request
// at a time, each after the server's answer to the last. Legs pass the frame
// pacer like the spot rule's. The errand is bounded by errandFor and held while
// the bot's party needs it (Hooks.Held). The hop (hop.go) drives before the
// errand, and takes the bot home after it.
func (t *Training) Rule(now time.Time) (Action, bool) {
	if !t.on() {
		return Action{}, false
	}
	h := &t.hop
	if t.held() {
		h.phase = hopNone
	}
	if h.driving() {
		if a, ok, done := t.hopTravel(now); done {
			return a, ok
		}
	}
	a, ok := t.visit(now)
	switch {
	case ok:
	case h.phase == hopAway && t.npc == 0 && !t.walk.Active() && (t.since.IsZero() || !t.trainersLeft(now)):
		// The errand is over, or has no trainer left to try: the bot goes back
		// where it came from. Between tries with one left it stays.
		return t.hopReturn(now)
	case h.phase == hopNone && h.pending && !h.tried.Equal(now):
		// A plan the last decision's searches did not finish (hopSearches).
		if t.since.IsZero() {
			h.pending = false
		} else if t.hopWanted(now) {
			if a, ok, done := t.hopTravel(now); done {
				return a, ok
			}
		}
	}
	return a, ok
}

// visit is Rule's errand at the trainer, the hop apart.
func (t *Training) visit(now time.Time) (Action, bool) {
	w := t.d.World
	if t.held() {
		t.reset()
		t.since = time.Time{}
		return Action{}, false
	}
	if !t.since.IsZero() && t.sinceLevel != w.Self.Level {
		t.since, t.sinceLevel = now, w.Self.Level
	}
	if !t.since.IsZero() && now.Sub(t.since) >= errandFor {
		t.giveUp(now)
		return Action{}, false
	}
	if t.npc == 0 {
		if !t.startVisit(now) {
			return Action{}, false
		}
		if t.since.IsZero() {
			t.since, t.sinceLevel = now, w.Self.Level
		}
		if t.npc == 0 {
			return t.leg(now)
		}
	}
	o := w.Object(t.npc)
	if o == nil || o.Dead {
		// Out of sight: the visit starts over in this decision, by the walk to a
		// spawn when no other trainer is in sight, so the errand runs on without
		// a gap. The trainer is gone or dead, so startVisit cannot pick it
		// again. This runs before approach, which would look again for the same
		// template instead.
		t.reset()
		return t.Rule(now)
	}
	if !t.waitUntil.IsZero() {
		if now.Before(t.waitUntil) {
			return Action{}, true
		}
		// Unanswered: the server refused in silence; talk again.
		t.waitUntil, t.step, t.pending = time.Time{}, stepTalk, botclient.AcquirableSkill{}
	}
	switch t.step {
	case stepOpen:
		if w.Dialog.Has(skillListBypass(t.npc)) {
			return errand.BypassTo(t.npc, skillListBypass(t.npc)), true
		}
		// Another page replaced the trainer's: the server would refuse the link,
		// so talk again.
		t.step = stepTalk
	case stepPick:
		sk, ok := t.nextSkill()
		if !ok {
			t.finish(w.Self.Level)
			return Action{}, false
		}
		t.pending = sk
		return skillRequest(botclient.ActSkillInfo, opcode.GameClientRequestAcquireSkillInfo, sk), true
	case stepLearn:
		return skillRequest(botclient.ActLearnSkill, opcode.GameClientRequestAcquireSkill, t.pending), true
	}
	// The way to the page, as every NPC visit's: a stand point with an open line
	// first, then the clicks, bounded by the visit's clicks.
	t.hopStand(&t.v, now)
	a, ok := t.d.Visitor.Approach(&t.v, now)
	if !ok {
		t.giveUpTry(errand.StepTalk, t.v.Why(), now)
		t.shun(now)
		return Action{}, false
	}
	return a, true
}

// skillListBypass is the bypass of trainer id's skill list link (bypass.go
// bypassNpc: npc_<object id>_<command>).
func skillListBypass(id int32) string { return errand.NPCBypass(id, skillListCommand) }

// startVisit starts a visit when one is due: at the nearest trainer of the bot's
// class in sight, else by a walk to the nearest spawn of one within
// Persona.TrainerReach (from the travel map), reporting whether a visit or walk
// runs.
func (t *Training) startVisit(now time.Time) bool {
	w := t.d.World
	s := &w.Self
	kit := t.build().Kit
	if len(kit.Skills) == 0 ||
		(t.doneLevel != 0 && s.Level <= t.doneLevel && (t.needSP == 0 || s.SP < t.needSP)) {
		t.walk, t.since = errand.Visit{}, time.Time{}
		return false
	}
	from := s.Position(now)
	var best errand.Visit
	var bestDist int64
	for _, npcID := range kit.Trainers {
		for id, o := range w.Objects {
			if o.Kind != botclient.KindNPC || o.NPCID != npcID || o.Dead || t.shunned.Held(id, now) {
				continue
			}
			at := o.Position(now)
			if d := dist2(from, at); !best.Active() || d < bestDist {
				best, bestDist = errand.NewVisitOf(npcID, at, id), d
			}
		}
	}
	if best.Active() {
		t.reset()
		t.npc, t.v = best.Obj(), best
		return true
	}
	return t.startWalk(from, now)
}

// startWalk keeps or starts the walk to the nearest spawn of a trainer of the
// bot's class within Persona.TrainerReach, reporting whether one runs. A walk the
// bot left the reach of (a teleport) is dropped. A member of a player's party (or
// of no bot party of its own) stays with its party and a bot told to follow stays
// with its commander: neither walks to a trainer out of sight, but for a member
// standing in its leader's town, which walks to a trainer of that town
// (Visitor.SpawnWalk, #941). A bot in its own bot party walks within the reach
// and back, its party following or gathering (docs/parties/members.md, "Errands
// in a bot party"). A walk that got nowhere leaves its template alone (leg); the
// errand's bound (errandFor) ends the tries before the next level.
func (t *Training) startWalk(from Point, now time.Time) bool {
	p := t.d.Persona
	reach := int64(p.TrainerReach) * int64(p.TrainerReach)
	if t.d.Cfg == nil || t.d.Cfg.Travel == nil || reach == 0 || t.penned(now) {
		t.walk = errand.Visit{}
		return false
	}
	if t.walk.Active() && dist2(from, t.walk.At()) <= reach {
		return true
	}
	t.hop.left, t.hop.capped = t.hop.searches(), false
	t.walk = t.spawn(from, now, reach, t.spawnWalk(now))
	t.hopWalkAt(&t.walk)
	return t.walk.Active()
}

// penned reports whether the bot stays with its party or commander and walks to
// no trainer out of sight: a member of a player's party off its leader's town, or
// a bot told to follow.
func (t *Training) penned(now time.Time) bool {
	w := t.d.World
	if t.following() {
		return true
	}
	return w.Party.In() && !view.InBotParty(w, view.Slot(t.d.Cfg)) && t.d.Visitor.Leash(now) != errand.LeashTown
}

// spawn is the nearest spawn of a trainer of the bot's class within reach
// (squared) of from that walk allows, its template not shunned (walkShunned); the
// zero visit for none.
func (t *Training) spawn(from Point, now time.Time, reach int64, walkable func(Point) bool) errand.Visit {
	spawns := t.d.Cfg.Travel.Spawns()
	var best errand.Visit
	bestDist := int64(math.MaxInt64)
	for _, npcID := range t.build().Kit.Trainers {
		if t.walkShunned.Held(npcID, now) {
			continue
		}
		for _, at := range spawns[npcID] {
			if d := dist2(from, at); d <= reach && d < bestDist && walkable(at) {
				best, bestDist = errand.NewVisit(npcID, at), d
			}
		}
	}
	return best
}

// leg is the next leg of the walk to a trainer's spawn. Arrived with no trainer
// in sight, the bot leaves that trainer template alone for errand.ShunFor, and so
// with no route there that holds; the errand goes on to another template, until
// its bound (errandFor).
func (t *Training) leg(now time.Time) (Action, bool) {
	if a, ok := t.d.Visitor.WalkTo(&t.walk, now); ok {
		return a, true
	}
	why := t.walk.Why()
	t.giveUpTry(errand.StepWalk, why, now)
	t.walkShunned.Set(t.walk.NPCID(), now.Add(errand.ShunFor))
	t.walk = errand.Visit{}
	if why == errand.ReasonUnreachable && t.hopWanted(now) {
		if a, ok, done := t.hopTravel(now); done {
			return a, ok
		}
	}
	return Action{}, false
}

// dist2 is the squared horizontal distance between a and b.
func dist2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

// nextSkill is the first wanted skill, in the persona's order, the list offers
// and the bot has the SP for; skills it cannot afford are skipped. A combat toggle
// no level of its class's row covers (ToggleNeverCovered) is not wanted: the bot
// never turns it on (#1325). It stays in Kit.Skills, which the MP budget and the
// cover table's generator read. Crystallize (Persona.LearnCrystallize) comes
// after every skill of the kit.
func (t *Training) nextSkill() (botclient.AcquirableSkill, bool) {
	class := t.d.World.Self.ClassID
	for _, id := range t.build().Kit.Skills {
		if botclient.ToggleNeverCovered(class, id) {
			continue
		}
		if s, ok := t.affordable(id, math.MaxInt32); ok {
			return s, true
		}
	}
	if top := t.crystallizeTop(); top > 0 {
		return t.affordable(skillCrystallize, top)
	}
	return botclient.AcquirableSkill{}, false
}

// affordable is the offer of skill id, at level top at most, the bot has the SP
// for; one that costs more than it has is skipped, and one above top is passed
// over, so no visit comes due for it.
func (t *Training) affordable(id, top int32) (botclient.AcquirableSkill, bool) {
	sp := t.d.World.Self.SP
	for _, s := range t.offer {
		if s.ID != id || s.Level > top || t.skipped[id] {
			continue
		}
		if s.Cost > sp {
			t.skip(s, s.Cost, sp)
			continue
		}
		return s, true
	}
	return botclient.AcquirableSkill{}, false
}

// crystallizeTop is the highest level of Crystallize the visit learns now
// (#1579), 0 for none: a persona with Persona.LearnCrystallize takes level 1 (3,700 SP, Crystal D) as soon as it can pay it, and
// level 2 (33,000 SP, Crystal C) once it has Create Item crystallizeCAfter. The
// server offers level 2 from level 40 and that Create Item level from 43
// (46,000 SP): in between, list order alone would spend its SP. Higher levels
// open grades no bot crafts.
func (t *Training) crystallizeTop() int32 {
	if !t.d.Persona.LearnCrystallize {
		return 0
	}
	if t.d.World.Skills[skillCreateItem].Level < crystallizeCAfter {
		return 1
	}
	return 2
}

// Event moves the visit on with the server's answer ev (the handler train): the
// trainer's page, its skill list, the cost of a skill and the end of the list.
func (t *Training) Event(ev botclient.Event, now time.Time) {
	if !t.on() || t.npc == 0 {
		return
	}
	w := t.d.World
	switch e := ev.(type) {
	case botclient.NpcHtmlMessage:
		if !t.v.Page(e) {
			return
		}
		if !w.Dialog.Has(skillListBypass(t.npc)) {
			// A page with no skill list link: the trainer does not teach the
			// bot's class (its no-skills page).
			t.giveUpTry(errand.StepPage, errand.ReasonNoLink, now)
			t.shun(now)
			return
		}
		t.step, t.waitUntil = stepOpen, time.Time{}
	case botclient.AcquireSkillList:
		if e.Type != acquireSkillUsual {
			return
		}
		if p := t.pending; p.ID != 0 && w.Skills[p.ID].Level < p.Level {
			// The learn failed (SP short, a missing spellbook).
			t.skip(p, 0, 0)
		}
		t.offer, t.pending = e.Skills, botclient.AcquirableSkill{}
		t.step, t.waitUntil = stepPick, time.Time{}
	case botclient.AcquireSkillInfo:
		p := t.pending
		if t.step != stepPick || e.ID != p.ID || e.Level != p.Level {
			return
		}
		t.waitUntil = time.Time{}
		if sp := w.Self.SP; e.Cost > sp {
			t.skip(p, e.Cost, sp)
			t.pending = botclient.AcquirableSkill{}
			return
		}
		if r, ok := view.MissingItem(w, e.Requirements); ok {
			// The server refuses the learn without the item
			// (ItemMissingToLearnSkill); a spellbook goes on the shop list, and
			// its purchase makes the visit due again.
			t.skip(p, 0, 0)
			t.pending = botclient.AcquirableSkill{}
			if r.Type == spellbookRequirement {
				t.d.Shop.WantBook(r.ItemID)
			}
			return
		}
		t.step = stepLearn
	case botclient.AcquireSkillDone:
		t.finish(w.Self.Level)
	}
}
