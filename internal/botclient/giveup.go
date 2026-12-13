package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// errandID names an errand that gives up: one that visits an NPC or another
// player's store (the states that hold an npcVisit), one that hands
// something to another player in a trade, or the supply trip.
type errandID uint8

const (
	errandTrip errandID = iota
	errandDyes
	errandClass
	errandTrainer
	errandSigns
	errandShadow
	errandExchange
	errandShop
	errandWarehouse
	errandOlympiad
	errandNewbie
	errandMarket
	// errandHandover, errandCraftHandover, errandScrollSale and
	// errandItemSale run through the market board's hand-over (handover.go):
	// a project's recipe scroll, crafting items, a scroll sale, a customer
	// sale's item. Either side of one records under it.
	errandHandover
	errandCraftHandover
	errandScrollSale
	errandItemSale
	errandFare
	errandCraftGive
	// errandSupply is the supply trip; the gatekeeper trip it may take is
	// errandTrip.
	errandSupply
	errandCount
)

var errandNames = [errandCount]string{
	errandTrip:      "trip",
	errandDyes:      "dyes",
	errandClass:     "class",
	errandTrainer:   "trainer",
	errandSigns:     "signs",
	errandShadow:    "shadow",
	errandExchange:  "exchange",
	errandShop:      "shop",
	errandWarehouse: "warehouse",
	errandOlympiad:  "olympiad",
	errandNewbie:    "newbie",
	errandMarket:    "market",

	errandHandover:      "handover",
	errandCraftHandover: "crafthandover",
	errandScrollSale:    "scrollsale",
	errandItemSale:      "itemsale",
	errandFare:          "fare",
	errandCraftGive:     "craftgive",
	errandSupply:        "supply",
}

func (e errandID) String() string { return errandNames[e] }

// errandStep is where an errand stood when it gave up.
type errandStep uint8

const (
	// stepStart: before any NPC is visited.
	stepStart errandStep = iota
	// stepWalk: walking to a spawn or a listing, outside the approach.
	stepWalk
	// stepTalk: walking to the NPC and talking until its page opens.
	stepTalk
	// stepPage: on the NPC's page, following its links.
	stepPage
	// stepLink: a link went out, its answer awaited.
	stepLink
	// stepList: a list or a window is awaited or open.
	stepList
	// stepRequest: a teleport, a draw, a learn, a trade or an order went
	// out, its answer awaited.
	stepRequest
	// stepPost: a post or a call of the bot's waits for another player, no
	// request out.
	stepPost
	// stepClaim: the bot's claim of another's post waits for that player's
	// trade.
	stepClaim
	stepCount
)

var stepNames = [stepCount]string{
	stepStart:   "start",
	stepWalk:    "walk",
	stepTalk:    "talk",
	stepPage:    "page",
	stepLink:    "link",
	stepList:    "list",
	stepRequest: "request",
	stepPost:    "post",
	stepClaim:   "claim",
}

func (s errandStep) String() string { return stepNames[s] }

// giveUpReason is why an errand gave up.
type giveUpReason uint8

const (
	// reasonNone: no failure.
	reasonNone giveUpReason = iota
	// reasonNotAtSpawn, reasonUnreachable and reasonClicks are the three
	// ways an approach fails (npcVisit.why): the NPC is not at its spawn,
	// the walk there does not arrive, the clicks ran out.
	reasonNotAtSpawn
	reasonUnreachable
	reasonClicks
	// reasonNoNPC: there is no NPC to visit.
	reasonNoNPC
	// reasonLost: the NPC, or the store, went out of sight or closed.
	reasonLost
	// reasonNoLink: the page has no link to go on by.
	reasonNoLink
	// reasonUnanswered: no answer came in time, from the server or the other
	// player.
	reasonUnanswered
	// reasonRefused: the server refused the request.
	reasonRefused
	// reasonNotOffered: the list or window does not offer what the errand
	// came for.
	reasonNotOffered
	// reasonUnaffordable: the bot cannot pay.
	reasonUnaffordable
	// reasonFull: the warehouse has no free slot.
	reasonFull
	// reasonTimeout: the errand's own time bound ran out.
	reasonTimeout
	// reasonBypassCap: the visit sent its last allowed bypass.
	reasonBypassCap
	// reasonUnsettled: a hand-over ended without its trade settling; the
	// server tells no cause (SendTradeDone carries success alone).
	reasonUnsettled
	// reasonNoPath: no way to a town: none on the travel map, or no
	// gatekeeper trip there.
	reasonNoPath
	// reasonTries: the posts the errand allows are spent.
	reasonTries
	reasonCount
)

var reasonNames = [reasonCount]string{
	reasonNone:         "none",
	reasonNotAtSpawn:   "not_at_spawn",
	reasonUnreachable:  "unreachable",
	reasonClicks:       "clicks",
	reasonNoNPC:        "no_npc",
	reasonLost:         "lost",
	reasonNoLink:       "no_link",
	reasonUnanswered:   "unanswered",
	reasonRefused:      "refused",
	reasonNotOffered:   "not_offered",
	reasonUnaffordable: "unaffordable",
	reasonFull:         "full",
	reasonTimeout:      "timeout",
	reasonBypassCap:    "bypass_cap",
	reasonUnsettled:    "unsettled",
	reasonNoPath:       "no_route",
	reasonTries:        "tries",
}

func (r giveUpReason) String() string { return reasonNames[r] }

// GiveUpNames are the names the errand give-ups are counted by, for the
// metrics registry (botmetrics.NewRegistryWithNames).
func GiveUpNames() botmetrics.GiveUpNames {
	return botmetrics.GiveUpNames{
		Errands: append([]string(nil), errandNames[:]...),
		Steps:   append([]string(nil), stepNames[:]...),
		Reasons: append([]string(nil), reasonNames[reasonNone+1:]...),
	}
}

// giveUp records that errand e stopped at step, and why: one log line and
// one counter. It sends nothing and changes no state, so the caller ends the
// errand as before.
func (b *Brain) giveUp(e errandID, step errandStep, why giveUpReason, _ time.Time) {
	s := &b.world.Self
	b.log.Info("errand: gave up", "errand", e.String(), "step", step.String(), "reason", why.String(),
		"character", s.Name, "char_level", s.Level)
	b.metrics.GiveUp(e.String(), step.String(), why.String())
}
