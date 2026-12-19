package botclient

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The raises of another player (data/xml/skills): the CORPSE_PLAYER
// RESURRECT skills a bot may know, and the resurrection scrolls with the
// skill each casts (data/xml/items, handler ScrollsOfResurrection,
// item_skill). Mass Resurrection (1254, CORPSE_ALLY) raises clan and
// alliance corpses only (handler/target/group.go) and Revival (181,
// SELF) raises nobody else, so neither is one.
const (
	// skillBlessedResurrection is Blessed Resurrection (3263, CORPSE_PLAYER,
	// castRange 400, hitTime 3 s, reuse 30 min, 3200-3299.xml): no class
	// learns it, a bot granted it raises with it.
	skillBlessedResurrection int32 = 3263
	// scrollResurrection is the Scroll of Resurrection (737,
	// 0700-0799.xml): it casts skill 2014, CORPSE_PLAYER, castRange 400,
	// static hitTime 15 s, consuming the scroll (2000-2099.xml); the Blessed
	// Scroll of Resurrection (3936, 3900-3999.xml) casts 2049, the same.
	scrollResurrection          int32 = 737
	skillScrollResurrection     int32 = 2014
	scrollBlessedResurrection   int32 = 3936
	skillBlessedScrollResurrect int32 = 2049
)

// raiseSkills are the raise skills a bot casts on a dead party member, in
// the order it tries them.
var raiseSkills = []int32{SkillResurrection, skillBlessedResurrection}

// raiseScroll is a resurrection scroll and the skill reading it casts.
type raiseScroll struct{ item, skill int32 }

// raiseScrolls are the resurrection scrolls a bot with no raise skill
// reads on a dead party member, in the order it reads them: the one it buys
// (raiseScrollWants) before the Blessed one, which it never buys and only
// carries looted.
var raiseScrolls = []raiseScroll{
	{scrollResurrection, skillScrollResurrection},
	{scrollBlessedResurrection, skillBlessedScrollResurrect},
}

// msgResAlreadyProposed is the system message the server answers a raise
// of a dead player with an offer already open (1513,
// SystemMessageResHasAlreadyBeenProposed): a scroll is refused before its
// cast (network/resurrection_scroll.go), a skill after it
// (player/character_revive_request.go, ReviveAlreadyProposed).
const msgResAlreadyProposed = 1513

// raiseProposedHold is how long a bot leaves a corpse alone after the
// server answered its raise of it msgResAlreadyProposed: another raiser's
// offer stays open until the dead player answers it.
const raiseProposedHold = time.Minute

// The walk of a raiser to a party member lying dead out of its sight
// (raiseWalk).
const (
	// raiseWalkMax is the farthest a raiser walks back to a corpse: a run of
	// about 2.5 minutes at a bot's speed (about 125 units a second), inside
	// the dead bot's wait (ResurrectWait, 5 min) with the 12 s the position
	// reports are apart to spare. Farther corpses lay in another region or
	// town (a 24 h home run: nearly all of the corpses over 50000 away), where
	// the walk is no plan: they stay "too_far" (#1277).
	raiseWalkMax = 20000
	// raiseWalkArrive is how near the reported position the walk ends; the
	// corpse is in sight long before (the server shows every player within
	// its known radius), after which the raise is the one in sight.
	raiseWalkArrive = 300
	// raiseWalkHold is how long a raiser leaves a corpse alone after a walk to
	// its reported position found nothing or no way: until the next report
	// puts it elsewhere, or this long, whichever is first.
	raiseWalkHold = time.Minute
	// raiseWalkHP is the HP percent under which a raiser does not leave for
	// a corpse out of sight, nor break off a fight for a corpse: rule "heal"
	// and the rest come first.
	raiseWalkHP = 50
)

// raiseState is the brain's memory of its raises: last the corpse of the
// raise it asked last, held the corpses it leaves alone until their time
// (raiseProposed), why the reason it last logged for each fallen member
// (raiseWhy), answered the resurrection offer the bot as a dead player
// accepted last (offerAnswered). It is owned by the brain goroutine.
type raiseState struct {
	last int32
	held map[int32]time.Time
	why  map[int32]string
	// noWalk are the corpses a walk to the reported position ended at with
	// none found or no way on (raiseWalk), until the report changes or
	// raiseWalkHold passes.
	noWalk   map[int32]walkEnd
	answered raiseAnswer
	// restarted is set once the death's restart record is written, until the
	// bot's Revive.
	restarted bool
}

