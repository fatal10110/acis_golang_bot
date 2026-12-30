package party

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The raises of another player (data/xml/skills): the CORPSE_PLAYER RESURRECT
// skills a bot may know, and the resurrection scrolls with the skill each casts
// (data/xml/items, handler ScrollsOfResurrection, item_skill). Mass Resurrection
// (1254, CORPSE_ALLY) raises clan and alliance corpses only (handler/target/group.go)
// and Revival (181, SELF) raises nobody else, so neither is one.
const (
	// skillBlessedResurrection is Blessed Resurrection (3263, CORPSE_PLAYER,
	// castRange 400, hitTime 3 s, reuse 30 min, 3200-3299.xml): no class learns it,
	// a bot granted it raises with it.
	skillBlessedResurrection int32 = 3263
	// scrollResurrection is the Scroll of Resurrection (737, 0700-0799.xml): it casts
	// skill 2014, CORPSE_PLAYER, castRange 400, static hitTime 15 s, consuming the
	// scroll (2000-2099.xml); the Blessed Scroll of Resurrection (3936,
	// 3900-3999.xml) casts 2049, the same.
	scrollResurrection          int32 = 737
	skillScrollResurrection     int32 = 2014
	scrollBlessedResurrection   int32 = 3936
	skillBlessedScrollResurrect int32 = 2049
	// msgResAlreadyProposed is the system message the server answers a raise of a
	// dead player with an offer already open (1513,
	// SystemMessageResHasAlreadyBeenProposed): a scroll is refused before its cast
	// (network/resurrection_scroll.go), a skill after it
	// (player/character_revive_request.go, ReviveAlreadyProposed).
	msgResAlreadyProposed = 1513
)

// raiseProposedHold is how long a bot leaves a corpse alone after the server
// answered its raise of it msgResAlreadyProposed: another raiser's offer stays open
// until the dead player answers it.
const raiseProposedHold = time.Minute

// The walk of a raiser to a party member lying dead out of its sight (raiseWalk).
const (
	// raiseWalkMax is the farthest a raiser walks back to a corpse: a run of about
	// 2.5 minutes at a bot's speed (about 125 units a second), inside the dead bot's
	// wait (ResurrectWait, 5 min) with the 12 s the position reports are apart to
	// spare. Farther corpses lay in another region or town (a 24 h home run: nearly
	// all of the corpses over 50000 away), where the walk is no plan: they stay
	// "too_far" (#1277).
	raiseWalkMax = 20000
	// raiseWalkArrive is how near the reported position the walk ends; the corpse is
	// in sight long before (the server shows every player within its known radius),
	// after which the raise is the one in sight.
	raiseWalkArrive = 300
	// raiseWalkHold is how long a raiser leaves a corpse alone after a walk to its
	// reported position found nothing or no way: until the next report puts it
	// elsewhere, or this long, whichever is first.
	raiseWalkHold = time.Minute
	// raiseWalkHP is the HP percent under which a raiser does not leave for a corpse
	// out of sight, nor break off a fight for a corpse: rule "heal" and the rest come
	// first.
	raiseWalkHP = 50
)

// raiseSkills are the raise skills a bot casts on a dead party member, in the
// order it tries them.
var raiseSkills = []int32{botclient.SkillResurrection, skillBlessedResurrection}

// raiseScroll is a resurrection scroll and the skill reading it casts.
type raiseScroll struct{ item, skill int32 }

// raiseScrolls are the resurrection scrolls a bot with no raise skill reads on a
// dead party member, in the order it reads them: the one it buys (the shop's
// RaiseScroll want) before the Blessed one, which it never buys and only carries
// looted.
var raiseScrolls = []raiseScroll{
	{scrollResurrection, skillScrollResurrection},
	{scrollBlessedResurrection, skillBlessedScrollResurrect},
}

