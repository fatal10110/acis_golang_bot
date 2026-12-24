package playerhunting

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Point and Action are botclient's, as in the other packages.
type (
	Point  = botclient.Point
	Action = botclient.Action
)

// The finding fights' limits are botclient's (surface_playerhunting.go).
const (
	challengeEvery     = botclient.ChallengeEvery
	challengeSameEvery = botclient.ChallengeSameEvery
	declineHold        = botclient.DeclineHold
	duelBlockHold      = botclient.DuelBlockHold
	duelBlockMove      = botclient.DuelBlockMove
	duelRange          = botclient.DuelRange
	whisperLapse       = botclient.WhisperLapse
)

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map, the names the bot's kind
	// marks its own with, the reaction delay, the process-wide challenge holds
	// and the party slot.
	Cfg *botclient.BrainConfig
	// Pvp is the PvP world model, whose duel, challenge, fight rule and engage
	// estimate the rules read; nil is pvp off, and nothing is hunted or
	// challenged.
	Pvp *pvp.Pvp
	// Combat is combat, whose fight the hunt plays; nil is combat off.
	Combat *combat.Combat
	// Spots says whether the bot farms a spot; Party whether a party carries it
	// stranded; Orders whether it is ordered to stay, follow or assist. Nil is
	// each off: no spot, none carried, no order.
	Spots  *spots.Spots
	Party  *party.Party
	Orders *orders.Orders
	// Errand is the kernel's errand fact: the bot challenges on its own on no
	// errand. Nil: none is.
	Errand func() facts.Errand
	// Rand draws the PvP reaction delay; nil draws the shortest.
	Rand *rand.Rand
	// Build is the kernel's build fact, which the stand levels and the spot margin
	// of the engage estimate are read from; nil is the empty build.
	Build func() facts.Build
	// Stand is the brain's one sit/stand toggle.
	Stand *kit.SitStand
}

// whisper is a player's whispered duel: its name and when the PvP reaction to it
// is due.
type whisper struct {
	name string
	due  time.Time
}

// finding is the memory of the bot's duel finding: when its last RequestDuelStart
// went out (own or whispered), when it challenged each player last, the players
// its own challenges hold off and until when, the unexplained 1940 hold (when and
// where it came) and the whispered duel waiting for its reaction.
type finding struct {
	lastAsk  time.Time
	asked    map[string]time.Time
	held     kit.Holds[string]
	blockAt  time.Time
	blockPos Point
	whisper  whisper
}

// PlayerHunting is the player hunting and duel finding of one bot: the rules
// "hunt" and "challenge". The brain's goroutine owns it.
type PlayerHunting struct {
	w      *botclient.World
	p      *botclient.Persona
	cfg    *botclient.BrainConfig
	pvp    *pvp.Pvp
	combat *combat.Combat
	spots  *spots.Spots
	party  *party.Party
	orders *orders.Orders
	errand func() facts.Errand
	rng    *rand.Rand
	build  func() facts.Build
	stand  *kit.SitStand

	find finding
	// hunted is the player rule "hunt" last chose to fight, 0 for none.
	hunted int32
}

// New is the player hunting of the bot in d.World.
func New(d Deps) *PlayerHunting {
	return &PlayerHunting{
		w: d.World, p: d.Persona, cfg: d.Cfg, pvp: d.Pvp, combat: d.Combat, spots: d.Spots, party: d.Party,
		orders: d.Orders, errand: d.Errand, rng: d.Rand, build: d.Build, stand: d.Stand,
		find: finding{asked: make(map[string]time.Time), held: kit.Holds[string]{}},
	}
}

// active reports whether h has what a decision needs: a world, a persona and the
// configuration.
func (h *PlayerHunting) active() bool { return h != nil && h.w != nil && h.p != nil && h.cfg != nil }

// react is when the PvP reaction to an event at now is due (D35).
func (h *PlayerHunting) react(now time.Time) time.Time {
	if h.rng == nil {
		return now.Add(h.cfg.PvPReactMin)
	}
	return now.Add(view.Between(h.rng, h.cfg.PvPReactMin, h.cfg.PvPReactMax))
}