// walkEnd is a walk to a corpse that led nowhere: the position it went to and
// when the bot walks there again at the earliest.
type walkEnd struct {
	at    Point
	until time.Time
}

// raiseAnswer is a resurrection offer the dead bot accepted: who made it and
// how long the bot had lain dead.
type raiseAnswer struct {
	ok      bool
	reviver string
	dead    time.Duration
}

// ruleRaise is the raise of a party (docs/parties/members.md, "Events"):
// a bot in any party, out of combat or in the combat stance with nothing
// hitting it and its HP at or over raiseWalkHP (it breaks the fight off
// for the raise, #1277; with an attacker or less HP it is held,
// "in_combat", and its own life comes first), selects a dead member in sight, the
// leader first, and raises it with a raise skill it knows (raiseSkills;
// Resurrection: CORPSE_PLAYER, castRange 400, hitTime 6 s, reuse 120 s;
// data/xml/skills/1000-1099.xml) or, knowing none, with a resurrection
// scroll it carries (raiseScrolls). The server sends the dead player its
// offer (ConfirmDlg), which a dead bot accepts (ruleDead). A corpse out of
// cast range is walked to by the server: a cast or scroll asked without
// shift parks itself and walks the caster to castRange first
// (network/magic_skill.go walkToCastTarget, item_skill_cast.go). One bot
// of the process raises a corpse (RaiseClaims); one the server refused as
// already offered is left alone for raiseProposedHold. With MP under SitMP
// a skill raiser leaves the corpse to rule 6's rest, as ruleHeal does. A
// cast in flight is waited out while a member lies dead, so nothing moves
// the bot out of the cast. It is paced as every cast: one at a time, until
// its MagicSkillUse or castTimeout, then the skill's reuse; a scroll the
// same, its cast held by castTimeout (raiseSent).
func (b *Brain) ruleRaise(now time.Time) (Action, bool) {
	s := &b.world.Self
	if !b.knowsRaise() && !b.carriesRaiseScroll() {
		return Action{}, false
	}
	fallen := b.fallen()
	b.raiseForget(fallen)
	if s.InCombat && (below(s.HP, s.MaxHP, raiseWalkHP) || !b.safeToEscape(now)) {
		// In danger: the fight rules and the heal come first. Only a quiet
		// stance (the 15 s past the last blow, or a gap between pulls)
		// breaks off: a hit would break the cast (cast/controller.go
		// InterruptOnDamage), and none breaks the raiser's escape either.
		b.raiseWhy(fallen, "in_combat", now)
		return Action{}, false
	}
	dead := b.raisable(now)
	switch {
	case len(dead) == 0:
		return b.raiseWalk(fallen, now)
	case s.Casting(now) || b.castPending(now):
		if isRaise(b.castSkill) && slices.Contains(dead, b.castObject) {
			b.cfg.Raises.Claim(b.castObject, s.ObjectID, now)
		}
		return Action{}, true
	}
	skill, scroll := b.raiseMeans(now)
	if skill == 0 {
		b.raiseWhy(dead, b.noRaiseReason(), now)
		return Action{}, false
	}
	for _, id := range dead {
		if !b.cfg.Raises.Claim(id, s.ObjectID, now) {
			b.raiseWhy([]int32{id}, "claimed", now)
			continue
		}
		b.raiseWhy([]int32{id}, "raising", now)
		a := b.castOn(id, skill, true, now)
		if scroll.ObjectID != 0 && a.kind == ActCast {
			a = Action{kind: ActUseItem, payload: botwire.EncodeUseItem(scroll.ObjectID), item: scroll.TemplateID, object: id, skill: skill}
		}
		return a, true
	}
	return Action{}, false
}

// noRaiseReason is why raiseMeans found no raise: MP under SitMP (a skill
// raiser rests first), else the raise skill or scroll on reuse or refused.
func (b *Brain) noRaiseReason() string {
	s := &b.world.Self
	if b.knowsRaise() && below(s.MP, s.MaxMP, b.build().Thresholds.SitMP) {
		return "mp"
	}
	return "reuse"
}

// fallen are the party members whose rows show them dead (HP 0 of a
// MaxHP the server reported), the leader first and the others by object id:
// the corpses the bot knows of, in sight or not.
func (b *Brain) fallen() []int32 {
	p := &b.world.Party
	ids := slices.Sorted(maps.Keys(p.Members))
	if i := slices.Index(ids, p.LeaderID); i > 0 {
		ids = slices.Insert(slices.Delete(ids, i, i+1), 0, p.LeaderID)
	}
	return slices.DeleteFunc(ids, func(id int32) bool {
		m := p.Members[id]
		return m.MaxHP <= 0 || m.HP > 0
	})
}

