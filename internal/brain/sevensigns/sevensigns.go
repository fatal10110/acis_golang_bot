package sevensigns

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Action and Seal are botclient's, named here for the signatures.
type (
	Action = botclient.Action
	Seal   = botclient.Seal
)

// Seal stone templates (items/6300-6399.xml): 3, 5 and 10 contribution points;
// dropped only by the monsters of the Seven Signs dungeons. Copies of
// botclient's (sevensigns.go).
const (
	itemBlueSealStone  int32 = 6360
	itemGreenSealStone int32 = 6361
	itemRedSealStone   int32 = 6362
)

// duskPriestesses are the Dusk Priestess templates (npcs/31000-31999.xml, type
// SignsPriest).
var duskPriestesses = []int32{31085, 31086, 31087, 31088, 31089, 31090, 31091}

const (
	// signsReach is how far the bot walks to a Dusk Priestess's spawn: one in its
	// town, on a supply trip; one in sight is visited from anywhere.
	signsReach = 4000
	// signsFresh is how long what a priest's page told stands (the period, the
	// membership): the period turns once a week, and a member revisits a priest
	// after it to read the next.
	signsFresh = 12 * time.Hour
	// signsCycle is a Seven Signs cycle, a week: how long a denied sign-up
	// (signs_33_dusk_no, signs_33_dusk_firstclass) ends the errand.
	signsCycle = 7 * 24 * time.Hour
	// signsBypasses caps the links one visit sends: the sign-up takes eight with
	// the status page (3, 33, 20, Chat 0, 3, 33, 19, 4).
	signsBypasses = 10
)

// Links of the Dusk Priestess's pages (data/html/seven_signs, the cabal argument
// 1 naming Dusk; server signspriest.Command).
const (
	signsJoin   = "SevenSigns 3 1"  // dusk_priest_1: "I want to participate"
	signsAsk    = "SevenSigns 33 1" // signs_3_dusk: participate
	signsStatus = "SevenSigns 20 1" // signs_33_dusk: the seal status page
	signsBack   = "Chat 0"          // the status page's "Go back"
	// signsHunting is dusk_priest_2a's teleport to the hunting grounds, the one
	// link 2c lacks: the Dusk winner owns the Seal of Gnosis.
	signsHunting = "Quest HuntingGroundsTeleporter"
)

// signsPick is signs_33_dusk's link to the page of seal s.
func signsPick(s Seal) string { return "SevenSigns 19 1 " + strconv.Itoa(int(s)) }

// signsUp is signs_19_<seal>_dusk's sign-up link for seal s.
func signsUp(s Seal) string { return "SevenSigns 4 1 " + strconv.Itoa(int(s)) }

// period is the Seven Signs period as a priest's page told it.
type period uint8

const (
	// competition is the competition: dusk_priest_1 links signsJoin. The zero
	// period is none read yet.
	competition period = iota + 1
	// validation is seal validation won by Dusk, the bot a member (dusk_priest_2a,
	// 2c).
	validation
	// other is every other page: recruitment, results, a validation Dusk did not
	// win or a tie (2b, 2d, 4, 5, 6): no dungeon is open to the bot.
	other
)

// page is a page of the priest's, as its text names it.
type page uint8

const (
	links page = iota // led by its links
	// member is signs_33_dusk_member: already a member.
	member
	// accepted is signs_4_dusk: the sign-up succeeded.
	accepted
	// denied is signs_33_dusk_no (a castle-owning clan) or
	// signs_33_dusk_firstclass (no first profession).
	denied
	// sealStatus is the seal status page (signspriest sealStatus).
	sealStatus
	// validated is dusk_priest_2a or 2c.
	validated
)

// classify names the priest's page html by the text that tells it apart from the
// others (data/html/seven_signs, signspriest.sealStatus).
func classify(html string) page {
	switch {
	case strings.Contains(html, "already a member"):
		return member
	case strings.Contains(html, "application has been accepted"):
		return accepted
	case strings.Contains(html, "Participation Denied"):
		return denied
	case strings.Contains(html, "[Seal of "):
		return sealStatus
	case strings.Contains(html, "seal validation period is underway") && strings.Contains(html, "Revolutionaries of Dusk have vanquished"):
		return validated
	}
	return links
}