// raiseState is the bot's memory of its raises: last the corpse of the raise it
// asked last, held the corpses it leaves alone until their time (RaiseProposed,
// raiseApproach), why the reason it last logged for each fallen member (raiseWhy),
// noWalk the corpses a walk to the reported position ended at with none found or no
// way on, cut the corpses the server cut a walk to (RaiseProposed). Of the
// strangers (raise_stranger.go): tries counts the raises sent at a corpse (a
// member's too, read only once it is a stranger),
// flagged the corpses seen dead with a PvP flag or karma, and fought the players
// the party traded blows with, until their time. The offer the bot as a dead
// player accepted is death's. The brain's goroutine owns it.
type raiseState struct {
	last   int32
	held   map[int32]time.Time
	why    map[int32]string
	noWalk map[int32]walkEnd
	cut    map[int32]bool

	// pack is when the monsters about a corpse were first too many for it
	// (packHold).
	pack    map[int32]time.Time
	tries   map[int32]int
	flagged map[int32]bool
	fought  map[int32]time.Time
}

// walkEnd is a walk to a corpse that led nowhere: the position it went to and when
// the bot walks there again at the earliest.
type walkEnd struct {
	at    Point
	until time.Time
}

// Raise is the raise of a party (docs/parties/members.md, "Events"): a bot in any
// party, out of combat or in the combat stance with nothing hitting it and its HP at
// or over raiseWalkHP (it breaks the fight off for the raise, #1277; with an
// attacker or less HP it is held, "in_combat", and its own life comes first),
// selects a dead member in sight, the leader first, and raises it with a raise
// skill it knows (raiseSkills; Resurrection: CORPSE_PLAYER, castRange 400, hitTime 6
// s, reuse 120 s; data/xml/skills/1000-1099.xml) or, knowing none, with a
// resurrection scroll it carries (raiseScrolls). The server sends the dead player
// its offer (ConfirmDlg), which a dead bot accepts (death's rule). A corpse out of
// cast range with an open line to it is walked to by the server: a cast or scroll
// asked without shift parks itself and walks the caster to castRange first
// (network/magic_skill.go walkToCastTarget, item_skill_cast.go). With the line
// closed the server would drop that walk, so the bot walks its own way first
// (raiseNeedsWalk, raiseApproach). A corpse with an aggressive monster the bot
// could not take on it is not raised, however near (deadlyAt). One bot of the
// process raises a corpse
// (RaiseClaims); one the server refused as already offered is left alone for
// raiseProposedHold. With MP under SitMP a skill raiser leaves the corpse to rule
// "rest", as the heal does. A cast in flight is waited out while a member lies dead,
// so nothing moves the bot out of the cast. With no member of its party dead it
// raises a stranger lying dead near it (raiseStranger, #1604), and leaves the
// server's walk to that corpse once a member dies.
//
// Pacing: one cast at a time, until its MagicSkillUse or the cast timeout, then the
// skill's reuse; a scroll the same, its cast held by RaiseSent; the walk is the
// walker's (raiseApproach). Off: no match.
func (p *Party) Raise(now time.Time) (Action, bool) {
	if !p.fights() {
		return Action{}, false
	}
	s, c := &p.w.Self, p.follow.d.Combat
	if !p.knowsRaise() && !p.carriesRaiseScroll() {
		return Action{}, false
	}
	p.strangerMarks()
	if p.death.Recalling(now) {
		// A raised bot's Scroll of Escape is under way (rule "leave"): a cast
		// sent into it would run where it lands.
		return Action{}, false
	}
	fallen := p.fallen()
	p.raiseForget(fallen)
	if s.InCombat && (below(s.HP, s.MaxHP, raiseWalkHP) || !view.SafeToEscape(p.w, now)) {
		// In danger: the fight rules and the heal come first. Only a quiet stance
		// (the 15 s past the last blow, or a gap between pulls) breaks off: a hit
		// would break the cast (cast/controller.go InterruptOnDamage), and none
		// breaks the raiser's escape either.
		p.raiseWhy(fallen, "in_combat", now)
		return Action{}, false
	}
	if s.Casting(now) || c.CastPending(now) || len(fallen) == 0 && p.strangerWalking(now) {
		// A stranger's raise is finished first: nothing may move the bot out of it,
		// the server's walk to the corpse included. A member that falls on that walk
		// comes before it: the walk has spent neither the cast nor the skill's reuse.
		if skill, object, _ := c.LastCast(); isRaise(skill) && p.strangerCorpse(object) {
			p.cfg.Raises.Claim(object, s.ObjectID, now)
			return Action{}, true
		}
	}
	if len(fallen) == 0 {
		return p.raiseStranger(now)
	}
	dead := p.raisable(now)
	switch {
	case len(dead) == 0:
		return p.raiseWalk(fallen, now)
	case s.Casting(now) || c.CastPending(now):
		if skill, object, _ := c.LastCast(); isRaise(skill) && slices.Contains(dead, object) {
			p.cfg.Raises.Claim(object, s.ObjectID, now)
		}
		return Action{}, true
	}
	skill, scroll := p.raiseMeans(now)
	if skill == 0 {
		p.raiseWhy(dead, p.noRaiseReason(), now)
		return Action{}, false
	}
	waits := false
	for _, id := range dead {
		// Never beside a monster that would kill the raiser too, however it would
		// get there: a claim left by its walk here is given up for another raiser.
		if p.deadlyAt(p.w.Object(id).Position(now), now) {
			p.raiseWhy([]int32{id}, "danger", now)
			p.cfg.Raises.Release(id, s.ObjectID)
			continue
		}
		if p.packHold(id, 1, raisePackWait, now) {
			waits = true
			continue
		}
		walks := p.raiseNeedsWalk(id, skill, now)
		if walks {
			if reason := p.raiseWalkBar(now); reason != "" {
				p.raiseWhy([]int32{id}, reason, now)
				continue
			}
		}
		if !p.cfg.Raises.Claim(id, s.ObjectID, now) {
			p.raiseWhy([]int32{id}, "claimed", now)
			continue
		}
		if walks {
			if a, ok := p.raiseApproach(id, now); ok {
				return a, true
			}
			continue
		}
		p.raiseWhy([]int32{id}, "raising", now)
		return p.raiseCast(id, skill, scroll, now), true
	}
	return Action{}, waits && !p.death.MustLeave(now)
}