// raiseWhy logs, once for each change of reason, why the bot has not raised
// the fallen members ids yet (INFO "bot: raise held"; "raising" is the cast
// it asks), so a home run can tell a raise that never came from one that
// did. A fallen member is forgotten once raised (raiseForget).
func (b *Brain) raiseWhy(ids []int32, reason string, now time.Time) {
	r := &b.raise
	for _, id := range ids {
		if r.why[id] == reason {
			continue
		}
		if r.why == nil {
			r.why = make(map[int32]string)
		}
		r.why[id] = reason
		name, dist := "", int64(-1)
		if m := b.world.Party.Members[id]; m != nil {
			name = m.Name
			if o := b.world.Object(id); o != nil {
				dist = int64(math.Sqrt(float64(horizontal2(b.world.Self.Position(now), o.Position(now)))))
			} else if !m.PosAt.IsZero() {
				dist = int64(math.Sqrt(float64(horizontal2(b.world.Self.Position(now), m.Pos))))
			}
		}
		_, insight := b.world.Objects[id]
		b.log.Info("bot: raise held", "character", b.world.Self.Name, "corpse", id, "name", name,
			"reason", reason, "in_sight", insight, "distance", dist, "in_combat", b.world.Self.InCombat,
			"mp", b.world.Self.MP, "max_mp", b.world.Self.MaxMP)
	}
}

// raiseForget drops the reasons of members no longer fallen.
func (b *Brain) raiseForget(fallen []int32) {
	gone := func(id int32, _ any) bool { return !slices.Contains(fallen, id) }
	maps.DeleteFunc(b.raise.why, func(id int32, v string) bool { return gone(id, v) })
	maps.DeleteFunc(b.raise.noWalk, func(id int32, v walkEnd) bool { return gone(id, v) })
}

// raiseWalk walks the raiser to a fallen member out of its sight, to the
// position PartyMemberPosition last gave (the server sends every member's,
// the dead included, party_channel.go sendPartyPositions, every 12 s; its
// row shows HP 0 from the VitalsChanged of the death, live_player_events.go
// and party.go sendPartyVitals): the
// corpse is then in sight and the raise is the one in sight, whose cast
// the server walks to castRange. It walks only where it is safe and the
// raise can follow: the bot has a raise now (raiseMeans), HP at or over
// raiseWalkHP, nothing hitting it, no gatekeeper trip or town errand, and
// the corpse within raiseWalkMax (the stance of a fight over, ruleRaise), claimed (RaiseClaims) so one bot of the
// process walks to it. It ends where it arrives with no corpse in sight
// (the next report corrects the position) or where no way leads on: the
// corpse is then left alone until its report changes or raiseWalkHold
// passes, and the claim is given up, so the walker is not sent back and
// forth, no route is planned at every decision, and another raiser may try. One
// move per decision through the walker (MoveBackwardToLocation, the frame
// pacer's limit); the reason is logged (raiseWhy).
func (b *Brain) raiseWalk(fallen []int32, now time.Time) (Action, bool) {
	w := b.world
	s := &w.Self
	var id int32
	for _, f := range fallen {
		m := w.Party.Members[f]
		if w.Object(f) == nil && !m.PosAt.IsZero() && !now.Before(b.raise.held[f]) && !b.raise.walkedOut(f, m.Pos, now) {
			id = f
			break
		}
	}
	if id == 0 {
		return Action{}, false
	}
	m := w.Party.Members[id]
	switch {
	case b.partyTrip() || b.townErrand(now):
		b.raiseWhy([]int32{id}, "trip", now)
		return Action{}, false
	case below(s.HP, s.MaxHP, raiseWalkHP) || !b.safeToEscape(now):
		b.raiseWhy([]int32{id}, "unsafe", now)
		return Action{}, false
	case s.Casting(now) || b.castPending(now):
		return Action{}, true
	}
	if skill, _ := b.raiseMeans(now); skill == 0 {
		b.raiseWhy([]int32{id}, b.noRaiseReason(), now)
		return Action{}, false
	}
	from := s.Position(now)
	if d := horizontal2(from, m.Pos); d > raiseWalkMax*raiseWalkMax {
		b.raiseWhy([]int32{id}, "too_far", now)
		return Action{}, false
	}
	if !b.cfg.Raises.Claim(id, s.ObjectID, now) {
		b.raiseWhy([]int32{id}, "claimed", now)
		return Action{}, false
	}
	if s.Sitting {
		return b.toggle(now), true
	}
	a, st := b.goTo(m.Pos, raiseWalkArrive, walkPlace, now)
	switch st {
	case walkArrived, walkUnreachable:
		reason := "not_found"
		if st == walkUnreachable {
			reason = "no_route"
		}
		b.raiseWhy([]int32{id}, reason, now)
		b.raise.walkEnded(id, m.Pos, now)
		b.cfg.Raises.Release(id, s.ObjectID)
		return Action{}, false
	}
	b.raiseWhy([]int32{id}, "walking", now)
	return a, true
}

