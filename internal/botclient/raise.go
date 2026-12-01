package botclient

import (
	"maps"
	"slices"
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
var raiseSkills = []int32{skillResurrection, skillBlessedResurrection}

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

// raiseState is the brain's memory of its raises: last the corpse of the
// raise it asked last, held the corpses it leaves alone until their time
// (raiseProposed). It is owned by the brain goroutine.
type raiseState struct {
	last int32
	held map[int32]time.Time
}

// ruleRaise is the raise of a party (docs/parties/members.md, "Events"):
// a bot out of combat, in any party, selects a dead member in sight, the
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
	if s.InCombat || !b.knowsRaise() && !b.carriesRaiseScroll() {
		return Action{}, false
	}
	dead := b.raisable(now)
	switch {
	case len(dead) == 0:
		return Action{}, false
	case s.Casting(now) || b.castPending(now):
		if isRaise(b.castSkill) && slices.Contains(dead, b.castObject) {
			b.cfg.Raises.claim(b.castObject, s.ObjectID, now)
		}
		return Action{}, true
	}
	skill, scroll := b.raiseMeans(now)
	if skill == 0 {
		return Action{}, false
	}
	for _, id := range dead {
		if !b.cfg.Raises.claim(id, s.ObjectID, now) {
			continue
		}
		a := b.castOn(id, skill, true, now)
		if scroll.ObjectID != 0 && a.kind == actCast {
			a = Action{kind: actUseItem, payload: botwire.EncodeUseItem(scroll.ObjectID), item: scroll.TemplateID, object: id, skill: skill}
		}
		return a, true
	}
	return Action{}, false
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
	if a.kind == actUseItem {
		b.castAt, b.castSkill, b.castObject = now, a.skill, a.object
		b.world.holdSkill(a.skill, now.Add(castTimeout))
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
		o := b.world.object(id)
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