// The waits of a raiser for a corpse the monsters about are too many for
// (packHold). A stranger restarts BystanderWait, a minute, after its death, and
// is raised some 25 s after it at the median: the shorter wait still fits.
const (
	raisePackWait    = 20 * time.Second
	strangerPackWait = 10 * time.Second
)

// packHold reports whether the raise of corpse id in sight waits at now (#1701):
// the monsters whose aggro range covers it are too many for the raised one with
// helpers that are no row of the bot's party and its living members near
// (death's Overrun), and they would kill it again. While it waits, rule "raise"
// holds the turn, so nothing walks the raiser away from the corpse, unless rule
// "leave" takes it (MustLeave). It waits no longer than wait
// from when it first saw them so, then raises anyway: monsters that live there
// do not leave, and the raised bot gets clear by itself (rule "leave").
func (p *Party) packHold(id int32, helpers int, wait time.Duration, now time.Time) bool {
	if !p.death.Overrun(p.w.Object(id).Position(now), helpers, now) {
		return false
	}
	r := &p.follow.raise
	since, ok := r.pack[id]
	if !ok {
		if r.pack == nil {
			r.pack = make(map[int32]time.Time)
		}
		since, r.pack[id] = now, now
	}
	if now.Sub(since) >= wait {
		return false
	}
	p.raiseWhy([]int32{id}, "pack", now)
	return true
}

// raiseCast is the next frame of the raise of corpse id by skill: the select or
// the cast, which a scroll (scroll.ObjectID not 0) turns into its read.
func (p *Party) raiseCast(id, skill int32, scroll botclient.Item, now time.Time) Action {
	a := p.follow.d.Combat.CastOn(id, skill, true, now)
	if scroll.ObjectID != 0 && a.Kind() == botclient.ActCast {
		a = Action{}
		a.SetKind(botclient.ActUseItem)
		a.SetPayload(botwire.EncodeUseItem(scroll.ObjectID))
		a.SetItem(scroll.TemplateID)
		a.SetObject(id)
		a.SetSkill(skill)
	}
	return a
}

// noRaiseReason is why raiseMeans found no raise: MP under SitMP (a skill raiser
// rests first), else the raise skill or scroll on reuse or refused.
func (p *Party) noRaiseReason() string {
	s := &p.w.Self
	if p.knowsRaise() && below(s.MP, s.MaxMP, p.sitMP()) {
		return "mp"
	}
	return "reuse"
}