// walkEnded notes that the walk to the corpse id at pos led nowhere, so the
// raiser leaves it alone (walkedOut) and its claim lapses to another raiser.
func (r *raiseState) walkEnded(id int32, pos Point, now time.Time) {
	if r.noWalk == nil {
		r.noWalk = make(map[int32]walkEnd)
	}
	maps.DeleteFunc(r.noWalk, func(_ int32, e walkEnd) bool { return !now.Before(e.until) })
	r.noWalk[id] = walkEnd{at: pos, until: now.Add(raiseWalkHold)}
}

// walkedOut reports whether a walk to the corpse id at pos already led
// nowhere and the hold still runs: a report that puts it elsewhere ends it.
func (r *raiseState) walkedOut(id int32, pos Point, now time.Time) bool {
	e, ok := r.noWalk[id]
	return ok && e.at == pos && now.Before(e.until)
}

// offerAnswered notes the resurrection offer the bot answers at now, before
// the brain clears it, for resurrectedLog: only an accepted one counts.
func (b *Brain) offerAnswered(now time.Time) {
	o := b.world.Prompts.Resurrect
	b.raise.answered = raiseAnswer{}
	if o.Open && b.persona.Recover.AcceptResurrection {
		b.raise.answered = raiseAnswer{ok: true, reviver: o.Reviver, dead: now.Sub(b.world.Prompts.Restart.At)}
	}
}

// resurrectedLog writes the INFO record of a resurrection received (#1277):
// the bot's own Revive after it accepted an offer, with who raised it and how
// long it lay dead. A Revive after a restart request writes none; the
// restart's record (restartLog) came first.
func (b *Brain) resurrectedLog(now time.Time) {
	a := b.raise.answered
	b.raise.answered, b.raise.restarted = raiseAnswer{}, false
	if !a.ok {
		return
	}
	p := b.world.Self.Position(now)
	b.log.Info("bot: resurrected", "character", b.world.Self.Name, "reviver", a.reviver,
		"dead_s", int(a.dead.Seconds()), "x", p.X, "y", p.Y, "z", p.Z, "party", b.world.Party.In())
}

// partyDetail lists the party rows as class/level/up|down, for the records
// the home run counts a death's raisers from.
func (b *Brain) partyDetail() string {
	ids := slices.Sorted(maps.Keys(b.world.Party.Members))
	rows := make([]string, 0, len(ids))
	for _, id := range ids {
		m := b.world.Party.Members[id]
		state := "up"
		if m.HP <= 0 {
			state = "down"
		}
		rows = append(rows, strconv.Itoa(int(m.ClassID))+"/"+strconv.Itoa(int(m.Level))+"/"+state)
	}
	return strings.Join(rows, ",")
}

// knowsRaise reports whether the bot knows a raise skill (raiseSkills).
func (b *Brain) knowsRaise() bool {
	return slices.ContainsFunc(raiseSkills, func(id int32) bool { _, ok := b.world.Skills[id]; return ok })
}

// carriesRaiseScroll reports whether the bot carries a resurrection
// scroll (raiseScrolls).
func (b *Brain) carriesRaiseScroll() bool {
	return slices.ContainsFunc(raiseScrolls, func(r raiseScroll) bool { return b.carried(r.item) > 0 })
}

