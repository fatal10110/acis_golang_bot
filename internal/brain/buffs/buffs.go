package buffs

import (
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

const (
	// buffRetry is how long a kit buff waits before the same one goes out again
	// on the same target (the present support.go's buffRetry).
	buffRetry = time.Minute
	// partyBuffReach is how far from the bot a party member takes its Party
	// buffs: the chants' skillRadius (data/xml/skills/1000-1099.xml, 1007 and
	// 1009). A second copy of combat's, which the party buffer's lane takes over.
	partyBuffReach = 1000
	// buffPotionWait is how long the bot drinks no buff potion after one UseItem
	// of it unless its effect shows in the bot's abnormals, which then stops the
	// next one by its stack (covered). The server accepts a buff potion only
	// every 500 ms (its reuse_delay) and drops one still cooling in silence
	// (live.ItemDisabled, network/inventory.go); an item skill cast that finds
	// another busy waits for it (itemAICastBusy, network/item_skill_cast.go), so
	// the effect may come late or not at all.
	buffPotionWait = 5 * time.Second
)

// Point and Action are botclient's, as in the other packages.
type (
	Point  = botclient.Point
	Action = botclient.Action
)

// Hooks are what buffs reads from features above it (docs/new-brain.md section
// 5, the upward pairs of buffs). Each is a fact of the feature that owns it, set
// by that feature's wire and read when it is called, not when buffs is wired: a
// feature above is wired after it. A nil one is that feature off, and its
// comment gives the answer then.
type Hooks struct {
	// Sighted is the out-of-combat cast of the Sighted PvP step of the kit's
	// steps (pvp's SightedBuff): none, so the rebuff row skips the step.
	Sighted func(steps []botclient.Step, now time.Time) (Action, bool)
	// PartyTrip reports whether the bot's party is on a gatekeeper trip (the
	// party's partyTrip): false.
	PartyTrip func() bool
	// MateAt is where party member id is at now, in sight or at its last
	// reported position (the party's mateAt): none, so a member drinks the buff
	// potion at its spot only, never beside a leader.
	MateAt func(id int32, now time.Time) (Point, bool)
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map and the party link.
	Cfg *botclient.BrainConfig
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Combat casts the buffs and holds the record of the items used: nil is
	// combat off, and neither rule then matches (no cast and no record of the
	// potion drunk could bound them).
	Combat *combat.Combat
	// Rest says whether the gap holds the rebuff off; nil is rest off, never.
	Rest *rest.Rest
	// Servitor puts its buffs on the live servitor; nil is none.
	Servitor *servitor.Servitor
	// Spots is the spot the bot farms, where it drinks the buff potion; nil is
	// spots off, no spot.
	Spots *spots.Spots
	// Meter sizes the supplies the buff potion row leaves weight for; nil is
	// the meter off, no weight clamp.
	Meter *usemeter.Meter
	// Log is the brain's log; nil logs nothing.
	Log *slog.Logger
}

// buffKey is a buff on one target.
type buffKey struct{ target, skill int32 }

// Buffs is the buffs feature of one bot: the record of the buffs it cast and the
// cubic summons it skipped. The brain's goroutine owns it.
type Buffs struct {
	w      *botclient.World
	p      *botclient.Persona
	cfg    *botclient.BrainConfig
	travel *botclient.TravelMap
	build  func() facts.Build
	combat *combat.Combat
	rest   *rest.Rest
	serv   *servitor.Servitor
	spots  *spots.Spots
	meter  *usemeter.Meter
	log    *slog.Logger
	hooks  Hooks

	// buffedAt is when the bot last cast each buff on each target (Sent).
	buffedAt map[buffKey]time.Time
	// starved are the cubic summons skipped for want of their reagent, logged
	// once until the bot carries it again.
	starved map[int32]bool
}

// New is the buffs of the bot in d.World.
func New(d Deps) *Buffs {
	f := &Buffs{
		w: d.World, p: d.Persona, cfg: d.Cfg, build: d.Build, combat: d.Combat, rest: d.Rest, serv: d.Servitor,
		spots: d.Spots, meter: d.Meter, log: d.Log,
		buffedAt: make(map[buffKey]time.Time), starved: make(map[int32]bool),
	}
	if d.Cfg != nil {
		f.travel = d.Cfg.Travel
	}
	return f
}

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (f *Buffs) Hooks() *Hooks {
	if f == nil {
		return nil
	}
	return &f.hooks
}

// active reports whether f has what a rule needs: a world, a build and combat.
func (f *Buffs) active() bool {
	return f != nil && f.w != nil && f.p != nil && f.build != nil && f.combat != nil
}

// BuffedAt is when the bot last cast skill on target; the zero time for never.
// pvp's sighted step reads it for its retry, and the party buffer's combat rebuff
// for its own. Off: never.
func (f *Buffs) BuffedAt(target, skill int32) time.Time {
	if f == nil {
		return time.Time{}
	}
	return f.buffedAt[buffKey{target, skill}]
}

// Sent is the hook "buffSent" of the sent list, for an ActCast: it records a
// buff cast going out at now, for buffRetry: a kit buff's, or a PvP self step's.
// Off: nothing.
func (f *Buffs) Sent(a Action, now time.Time) {
	if !f.active() {
		return
	}
	kit := f.build().Kit
	if !slices.ContainsFunc(kit.Buffs, func(bf botclient.Buff) bool { return bf.Skill == a.Skill() }) &&
		!slices.ContainsFunc(kit.PvP, func(s botclient.Step) bool { return s.Skill == a.Skill() && s.Target == botclient.TargetSelf }) {
		return
	}
	maps.DeleteFunc(f.buffedAt, func(_ buffKey, at time.Time) bool { return now.Sub(at) >= buffRetry })
	f.buffedAt[buffKey{a.Object(), a.Skill()}] = now
}

// Rule is the rebuff row: out of combat, turn off the combat toggles left on,
// then cast the Idle steps, then put up a buff the stack rule lets go out on a
// patient (KitRebuff), one cast at a time; between the Idle steps and the kit
// buffs it puts up a Sighted PvP step (Hooks.Sighted), then a servitor buff on
// its servitor. A rest the gap holds off casts nothing. Off, or with combat off:
// no match.
func (f *Buffs) Rule(now time.Time) (Action, bool) {
	if !f.active() || f.w.Self.InCombat {
		return Action{}, false
	}
	k := f.build().Kit
	if a, ok := f.combat.ToggleCast(k.Toggles, false, now); ok {
		return a, true
	}
	if f.rest.Withheld(now) {
		return Action{}, false
	}
	if a, ok := f.combat.IdleStep(k.Rotation, now); ok {
		return a, true
	}
	if f.hooks.Sighted != nil {
		if a, ok := f.hooks.Sighted(k.PvP, now); ok {
			return a, true
		}
	}
	if a, ok := f.serv.Buff(now); ok {
		return a, true
	}
	return f.KitRebuff(k.Buffs, now)
}

// KitRebuff puts up a kit buff of buffs due on a patient, the rebuff row's last
// step and the party buffer's combat rebuff's only one: a Party buff on the bot
// while some patient within partyBuffReach needs it, a Self or caster-centred
// one on the bot only (the server casts a caster-centred skill on the caster
// whatever is selected, so a member never shows its effect), any other on the
// patient; one cast at a time, each buff on each target at most every buffRetry.
// A buff with no datapack entry goes as its flags say. Off, or with combat off:
// no match.
func (f *Buffs) KitRebuff(buffs []botclient.Buff, now time.Time) (Action, bool) {
	if !f.active() || len(buffs) == 0 {
		return Action{}, false
	}
	s := &f.w.Self
	weapon := kit.BuffWeapon(buffs, f.wornKind)
	from := s.Position(now)
	held := f.combat.PartySkillHeld(now)
	for _, id := range f.combat.Patients(now) {
		for _, bf := range buffs {
			on := id
			if bf.Party {
				if held {
					continue
				}
				on = s.ObjectID
				if o := f.w.Object(id); id != s.ObjectID && (o == nil || dist2(from, o.Position(now)) > partyBuffReach*partyBuffReach) {
					continue
				}
			}
			sk, known := view.SkillData(f.w, f.travel, bf.Skill)
			centred := !bf.Party && known && combat.CasterCentered(sk.Target)
			if (bf.Self || centred) && id != s.ObjectID || !bf.Fits(weapon, view.ClassOf(f.w, id)) || !f.due(id, bf, now) ||
				!f.combat.CastReady(bf.Skill, now) || now.Sub(f.buffedAt[buffKey{on, bf.Skill}]) < buffRetry {
				continue
			}
			return f.combat.CastOn(on, bf.Skill, !bf.Party && !centred, now), true
		}
	}
	return Action{}, false
}

// wornKind is the datapack kind of the weapon the bot wields, FIST with none
// (the class's fists) and "" for one the travel map does not know. The weapon
// slot has no pair, so the raw equipment is the worn one.
func (f *Buffs) wornKind() string {
	var w botclient.Worn
	for _, it := range f.w.Inventory.Items {
		w.PutEquipped(it)
	}
	kind := "FIST"
	if it := w.Weapon(); it.ObjectID != 0 {
		kind = ""
		if f.travel != nil {
			if tmpl, ok := f.travel.WornTemplate(it.TemplateID); ok {
				kind = tmpl.Kind
			}
		}
	}
	return kind
}

// due reports whether kit buff bf is due on id at now: a cubic summon's by
// cubicDue, any other's by the effect rule (combat's BuffDue).
func (f *Buffs) due(id int32, bf botclient.Buff, now time.Time) bool {
	if bf.Cubic != 0 {
		return f.cubicDue(bf)
	}
	return f.combat.BuffDue(id, bf.Skill, now)
}

// cubicDue reports whether the bot summons cubic buff bf's cubic: it is missing
// from Self.Cubics (no effect lists a cubic, and no packet tells its time left,
// so it is summoned again only once the UserInfo after its 15 minutes drops it),
// the bot holds fewer cubics than its cap (past it the server evicts the oldest,
// which the bot would summon back in a loop), and it carries the summon's
// reagent, Crystal: D. One it does not is skipped, logged once until the bot
// carries it again; the other rules go on. A refused or unanswered summon waits
// out buffRetry, as any kit buff.
func (f *Buffs) cubicDue(bf botclient.Buff) bool {
	s := &f.w.Self
	if slices.Contains(s.Cubics, bf.Cubic) || len(s.Cubics) >= 1+int(f.w.Skills[botclient.SkillCubicMastery].Level) {
		return false
	}
	if !f.combat.Affords(bf.Skill) {
		if !f.starved[bf.Skill] {
			f.starved[bf.Skill] = true
			if f.log != nil {
				var r botclient.Reagent
				if sk, ok := f.w.Skills[bf.Skill]; ok && f.travel != nil {
					r = f.travel.ReagentOf(bf.Skill, sk.Level)
				}
				f.log.Info("cubic skipped: no reagent", "skill", bf.Skill, "cubic", bf.Cubic, "item", r.Item(), "needs", r.Count(), "carried", view.Carried(f.w, r.Item()))
			}
		}
		return false
	}
	delete(f.starved, bf.Skill)
	return true
}

// dist2 is the squared horizontal distance between two points.
func dist2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