func (h *PlayerHunting) buildFact() facts.Build {
	if h.build == nil {
		return facts.Build{}
	}
	return h.build()
}

// Hunted is the player the hunt last chose to fight, and the creature the bot
// last attacked (combat's engaged): what the party reads to know the bot is
// hunting. It is party's Hooks.Hunted. Off: none.
func (h *PlayerHunting) Hunted() (hunted, engaged int32) {
	if h == nil {
		return 0, 0
	}
	return h.hunted, h.combat.EngagedOn()
}

// HeardDuel takes a player's whispered duel at now (docs/pvp/finding.md
// "Sources"): the challenge rule answers it at the PvP reaction. No authority is
// asked: anyone may whisper it, as a join (D20). One heard in combat stance is
// dropped, as is one waiting when a stance starts. It is orders' Hooks.HeardDuel.
// Off: nothing.
func (h *PlayerHunting) HeardDuel(t botclient.Tell, now time.Time) {
	if !h.active() || h.w.Self.InCombat {
		return
	}
	h.find.whisper = whisper{name: t.Name(), due: h.react(now)}
}

// WhisperDropped is the bot's own auto-attack start: a whispered duel waiting for
// its reaction is dropped, the bot cannot duel in combat stance. It is pvp's
// Hooks.WhisperDropped. Off: nothing.
func (h *PlayerHunting) WhisperDropped() {
	if h != nil {
		h.find.whisper = whisper{}
	}
}

// DuelRefused takes the refusal or decline of the bot's own challenge to player
// name at now: it holds the bot's own challenges of that player declineHold. It
// is pvp's Hooks.DuelRefused. Off: nothing.
func (h *PlayerHunting) DuelRefused(name string, now time.Time) {
	if h != nil {
		h.hold(name, now)
	}
}

// hold holds the bot's own challenges of name declineHold from now.
func (h *PlayerHunting) hold(name string, now time.Time) {
	h.find.held.Set(name, now.Add(declineHold))
}

// recent reports whether the bot challenged name within challengeSameEvery of
// now.
func (h *PlayerHunting) recent(name string, now time.Time) bool {
	at, ok := h.find.asked[name]
	return ok && now.Sub(at) < challengeSameEvery
}

// UnableToDuel takes a 1940 (the bot's side cannot duel) at now: one its own
// pre-checks cannot explain (ready, ground) starts the duel block; one they
// explain (a combat stance, HP or MP under half) holds nothing. It is pvp's
// Hooks.UnableToDuel. Off: nothing.
func (h *PlayerHunting) UnableToDuel(now time.Time) {
	if !h.active() {
		return
	}
	p := h.w.Self.Position(now)
	if h.ready() && h.ground(p, now) {
		h.find.blockAt, h.find.blockPos = now, p
	}
}

// halfOf reports whether v is at least half of most, as the server's duel check
// reads HP and MP (network/duel.go duelRefusal); a maximum not reported yet
// passes.
func halfOf(v, most int32) bool { return most <= 0 || 2*int64(v) >= int64(most) }

// clean reports whether o shows no flag and no karma.
func clean(o *botclient.Object) bool { return o.PvPFlag == 0 && o.Karma == 0 }

// ready reports whether the bot's own state lets it duel by its pre-checks: out
// of combat stance (AutoAttackStart and AutoAttackStop), alive, HP and MP at
// least half, no flag, karma or store (network/duel.go duelRefusal).
func (h *PlayerHunting) ready() bool {
	s := &h.w.Self
	return !s.InCombat && !s.Dead && halfOf(s.HP, s.MaxHP) && halfOf(s.MP, s.MaxMP) &&
		s.PvPFlag == 0 && s.Karma == 0 && s.StoreType == 0
}

// ground reports whether a duellist may stand at p (docs/pvp/finding.md "Where a
// duel is allowed"): pvp's point test.
func (h *PlayerHunting) ground(p Point, now time.Time) bool { return h.pvp.DuelGroundAt(p, now) }