// raiseMeans is how the bot raises at now: the first raise skill it knows
// that is ready (castReady), with MP at SitMP or over; knowing none, the
// skill of the first resurrection scroll it carries, with the scroll,
// unless a read of it was asked within castTimeout or refused within
// castRefusedHold (holdSkill). skill is 0 for no raise now.
func (b *Brain) raiseMeans(now time.Time) (skill int32, scroll Item) {
	s := &b.world.Self
	if b.knowsRaise() {
		if below(s.MP, s.MaxMP, b.build().Thresholds.SitMP) {
			return 0, Item{}
		}
		for _, id := range raiseSkills {
			if _, known := b.world.Skills[id]; known && b.castReady(id, now) {
				return id, Item{}
			}
		}
		return 0, Item{}
	}
	for _, r := range raiseScrolls {
		it, ok := b.world.Inventory.ByTemplate(r.item)
		if ok && !now.Before(b.world.skillReady[r.skill]) {
			return r.skill, it
		}
	}
	return 0, Item{}
}

// isRaise reports whether skill raises another player: a raise skill or a
// resurrection scroll's.
func isRaise(skill int32) bool {
	return skill != 0 && (slices.Contains(raiseSkills, skill) ||
		slices.ContainsFunc(raiseScrolls, func(r raiseScroll) bool { return r.skill == skill }))
}

// raiseSent records a raise of a.object going out (Brain.send): a cast of
// a raise skill, or a resurrection scroll's use, which is held as a cast
// in flight until its MagicSkillUse or castTimeout, so the read is not
// asked again meanwhile.
func (b *Brain) raiseSent(a Action, now time.Time) {
	if !isRaise(a.skill) {
		return
	}
	b.raise.last = a.object
	if a.kind == ActUseItem {
		b.castAt, b.castSkill, b.castObject = now, a.skill, a.object
		b.world.HoldSkill(a.skill, now.Add(castTimeout))
	}
}

// raiseProposed reads system message id at now: the server's answer that
// the corpse the bot raised last already has an offer open
// (msgResAlreadyProposed), so the bot leaves it alone for
// raiseProposedHold, and a raise of it in flight ends.
func (b *Brain) raiseProposed(id int32, now time.Time) {
	r := &b.raise
	if id != msgResAlreadyProposed || r.last == 0 {
		return
	}
	if r.held == nil {
		r.held = make(map[int32]time.Time)
	}
	maps.DeleteFunc(r.held, func(_ int32, until time.Time) bool { return !now.Before(until) })
	r.held[r.last] = now.Add(raiseProposedHold)
	if b.castPending(now) && b.castObject == r.last && isRaise(b.castSkill) {
		b.castAt = time.Time{}
	}
}

// raisable are corpses less the ones the bot leaves alone at now
// (raiseProposed).
func (b *Brain) raisable(now time.Time) []int32 {
	return slices.DeleteFunc(b.corpses(now), func(id int32) bool { return now.Before(b.raise.held[id]) })
}

// corpses are the dead players of the bot's party in sight that it may
// raise, in order: the leader, then the others by object id. The bot itself
// and a member the PvP policy does not let it support are left out.
func (b *Brain) corpses(now time.Time) []int32 {
	p := &b.world.Party
	self := b.world.Self.ObjectID
	ids := slices.Sorted(maps.Keys(p.Members))
	if i := slices.Index(ids, p.LeaderID); i > 0 {
		ids = slices.Insert(slices.Delete(ids, i, i+1), 0, p.LeaderID)
	}
	return slices.DeleteFunc(ids, func(id int32) bool {
		o := b.world.Object(id)
		return id == self || o == nil || o.Kind != KindPlayer || !o.Dead || !b.supportAllowed(id, o, now)
	})
}

// raiseScrollLevel is the level from which a bot with no raise skill keeps
// Scrolls of Resurrection: the level the mystic classes learn Resurrection
// at (classes/humanMystic.xml, elvenMystic.xml, darkMystic.xml; #943).
const raiseScrollLevel = 20

// raiseScrollWants is the Scrolls of Resurrection the shop errand buys up
// to Supply.RaiseScrolls (#943): for a bot of raiseScrollLevel or over that
// knows no raise skill, only while in a party, from a spawned merchant. It
// rides (want.rider) at the end of the supplies tier, so it is bought only
// in a visit due anyway and from the adena the bot's own supplies left.
// The Blessed scroll is never bought.
func (b *Brain) raiseScrollWants() []buyRow {
	n := b.persona.Supply.RaiseScrolls
	if n <= 0 || b.world.Self.Level < raiseScrollLevel || !b.world.Party.In() || b.knowsRaise() {
		return nil
	}
	if b.cfg.Travel != nil && !b.cfg.Travel.spawnedSold[scrollResurrection] {
		return nil
	}
	if have := b.carried(scrollResurrection); have < n {
		return []buyRow{{Item: scrollResurrection, Count: n - have}}
	}
	return nil
}