// sitMP is the MP percent under which the bot rests, 0 for a brain with no build.
func (p *Party) sitMP() int {
	if p.follow.d.Build == nil {
		return 0
	}
	return p.follow.d.Build().Thresholds.SitMP
}

// fallen are the party members whose rows show them dead (HP 0 of a MaxHP the
// server reported), the leader first and the others by object id: the corpses the
// bot knows of, in sight or not.
func (p *Party) fallen() []int32 {
	pt := &p.w.Party
	ids := slices.Sorted(maps.Keys(pt.Members))
	if i := slices.Index(ids, pt.LeaderID); i > 0 {
		ids = slices.Insert(slices.Delete(ids, i, i+1), 0, pt.LeaderID)
	}
	return slices.DeleteFunc(ids, func(id int32) bool {
		m := pt.Members[id]
		return m.MaxHP <= 0 || m.HP > 0
	})
}

// raiseWhy logs, once for each change of reason, why the bot has not raised the
// corpses ids, fallen members or strangers, yet (INFO "bot: raise held"; "raising" is the cast it asks), so
// a home run can tell a raise that never came from one that did. A corpse is
// forgotten once raised (raiseForget).
func (p *Party) raiseWhy(ids []int32, reason string, now time.Time) {
	r := &p.follow.raise
	for _, id := range ids {
		if r.why[id] == reason {
			continue
		}
		if r.why == nil {
			r.why = make(map[int32]string)
		}
		r.why[id] = reason
		name, dist := "", int64(-1)
		m, o := p.w.Party.Members[id], p.w.Object(id)
		switch {
		case o != nil:
			name = o.Name
			dist = int64(math.Sqrt(float64(horizontal2(p.w.Self.Position(now), o.Position(now)))))
		case m != nil && !m.PosAt.IsZero():
			dist = int64(math.Sqrt(float64(horizontal2(p.w.Self.Position(now), m.Pos))))
		}
		if m != nil {
			name = m.Name
		}
		_, insight := p.w.Objects[id]
		p.info("bot: raise held", "character", p.w.Self.Name, "corpse", id, "name", name,
			"reason", reason, "in_sight", insight, "distance", dist, "in_combat", p.w.Self.InCombat,
			"mp", p.w.Self.MP, "max_mp", p.w.Self.MaxMP, "stranger", m == nil)
	}
}

// raiseForget drops the reasons of the corpses that are no longer one: members
// no longer fallen and strangers no longer dead in sight.
func (p *Party) raiseForget(fallen []int32) {
	r := &p.follow.raise
	gone := func(id int32) bool { return !slices.Contains(fallen, id) && !p.strangerCorpse(id) }
	maps.DeleteFunc(r.why, func(id int32, _ string) bool { return gone(id) })
	maps.DeleteFunc(r.noWalk, func(id int32, _ walkEnd) bool { return !slices.Contains(fallen, id) })
	maps.DeleteFunc(r.cut, func(id int32, _ bool) bool { return gone(id) })
	maps.DeleteFunc(r.pack, func(id int32, _ time.Time) bool { return gone(id) })
}