// clearOfMonsters reports whether the bot may start a duel at now
// (docs/pvp/finding.md "Clear of monsters"): no NPC attacking it and no
// aggressive monster in sight within its aggro range plus the duel's clearance.
func (h *PlayerHunting) clearOfMonsters(now time.Time) bool {
	for id := range h.w.Attackers {
		if o := h.w.Object(id); o != nil && o.Kind == botclient.KindNPC && h.w.Attacking(id, now) {
			return false
		}
	}
	from := h.w.Self.Position(now)
	for _, d := range h.pvp.AggroDiscs(now) {
		if dist2(from, d.At) <= d.R*d.R {
			return false
		}
	}
	return true
}

// blocked reports whether an unexplained 1940 still holds the bot's answers and
// own challenges at now: less than duelBlockHold ago and less than duelBlockMove
// from where it came.
func (h *PlayerHunting) blocked(now time.Time) bool {
	f := &h.find
	if f.blockAt.IsZero() {
		return false
	}
	if now.Sub(f.blockAt) >= duelBlockHold || dist2(h.w.Self.Position(now), f.blockPos) >= duelBlockMove*duelBlockMove {
		f.blockAt = time.Time{}
		return false
	}
	return true
}

// carried reports whether a party carries the bot stranded (#957).
func (h *PlayerHunting) carried() bool { return h.party.Carried() }

// mayDuel reports whether the bot may answer yes to a duel, or challenge, at
// now: ready by its pre-checks, carried by no party (#957), on allowed ground,
// clear of monsters and not held by an unexplained 1940.
func (h *PlayerHunting) mayDuel(now time.Time) bool {
	return h.ready() && !h.carried() && h.ground(h.w.Self.Position(now), now) && h.clearOfMonsters(now) && !h.blocked(now)
}

// foeMayDuel reports whether player id may duel the bot at now by what the bot
// sees of it: in sight within duelRange, alive, out of combat stance, with no
// flag, karma or store, on allowed ground.
func (h *PlayerHunting) foeMayDuel(id int32, now time.Time) bool {
	o := h.w.Object(id)
	if o == nil || o.Kind != botclient.KindPlayer || o.Dead || o.InCombat || !clean(o) || o.StoreType != 0 {
		return false
	}
	p := o.Position(now)
	return h.ground(p, now) && dist3(h.w.Self.Position(now), p) <= duelRange
}

// partyMayDuel reports whether the bot may answer yes to a party duel, or
// challenge one, at now (docs/pvp/party.md "Party duels"): it leads its party,
// and every member is in sight and passes the server's duel checks by what the
// bot sees of it (alive, out of combat stance, no flag, karma or store, on
// allowed ground; HP and MP at least half by the party window). A member out of
// sight may stand in a town or fight: the bot answers no rather than have the
// server refuse it.
func (h *PlayerHunting) partyMayDuel(now time.Time) bool {
	if !view.Leading(h.w) {
		return false
	}
	for id, m := range h.w.Party.Members {
		o := h.w.Object(id)
		if o == nil || o.Kind != botclient.KindPlayer || o.Dead || o.InCombat || !clean(o) || o.StoreType != 0 ||
			!h.ground(o.Position(now), now) || !halfOf(m.HP, m.MaxHP) || !halfOf(m.MP, m.MaxMP) {
			return false
		}
	}
	return true
}

// AnswerDuel answers the open challenge when the persona takes duels
// (docs/pvp/finding.md "Sources"): yes at the PvP reaction when the bot may duel,
// the challenger is no bot (D38) and the bot has no challenge of its own out;
// else no at once. A party duel's yes also needs the bot leading a party that may
// duel (partyMayDuel). One RequestDuelAnswerStart per challenge (the server takes
// the first; pvp's sent hook closes the challenge), bounded by the frame limits.
// It is duels' Hooks.Answer. Off: no match.
func (h *PlayerHunting) AnswerDuel(now time.Time) (Action, bool) {
	if !h.active() || !h.p.PvP.Duels {
		return Action{}, false
	}
	at, due, party := h.pvp.Asked()
	if at.IsZero() || now.Sub(at) > pvp.AskOpen {
		return Action{}, false
	}
	d := h.pvp.Duel(now)
	yes := d.Phase == pvp.DuelAsked && d.Party == party && !d.Challenged && !h.cfg.Markers().Marks(d.Name) && h.mayDuel(now) &&
		(!party || h.partyMayDuel(now))
	if yes && now.Before(due) {
		return Action{}, false
	}
	var a Action
	a.SetKind(botclient.ActDuelAnswer)
	a.SetPayload(botwire.EncodeRequestDuelAnswerStart(party, yes))
	a.SetYes(yes)
	return a, true
}