// duskSeals are the seals the status page html names Dusk the owner of, Strife
// left out: a member never votes it.
func duskSeals(html string) []Seal {
	var out []Seal
	for _, s := range []struct {
		seal Seal
		name string
	}{{botclient.SealAvarice, "Avarice"}, {botclient.SealGnosis, "Gnosis"}} {
		if strings.Contains(html, "[Seal of "+s.name+": Revolutionaries of Dusk]") {
			out = append(out, s.seal)
		}
	}
	return out
}

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: the members, the seal voted, the CP stock.
	Persona *botclient.Persona
	// Cfg holds the travel map the spawns of the priestesses and the item weights
	// are read from (nil: none is walked to out of sight, no weight limits a
	// trade).
	Cfg *botclient.BrainConfig
	// Visitor picks the priestess and takes the visit on to her page; its
	// Following and Party gate Pick as the present brain's pickVisit does.
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	// Walker is told of the talk to the priestess after the stone exchange
	// (Talking).
	Walker *walk.Walker
	// Pvp is the CP stock the priest stop fills, Shop the supply floor its
	// purchase keeps. Either nil is that feature off: no stock to fill, no
	// floor.
	Pvp  *pvp.Pvp
	Shop *shop.Shop
}

// SevenSigns is the Seven Signs errand of one bot (rule "signs") and what the
// priests told it. It is owned by the brain goroutine. The server is the only
// record of the membership: after a restart the bot reads it from a priest's page
// again.
type SevenSigns struct {
	d Deps
	v errand.Visit
	// page is what the priest's open page is, held reports the seals the status
	// page named Dusk the owner of, statusRead whether the visit read it, and
	// bypasses how many links the visit sent.
	page       page
	held       []Seal
	statusRead bool
	bypasses   int
	// member is set when a priest's page told the bot it is a Dusk member, period
	// the period it told, readAt when, and gnosis that Dusk, the validation's
	// winner, owns the Seal of Gnosis.
	member bool
	period period
	readAt time.Time
	gnosis bool
	// restUntil is when the next visit may start.
	restUntil time.Time
	// The priest stop (X19, sevensigns_priest.go): step is where it is, trip its
	// trip to multisell 500, row the next CP row it trades (priestRows), and
	// stopUntil when the next stop may start.
	step      priestStep
	trip      multisell.Trip
	row       int
	stopUntil time.Time
	// shunned are the priests, by template id, that served the bot nothing, and
	// refused the seals whose dungeon gatekeeper turned the bot away, until a
	// time.
	shunned kit.Holds[int32]
	refused kit.Holds[Seal]
}

// New is the Seven Signs errand of the bot d describes.
func New(d Deps) *SevenSigns {
	return &SevenSigns{d: d, shunned: make(kit.Holds[int32]), refused: make(kit.Holds[Seal])}
}

// on reports whether the errand holds what it reads: a world and a persona.
func (s *SevenSigns) on() bool { return s != nil && s.d.World != nil && s.d.Persona != nil }

// runs reports whether the rule can run: it walks to a priestess and talks to
// her, which takes the visitor and the walker.
func (s *SevenSigns) runs() bool { return s.on() && s.d.Visitor != nil && s.d.Walker != nil }

// Active reports whether a visit to a priestess runs.
func (s *SevenSigns) Active() bool { return s != nil && s.v.Active() }

// mode reports whether the bot plays Seven Signs member mode.
func (s *SevenSigns) mode() bool { return view.SignsMode(s.d.World, s.d.Persona) }

// giveUp records that the visit stopped at st, and why.
func (s *SevenSigns) giveUp(st errand.Step, why errand.Reason) {
	s.d.Recorder.GiveUp(errand.Signs, st, why)
}

// end ends the visit; the next one starts no sooner than rest from now.
func (s *SevenSigns) end(now time.Time, rest time.Duration) {
	s.clear()
	s.restUntil = now.Add(rest)
}

// clear drops the visit and what it held: the page, the seals read, the links
// sent, the priest stop.
func (s *SevenSigns) clear() {
	s.v, s.page, s.held, s.statusRead, s.bypasses = errand.Visit{}, links, nil, false, 0
	s.step, s.trip, s.row = priestNone, multisell.Trip{}, 0
}

// shun ends the visit and leaves its priest alone for errand.ShunFor.
func (s *SevenSigns) shun(now time.Time) {
	s.shunned.Set(s.v.NPCID(), now.Add(errand.ShunFor))
	s.end(now, errand.ShunFor)
}