// raiseWalk walks the raiser to a fallen member out of its sight, to the position
// PartyMemberPosition last gave (the server sends every member's, the dead
// included, party_channel.go sendPartyPositions, every 12 s; its row shows HP 0 from
// the VitalsChanged of the death, live_player_events.go and party.go
// sendPartyVitals): the corpse is then in sight and the raise is the one in sight,
// whose cast the server walks to castRange. It walks only where it is safe and the
// raise can follow: the bot has a raise now (raiseMeans), HP at or over raiseWalkHP,
// nothing hitting it, no gatekeeper trip or town errand, and the corpse within
// raiseWalkMax (the stance of a fight over, Raise), claimed (RaiseClaims) so one bot
// of the process walks to it. It ends where it arrives with no corpse in sight (the
// next report corrects the position) or where no way leads on: the corpse is then
// left alone until its report changes or raiseWalkHold passes, and the claim is
// given up, so the walker is not sent back and forth, no route is planned at every
// decision, and another raiser may try. One move per decision through the walker
// (MoveBackwardToLocation, the frame pacer's limit); the reason is logged
// (raiseWhy).
func (p *Party) raiseWalk(fallen []int32, now time.Time) (Action, bool) {
	w := p.w
	s, c, wk := &w.Self, p.follow.d.Combat, p.follow.d.Walker
	r := &p.follow.raise
	var id int32
	for _, f := range fallen {
		m := w.Party.Members[f]
		if w.Object(f) == nil && !m.PosAt.IsZero() && !now.Before(r.held[f]) && !r.walkedOut(f, m.Pos, now) {
			id = f
			break
		}
	}
	if id == 0 || wk == nil {
		return Action{}, false
	}
	m := w.Party.Members[id]
	switch {
	case p.PartyTrip() || p.townErrand(now):
		p.raiseWhy([]int32{id}, "trip", now)
		return Action{}, false
	case below(s.HP, s.MaxHP, raiseWalkHP) || !view.SafeToEscape(w, now):
		p.raiseWhy([]int32{id}, "unsafe", now)
		return Action{}, false
	case s.Casting(now) || c.CastPending(now):
		return Action{}, true
	}
	if skill, _ := p.raiseMeans(now); skill == 0 {
		p.raiseWhy([]int32{id}, p.noRaiseReason(), now)
		return Action{}, false
	}
	from := s.Position(now)
	if d := horizontal2(from, m.Pos); d > raiseWalkMax*raiseWalkMax {
		p.raiseWhy([]int32{id}, "too_far", now)
		return Action{}, false
	}
	if !p.cfg.Raises.Claim(id, s.ObjectID, now) {
		p.raiseWhy([]int32{id}, "claimed", now)
		return Action{}, false
	}
	if s.Sitting {
		return p.stand(now), true
	}
	a, st := wk.GoTo(m.Pos, raiseWalkArrive, walk.Place, now)
	switch st {
	case walk.Arrived, walk.Unreachable:
		reason := "not_found"
		if st == walk.Unreachable {
			reason = "no_route"
		}
		p.raiseWhy([]int32{id}, reason, now)
		r.walkEnded(id, m.Pos, now)
		p.cfg.Raises.Release(id, s.ObjectID)
		return Action{}, false
	}
	p.raiseWhy([]int32{id}, "walking", now)
	return a, true
}

// walkEnded notes that the walk to the corpse id at pos led nowhere, so the raiser
// leaves it alone (walkedOut) and its claim lapses to another raiser.
func (r *raiseState) walkEnded(id int32, pos Point, now time.Time) {
	if r.noWalk == nil {
		r.noWalk = make(map[int32]walkEnd)
	}
	maps.DeleteFunc(r.noWalk, func(_ int32, e walkEnd) bool { return !now.Before(e.until) })
	r.noWalk[id] = walkEnd{at: pos, until: now.Add(raiseWalkHold)}
}

// walkedOut reports whether a walk to the corpse id at pos already led nowhere and
// the hold still runs: a report that puts it elsewhere ends it.
func (r *raiseState) walkedOut(id int32, pos Point, now time.Time) bool {
	e, ok := r.noWalk[id]
	return ok && e.at == pos && now.Before(e.until)
}

// knowsRaise reports whether the bot knows a raise skill (raiseSkills).
func (p *Party) knowsRaise() bool {
	return slices.ContainsFunc(raiseSkills, func(id int32) bool { _, ok := p.w.Skills[id]; return ok })
}

// carriesRaiseScroll reports whether the bot carries a resurrection scroll
// (raiseScrolls).
func (p *Party) carriesRaiseScroll() bool {
	return slices.ContainsFunc(raiseScrolls, func(r raiseScroll) bool { return view.Carried(p.w, r.item) > 0 })
}