// ChallengeRule is the row "challenge", the bot's RequestDuelStart
// (docs/pvp/finding.md "Sources"), for a persona that takes duels, out of combat:
// first a whispered duel at its PvP reaction, then its own challenge of the
// nearest non-bot player of its tier that may duel and that the engage estimate
// passes, not held by a decline, only at its spot or on the road to it (roams).
// Both wait challengeEvery from the last RequestDuelStart and challengeSameEvery
// per player, an idle duel and the bot free to duel (mayDuel); a whisper that
// fails them is dropped, as is one past due by whisperLapse (an earlier rule
// held) or heard in combat stance. Its sender bound is challengeEvery (the server
// has no gate on the packet). The bot leading a party challenges a whisper to a
// party duel, once its party may duel (partyMayDuel). Off: no match.
func (h *PlayerHunting) ChallengeRule(now time.Time) (Action, bool) {
	if !h.active() || !h.p.PvP.Duels {
		return Action{}, false
	}
	f := &h.find
	w := f.whisper
	if w.name != "" && !now.Before(w.due) {
		f.whisper = whisper{}
	}
	if h.w.Self.InCombat {
		return Action{}, false
	}
	free := h.pvp.Duel(now).Phase == pvp.DuelIdle && (f.lastAsk.IsZero() || now.Sub(f.lastAsk) >= challengeEvery) && !h.pvp.ArenaTripActive()
	if w.name != "" && !now.Before(w.due) && now.Sub(w.due) <= whisperLapse {
		if free && !h.cfg.Markers().Marks(w.name) && !h.recent(w.name, now) && !h.pvp.Avoided(w.name, now) && h.mayDuel(now) {
			// A party mate gets a one-on-one duel: the server refuses a party
			// duel within one party (network/duel.go partyDuelSides).
			if id := h.playerNamed(w.name); id != 0 && h.foeMayDuel(id, now) {
				if party := view.Leading(h.w) && !view.PartyMate(h.w, id); !party || h.partyMayDuel(now) {
					return h.challenge(id, party), true
				}
			}
		}
	}
	if !free || !h.roams() || !h.mayDuel(now) {
		return Action{}, false
	}
	if id := h.challengeFoe(now); id != 0 {
		return h.challenge(id, false), true
	}
	return Action{}, false
}

// playerNamed is the object id of the player in sight called name, 0 for none.
func (h *PlayerHunting) playerNamed(name string) int32 {
	if name == "" {
		return 0
	}
	for id, o := range h.w.Objects {
		if o.Kind == botclient.KindPlayer && o.Name == name {
			return id
		}
	}
	return 0
}

// roams reports whether the bot is on its own at its spot or on the road to it,
// where it may challenge on its own: farming a spot, on no errand, in no bot
// party and under no GM follow, assist or stay order.
func (h *PlayerHunting) roams() bool {
	f := h.spots.Farm()
	return (f.Held || f.Beside) && (h.errand == nil || !h.errand().Active) && !view.InBotParty(h.w, view.Slot(h.cfg)) &&
		!h.orders.Staying() && h.orders.Following() == 0 && h.orders.Assisting() == 0
}

// challengeFoe is the player the bot challenges on its own at now, 0 for none:
// the nearest one in sight of its class tier, no bot, not held by a decline nor
// challenged within challengeSameEvery, that may duel and that the engage
// estimate passes. The process-wide holds (Challenges) are claimed last, so only
// the player chosen is recorded there.
func (h *PlayerHunting) challengeFoe(now time.Time) int32 {
	f, s := &h.find, &h.w.Self
	tier := classTier(s.ClassID)
	markers := h.cfg.Markers()
	return view.NearestPlayer(h.w, now, func(id int32, o *botclient.Object) bool {
		return !markers.Marks(o.Name) && !h.recent(o.Name, now) && !f.held.Held(o.Name, now) &&
			!h.pvp.Avoided(o.Name, now) && classTier(o.ClassID) == tier && h.foeMayDuel(id, now) && h.engages(id) &&
			h.cfg.Challenges.Claim(o.Name, s.ObjectID, now)
	})
}