// Sent records a packet of the visit that went out at now (the sent hook
// signsSent): a bypass counts toward signsBypasses (a link the pacer holds does
// not), a bypass or a talk leaves the page behind, and the priest stop moves on
// (priestSent).
func (s *SevenSigns) Sent(a Action, now time.Time) {
	if !s.on() || !s.v.Active() || a.Object() == 0 || a.Object() != s.v.Obj() {
		return
	}
	s.priestSent(a, now)
	if a.Kind() == botclient.ActBypass {
		s.bypasses++
	}
	if a.Kind() == botclient.ActMultiSellChoose {
		return
	}
	s.v.Sent(a, now)
	if a.Kind() == botclient.ActBypass || a.Kind() == botclient.ActTalk {
		s.page = links
	}
}

// fresh reports whether what the priests told is recent enough to act on.
func (s *SevenSigns) fresh(now time.Time) bool {
	return !s.readAt.IsZero() && now.Sub(s.readAt) < signsFresh
}

// vote is the seal the bot signs up with: pref when Dusk holds it, else another
// seal Dusk holds (never Strife, duskSeals), else pref.
func (s *SevenSigns) vote(pref Seal) Seal {
	if len(s.held) == 0 || slices.Contains(s.held, pref) {
		return pref
	}
	return s.held[0]
}

// Enters reports whether the bot asks a dungeon gatekeeper of seal in at now
// (server sevensigns.DungeonEntry): a member in the competition, or in a
// validation Dusk won, of the Seal of Gnosis only when Dusk owns it; never a seal
// whose gatekeeper turned it away lately. Off: false (the trip's SignsEnters).
func (s *SevenSigns) Enters(seal Seal, now time.Time) bool {
	if !s.on() || !s.mode() || !s.member || !s.fresh(now) || s.refused.Held(seal, now) {
		return false
	}
	switch s.period {
	case competition:
		return true
	case validation:
		return seal != botclient.SealGnosis || s.gnosis
	}
	return false
}

// Farms reports whether the bot farms the spots of Seven Signs event ev
// (datapack.SevenSignsEvent) at now: the competition's ssq_event makers while it
// enters, and in a validation Dusk won the makers the seal's Dusk ownership
// switches on (ssq_seal1_twilight in the necropolises, ssq_seal2_twilight in the
// catacombs). Off: false, the spot stays shut (the spots' SignsFarms).
func (s *SevenSigns) Farms(ev string, now time.Time) bool {
	if !s.on() {
		return false
	}
	switch s.period {
	case competition:
		return ev == "ssq_event" && (s.Enters(botclient.SealAvarice, now) || s.Enters(botclient.SealGnosis, now))
	case validation:
		switch ev {
		case "ssq_seal1_twilight":
			return s.Enters(botclient.SealAvarice, now)
		case "ssq_seal2_twilight":
			return s.Enters(botclient.SealGnosis, now)
		}
	}
	return false
}

// Refused records a dungeon gatekeeper of seal turning the bot away at now (no
// teleport after its link): the bot asks none of the seal's again until it reads
// the period anew. Off: nothing (the trip's SignsRefused).
func (s *SevenSigns) Refused(seal Seal, now time.Time) {
	if s.on() {
		s.refused.Set(seal, now.Add(signsFresh))
	}
}

// Rule is rule "signs", a rule 9 errand of Seven Signs member mode: a member with
// a first profession walks to a Dusk Priestess and reads her pages: in the
// competition it signs up, once, voting the seal Dusk already holds (the status
// page) or SevenSignsPolicy.Seal; on every visit it reads the period and its
// membership, what opens the dungeons (Enters). A priest whose pages lead
// nowhere, or that no route reaches, is shunned. Bypasses pass the bypass gate,
// legs and clicks the frame pacer, at most signsBypasses links a visit. In a
// validation Dusk won, the visit goes on to the priest stop (priestNext,
// priestTrade) while the CP stock is short.
func (s *SevenSigns) Rule(now time.Time) (Action, bool) {
	if !s.runs() {
		return Action{}, false
	}
	if s.d.World.Self.InCombat || (!s.v.Active() && !s.start(now)) {
		return Action{}, false
	}
	v := &s.v
	switch {
	case s.step == priestTrip && s.trip.Step() != multisell.Path:
		return s.priestTrade(now)
	case v.Opened() && s.step == priestExchanged:
		return s.priestTalk(now)
	}
	if v.Opened() {
		cmd, rest := s.next(now)
		if cmd == "" {
			switch {
			case s.step != priestNone, s.page == sealStatus && rest == errand.ShunFor:
				// The stop's page, or the status page, lacks the link to go on by.
				s.giveUp(errand.StepPage, errand.ReasonNoLink)
			case s.page == denied:
				s.giveUp(errand.StepPage, errand.ReasonRefused)
			}
			s.end(now, rest)
			return Action{}, false
		}
		if s.bypasses >= signsBypasses {
			s.giveUp(errand.StepPage, errand.ReasonBypassCap)
			s.shun(now)
			return Action{}, false
		}
		return errand.BypassTo(v.Obj(), errand.NPCBypass(v.Obj(), cmd)), true
	}
	if s.bypasses > 0 {
		if v.Waiting(now) {
			return Action{}, true
		}
		// The link went unanswered.
		s.giveUp(errand.StepLink, errand.ReasonUnanswered)
		s.shun(now)
		return Action{}, false
	}
	a, ok := s.d.Visitor.Approach(v, now)
	if !ok {
		s.giveUp(errand.StepTalk, v.Why())
		s.shun(now)
		return Action{}, false
	}
	return a, true
}