// raiseMeans is how the bot raises at now: the first raise skill it knows that is
// ready (Combat.CastReady), with MP at SitMP or over; knowing none, the skill of the
// first resurrection scroll it carries, with the scroll, unless a read of it was
// asked within the cast timeout or refused (the held skill). skill is 0 for no raise
// now.
func (p *Party) raiseMeans(now time.Time) (skill int32, scroll botclient.Item) {
	s := &p.w.Self
	if p.knowsRaise() {
		if below(s.MP, s.MaxMP, p.sitMP()) {
			return 0, botclient.Item{}
		}
		for _, id := range raiseSkills {
			if _, known := p.w.Skills[id]; known && p.follow.d.Combat.CastReady(id, now) {
				return id, botclient.Item{}
			}
		}
		return 0, botclient.Item{}
	}
	ready := p.w.SkillReadyAt()
	for _, r := range raiseScrolls {
		it, ok := p.w.Inventory.ByTemplate(r.item)
		if ok && !now.Before(ready[r.skill]) {
			return r.skill, it
		}
	}
	return 0, botclient.Item{}
}

// isRaise reports whether skill raises another player: a raise skill or a
// resurrection scroll's.
func isRaise(skill int32) bool {
	return skill != 0 && (slices.Contains(raiseSkills, skill) ||
		slices.ContainsFunc(raiseScrolls, func(r raiseScroll) bool { return r.skill == skill }))
}

// RaiseSent records a raise of a.Object() going out (the sent hook of an ActCast
// and an ActUseItem, after combat's): a raise skill's cast or a resurrection
// scroll's use. A scroll is held as a cast in flight until its MagicSkillUse or the
// cast timeout, so the read is not asked again meanwhile (Combat.HoldCast). Off:
// nothing.
func (p *Party) RaiseSent(a Action, now time.Time) {
	if !p.fights() || !isRaise(a.Skill()) {
		return
	}
	r := &p.follow.raise
	r.last = a.Object()
	if r.tries == nil {
		r.tries = make(map[int32]int)
	}
	r.tries[a.Object()]++
	if a.Kind() == botclient.ActUseItem {
		p.follow.d.Combat.HoldCast(a, now)
	}
}

// RaiseProposed reads system message id at now, the server's answers to the raise
// the bot asked last. msgResAlreadyProposed: the corpse already has an offer open,
// so the bot leaves it alone for raiseProposedHold, and a raise of it in flight
// ends. msgCastTooFar with that raise in flight: the server cut its walk to the
// corpse ("walk_cut"), so once the cast timeout passed the bot walks there itself
// (raiseNeedsWalk); the raise in flight is not ended, so nothing is asked sooner.
// Off: nothing.
func (p *Party) RaiseProposed(id int32, now time.Time) {
	if !p.fights() || id != msgResAlreadyProposed && id != msgCastTooFar || p.follow.raise.last == 0 {
		return
	}
	r, c := &p.follow.raise, p.follow.d.Combat
	skill, object, _ := c.LastCast()
	pending := (c.CastPending(now) || p.strangerWalking(now)) && object == r.last && isRaise(skill)
	if id == msgCastTooFar {
		if pending {
			if r.cut == nil {
				r.cut = make(map[int32]bool)
			}
			r.cut[object] = true
			p.raiseWhy([]int32{object}, "walk_cut", now)
		}
		return
	}
	p.raiseHold(r.last, now.Add(raiseProposedHold), now)
	if pending {
		c.CastAnswered()
	}
}

// raisable are corpses less the ones the bot leaves alone at now (RaiseProposed,
// raiseApproach).
func (p *Party) raisable(now time.Time) []int32 {
	return slices.DeleteFunc(p.corpses(now), func(id int32) bool { return now.Before(p.follow.raise.held[id]) })
}

// corpses are the dead players of the bot's party in sight that it may raise, in
// order: the leader, then the others by object id. The bot itself and a member the
// PvP policy does not let it support are left out.
func (p *Party) corpses(now time.Time) []int32 {
	pt := &p.w.Party
	self := p.w.Self.ObjectID
	ids := slices.Sorted(maps.Keys(pt.Members))
	if i := slices.Index(ids, pt.LeaderID); i > 0 {
		ids = slices.Insert(slices.Delete(ids, i, i+1), 0, pt.LeaderID)
	}
	return slices.DeleteFunc(ids, func(id int32) bool {
		o := p.w.Object(id)
		return id == self || o == nil || o.Kind != botclient.KindPlayer || !o.Dead || !p.follow.d.Combat.SupportAllowed(id, o, now)
	})
}

// below reports whether cur is under pct percent of maxV.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(pct)*int64(maxV)
}