// challenge is the RequestDuelStart of player id, a one-on-one duel or a party
// duel (yes marks it).
func (h *PlayerHunting) challenge(id int32, party bool) Action {
	var a Action
	a.SetKind(botclient.ActDuelStart)
	a.SetPayload(botwire.EncodeRequestDuelStart(h.w.Object(id).Name, party))
	a.SetObject(id)
	a.SetYes(party)
	return a
}

// ChallengeSent keeps the bot's challenge a sent at now (the sent hook
// "challengeSent"): the shared and per-player challenge clocks, the process-wide
// one (Challenges), and its duel asked with the player named, a party duel's when
// a.Yes(). Off: nothing.
func (h *PlayerHunting) ChallengeSent(a Action, now time.Time) {
	if !h.active() {
		return
	}
	o := h.w.Object(a.Object())
	if o == nil {
		return
	}
	f := &h.find
	f.lastAsk, f.asked[o.Name] = now, now
	h.cfg.Challenges.Sent(o.Name, h.w.Self.ObjectID, now)
	if rec := h.pvp.DuelRef(now); rec != nil {
		*rec = pvp.Duel{Phase: pvp.DuelAsked, Name: o.Name, Since: now, Challenged: true, Result: rec.Result, Party: a.Yes()}
	}
}

// aboveStand reports whether the bot's HP and MP are at least its stand levels
// (Thresholds.StandHP, StandMP): what hunting and arena targets need.
func (h *PlayerHunting) aboveStand() bool {
	s, t := &h.w.Self, h.buildFact().Thresholds
	return !below(s.HP, s.MaxHP, t.StandHP) && !below(s.MP, s.MaxMP, t.StandMP)
}

// noHunt reports whether p is ground the server refuses a hunting attack on
// (model/zone/kinds.go): a peace zone, a town or the Derby track.
func (h *PlayerHunting) noHunt(p Point) bool {
	m := h.cfg.Travel
	if m == nil {
		return false
	}
	zs := m.Zones()
	return zoneHolds(zs.Peace, p) || zoneHolds(zs.Towns, p) || zoneHolds(zs.DerbyTracks, p)
}

// HuntRule is the row "hunt" (docs/pvp/targets.md "Hunting", PvPPolicy.Hunt): out
// of combat with no attacker, no duel, no karma and its HP and MP at its stand
// levels, off peace, town and Derby ground, the bot attacks the nearest flagged
// or karma player of its tier rule 6 lets it fight, or mutual-war enemy rule 6b
// does (docs/pvp/war.md "Hunting"), off that ground too, not avoided after a
// death, that the engage estimate passes; else, in PK mode, its PK victim
// (pkHunt). A bot its party carries (#957) hunts none: its party leads it. The
// fight is combat's (the attack's own frame pacing); PK mode's limits bound the
// PKs. Off: no match.
func (h *PlayerHunting) HuntRule(now time.Time) (Action, bool) {
	if !h.active() {
		return Action{}, false
	}
	p, s := h.p.PvP, &h.w.Self
	hunt := p.Hunt && (p.FightFlagged || p.FightWar)
	if !(hunt || p.ForceAttack) || h.carried() || s.InCombat || s.Dead || s.Karma > 0 || h.pvp.Duel(now).Phase != pvp.DuelIdle ||
		len(h.combat.Attackers(now)) > 0 || !h.aboveStand() || h.noHunt(s.Position(now)) {
		return Action{}, false
	}
	tier := classTier(s.ClassID)
	var id int32
	if hunt {
		id = view.NearestPlayer(h.w, now, func(id int32, o *botclient.Object) bool {
			k := h.pvp.Kind(id, o, now)
			return h.combat.MayFight(id, now) && (k == pvp.FightFlagged || k == pvp.FightWar) && classTier(o.ClassID) == tier &&
				!h.noHunt(o.Position(now)) && !h.pvp.Avoided(o.Name, now) && h.engages(id)
		})
	}
	if id == 0 {
		// A victim past pkEvery, still in sight, is a new PK: its clock
		// restarts.
		if id = h.pkHunt(now); id != 0 && h.pvp.PkVictimID(now) != id {
			h.pvp.PkStart(id, now)
		}
	}
	if id == 0 {
		return Action{}, false
	}
	h.hunted = id
	if s.Sitting {
		return h.toggle(now), true
	}
	return h.combat.Fight(id, now), true
}