// start starts a visit when one is due (its rest is over, or a priest stop is,
// priestDue): at the nearest Dusk Priestess in sight, else at the nearest one's
// spawn within signsReach (Visitor.Pick: a bot in a player's party or told to
// follow walks to none out of sight), its shunned priestesses left out, reporting
// whether it did.
func (s *SevenSigns) start(now time.Time) bool {
	if !s.mode() || classTier(s.d.World.Self.ClassID) < 1 || (now.Before(s.restUntil) && !s.priestDue(now)) {
		return false
	}
	npcs := make([]int32, 0, len(duskPriestesses))
	for _, npcID := range duskPriestesses {
		if !s.shunned.Held(npcID, now) {
			npcs = append(npcs, npcID)
		}
	}
	v, ok := s.d.Visitor.Pick(npcs, signsReach, now)
	if ok {
		s.v = v
	}
	return ok
}

// classTier is class id's profession tier: 0 for a base class, 1 to 3 for the
// first to third profession, the depth of its parent chain (the profession table,
// datapack.ClassParent). An id the table does not hold is 0. A copy of botclient's
// and pvp's.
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

// next is the next link of the visit on the priest's open page, or "" and how long
// the errand rests after the visit ends. It records what the page told: the
// period, the membership, the seals Dusk holds.
func (s *SevenSigns) next(now time.Time) (string, time.Duration) {
	if s.step != priestNone {
		if cmd := s.priestNext(now); cmd != "" {
			return cmd, 0
		}
		return "", signsFresh
	}
	has := func(cmd string) bool { return s.d.World.Dialog.Has(errand.NPCBypass(s.v.Obj(), cmd)) }
	switch s.page {
	case member, accepted:
		s.member, s.period, s.readAt = true, competition, now
		return "", signsFresh
	case denied:
		return "", signsCycle
	case sealStatus:
		if has(signsBack) {
			return signsBack, 0
		}
		return "", errand.ShunFor
	case validated:
		// Only a member of the winning cabal is greeted with 2a or 2c
		// (folk_chat_signs.go priestPage).
		s.member, s.period, s.readAt, s.gnosis = true, validation, now, has(signsHunting)
		if cmd := s.priestNext(now); cmd != "" {
			return cmd, 0
		}
		return "", signsFresh
	case links:
	}
	seal := s.vote(s.d.Persona.SevenSigns.VotedSeal())
	switch {
	case has(signsUp(seal)):
		return signsUp(seal), 0
	case has(signsPick(seal)):
		if !s.statusRead && has(signsStatus) {
			return signsStatus, 0
		}
		return signsPick(seal), 0
	case has(signsAsk):
		return signsAsk, 0
	case has(signsJoin):
		// The server clears every cabal when a validation ends (server
		// sevensigns.go, the turn out of SealValidation): a membership read in
		// another period, or a cycle ago, is of a past competition; a member's
		// sign-up pages tell it again.
		if s.period != competition || now.Sub(s.readAt) >= signsCycle {
			s.member = false
		}
		s.period, s.readAt = competition, now
		if s.member {
			return "", signsFresh
		}
		return signsJoin, 0
	}
	// Any other greeting: no competition, and no validation Dusk won with the bot a
	// member; a validation's 2a or 2c tells a membership again.
	s.member, s.period, s.readAt = false, other, now
	return "", signsFresh
}

// Page moves the visit on with the priest's page ev (the handler signsPage): what
// it is, and the seals the status page names Dusk the owner of.
func (s *SevenSigns) Page(ev botclient.NpcHtmlMessage, _ time.Time) {
	if !s.Active() || !s.v.Page(ev) {
		return
	}
	s.page = classify(ev.HTML)
	if s.page == sealStatus {
		s.held, s.statusRead = duskSeals(ev.HTML), true
	}
}
