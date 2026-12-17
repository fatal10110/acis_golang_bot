package errand

import (
	"log/slog"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// ID names an errand that gives up: one that visits an NPC or another
// player's store (the states that hold a Visit), one that hands something to
// another player in a trade, or the supply trip. The names are the ones of
// botclient's (GiveUpNames is equal to botclient.GiveUpNames), so one
// registry counts both brains.
type ID uint8

const (
	Trip ID = iota
	Dyes
	Class
	Trainer
	Signs
	Shadow
	Exchange
	Shop
	Warehouse
	Olympiad
	Newbie
	Market
	// Handover, CraftHandover, ScrollSale and ItemSale run through the
	// market board's hand-over: a project's recipe scroll, crafting items, a
	// scroll sale, a customer sale's item. Either side of one records under
	// it.
	Handover
	CraftHandover
	ScrollSale
	ItemSale
	Fare
	CraftGive
	// Supply is the supply trip; the gatekeeper trip it may take is Trip.
	Supply
	idCount
)

var idNames = [idCount]string{
	Trip:          "trip",
	Dyes:          "dyes",
	Class:         "class",
	Trainer:       "trainer",
	Signs:         "signs",
	Shadow:        "shadow",
	Exchange:      "exchange",
	Shop:          "shop",
	Warehouse:     "warehouse",
	Olympiad:      "olympiad",
	Newbie:        "newbie",
	Market:        "market",
	Handover:      "handover",
	CraftHandover: "crafthandover",
	ScrollSale:    "scrollsale",
	ItemSale:      "itemsale",
	Fare:          "fare",
	CraftGive:     "craftgive",
	Supply:        "supply",
}

// otherName is what a value outside the tables is named: the registry counts
// a name it was not given as "other".
const otherName = "other"

func (e ID) String() string {
	if e >= idCount {
		return otherName
	}
	return idNames[e]
}

// Step is where an errand stood when it gave up.
type Step uint8

const (
	// StepStart: before any NPC is visited.
	StepStart Step = iota
	// StepWalk: walking to a spawn or a listing, outside the approach.
	StepWalk
	// StepTalk: walking to the NPC and talking until its page opens.
	StepTalk
	// StepPage: on the NPC's page, following its links.
	StepPage
	// StepLink: a link went out, its answer awaited.
	StepLink
	// StepList: a list or a window is awaited or open.
	StepList
	// StepRequest: a teleport, a draw, a learn, a trade or an order went
	// out, its answer awaited.
	StepRequest
	// StepPost: a post or a call of the bot's waits for another player, no
	// request out.
	StepPost
	// StepClaim: the bot's claim of another's post waits for that player's
	// trade.
	StepClaim
	stepCount
)

var stepNames = [stepCount]string{
	StepStart:   "start",
	StepWalk:    "walk",
	StepTalk:    "talk",
	StepPage:    "page",
	StepLink:    "link",
	StepList:    "list",
	StepRequest: "request",
	StepPost:    "post",
	StepClaim:   "claim",
}

func (s Step) String() string {
	if s >= stepCount {
		return otherName
	}
	return stepNames[s]
}

// Reason is why an errand gave up.
type Reason uint8

const (
	// ReasonNone: no failure.
	ReasonNone Reason = iota
	// ReasonNotAtSpawn, ReasonUnreachable and ReasonClicks are the three
	// ways an approach fails (Visit.Why): the NPC is not at its spawn, the
	// walk there does not arrive, the clicks ran out.
	ReasonNotAtSpawn
	ReasonUnreachable
	ReasonClicks
	// ReasonNoNPC: there is no NPC to visit.
	ReasonNoNPC
	// ReasonLost: the NPC, or the store, went out of sight or closed.
	ReasonLost
	// ReasonNoLink: the page has no link to go on by.
	ReasonNoLink
	// ReasonUnanswered: no answer came in time, from the server or the
	// other player.
	ReasonUnanswered
	// ReasonRefused: the server refused the request.
	ReasonRefused
	// ReasonNotOffered: the list or window does not offer what the errand
	// came for.
	ReasonNotOffered
	// ReasonUnaffordable: the bot cannot pay.
	ReasonUnaffordable
	// ReasonFull: the warehouse has no free slot.
	ReasonFull
	// ReasonTimeout: the errand's own time bound ran out.
	ReasonTimeout
	// ReasonBypassCap: the visit sent its last allowed bypass.
	ReasonBypassCap
	// ReasonUnsettled: a hand-over ended without its trade settling; the
	// server tells no cause (SendTradeDone carries success alone).
	ReasonUnsettled
	// ReasonNoPath: no way to a town: none on the travel map, or no
	// gatekeeper trip there.
	ReasonNoPath
	// ReasonTries: the posts the errand allows are spent.
	ReasonTries
	reasonCount
)

var reasonNames = [reasonCount]string{
	ReasonNone:         "none",
	ReasonNotAtSpawn:   "not_at_spawn",
	ReasonUnreachable:  "unreachable",
	ReasonClicks:       "clicks",
	ReasonNoNPC:        "no_npc",
	ReasonLost:         "lost",
	ReasonNoLink:       "no_link",
	ReasonUnanswered:   "unanswered",
	ReasonRefused:      "refused",
	ReasonNotOffered:   "not_offered",
	ReasonUnaffordable: "unaffordable",
	ReasonFull:         "full",
	ReasonTimeout:      "timeout",
	ReasonBypassCap:    "bypass_cap",
	ReasonUnsettled:    "unsettled",
	ReasonNoPath:       "no_route",
	ReasonTries:        "tries",
}

func (r Reason) String() string {
	if r >= reasonCount {
		return otherName
	}
	return reasonNames[r]
}

// GiveUpNames are the names the errand give-ups are counted by, for the
// metrics registry (botmetrics.NewRegistryWithNames): the same as
// botclient.GiveUpNames, which the present brain registers.
func GiveUpNames() botmetrics.GiveUpNames {
	return botmetrics.GiveUpNames{
		Errands: append([]string(nil), idNames[:]...),
		Steps:   append([]string(nil), stepNames[:]...),
		Reasons: append([]string(nil), reasonNames[ReasonNone+1:]...),
	}
}

// Recorder is ER1's record of an errand that gave up (docs/errand-stops.md):
// one log line and one counter. It is owned by the brain's goroutine.
type Recorder struct {
	world   *botclient.World
	log     *slog.Logger
	metrics *botmetrics.Bot
}

// NewRecorder is the recorder of the bot whose world is world: the line
// names its character and level. A nil log discards and a nil metrics counts
// nothing.
func NewRecorder(world *botclient.World, log *slog.Logger, metrics *botmetrics.Bot) *Recorder {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Recorder{world: world, log: log, metrics: metrics}
}

// GiveUp records that errand e stopped at step, and why. It sends nothing and
// changes no state, so the caller ends the errand as before. The line and its
// fields are the present brain's (TestSpecErrandGiveUpRecord).
func (r *Recorder) GiveUp(e ID, step Step, why Reason) {
	if r == nil {
		return
	}
	var name string
	var level int32
	if r.world != nil {
		name, level = r.world.Self.Name, r.world.Self.Level
	}
	r.log.Info("errand: gave up", "errand", e.String(), "step", step.String(), "reason", why.String(),
		"character", name, "char_level", level)
	r.metrics.GiveUp(e.String(), step.String(), why.String())
}