// toggle is the sit/stand toggle of the kernel, or nothing while an earlier one
// waits for the server.
func (h *PlayerHunting) toggle(now time.Time) Action {
	if h.stand == nil {
		return Action{}
	}
	return h.stand.Action(now)
}

// pkHunt is PK mode's victim at now, 0 for none (docs/pvp/karma.md "PK mode"):
// the victim of a PK under way while in sight, alive and off the ground hunting
// refuses, else, with the limits passing, the nearest clean player of the bot's
// tier that rules 2 to 5 do not refuse, not avoided, off that ground, that the
// engage estimate passes. HuntRule checked the bot's own preconditions.
func (h *PlayerHunting) pkHunt(now time.Time) int32 {
	if !h.p.PvP.ForceAttack {
		return 0
	}
	if v := h.pvp.PkVictimID(now); v != 0 {
		if o := h.w.Object(v); o != nil && !o.Dead && !h.noHunt(o.Position(now)) {
			return v
		}
		return 0
	}
	if !h.pvp.PkAllowedNow(now) {
		return 0
	}
	tier := classTier(h.w.Self.ClassID)
	markers := h.cfg.Markers()
	return view.NearestPlayer(h.w, now, func(id int32, o *botclient.Object) bool {
		return clean(o) && !h.friend(id) && !markers.Marks(o.Name) && !h.pvp.SameArena(id, now) &&
			!h.pvp.Avoided(o.Name, now) && classTier(o.ClassID) == tier && !h.noHunt(o.Position(now)) && h.engages(id)
	})
}

// friend reports whether player id is the bot's party member or command channel
// mate (rule 2), or its clan mate or ally (rule 4).
func (h *PlayerHunting) friend(id int32) bool {
	if view.PartyMate(h.w, id) || h.w.Channel.Mate(id) {
		return true
	}
	r := h.pvp.Opponent(id)
	return r != nil && (r.ClanID != 0 && r.ClanID == h.w.Clan.ID || r.AllyID != 0 && r.AllyID == h.w.Self.AllyID)
}

// engages is the engage estimate against player id (docs/pvp/model.md "Engage
// estimate"): the bot against the reference opponent of id's row (pvp's
// Fighters), with the bot row's spot margin (MarginNormal without one), over the
// PvP row table. False without the bot's stats, the opponent's class template or
// a travel map.
func (h *PlayerHunting) engages(id int32) bool {
	bot, opp, ok := h.pvp.Fighters(id)
	if !ok {
		return false
	}
	margin := h.buildFact().Kit.SpotMargin
	if margin <= 0 {
		margin = botclient.MarginNormal
	}
	return charmodel.Engage(bot, opp, h.pvp.PvPRows(), margin)
}

// zoneHolds reports whether a zone of set holds p.
func zoneHolds(set []datapack.Zone, p Point) bool {
	for _, z := range set {
		if z.Contains(p.X, p.Y, p.Z) {
			return true
		}
	}
	return false
}

// below reports whether cur is under pct percent of maxV; never for an unknown
// maximum.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}

// classTier is class id's profession tier: 0 for a base class, 1 to 3 for the
// first to third profession, the depth of its parent chain (the profession
// table, datapack.ClassParent). An id the table does not hold is 0.
func classTier(id int32) int {
	tier := 0
	for {
		parent, ok := datapack.ClassParent(id)
		if !ok || parent < 0 {
			return tier
		}
		tier++
		id = parent
	}
}

// dist2 is the squared horizontal distance between a and b.
func dist2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

// dist3 is the distance between a and b in three dimensions.
func dist3(a, b Point) float64 {
	dx, dy, dz := float64(a.X-b.X), float64(a.Y-b.Y), float64(a.Z-b.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}
