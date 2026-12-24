package brain

import (
	"fmt"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/prompts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// The errands the kernel holds (docs/new-brain/errand.md): the list of the
// errand.Errand every errand feature registers in its own wire call, in the
// order of the party's statusErrand (partylead.go), and the errand fact
// (facts.Errand) read from it. The fact is computed when it is read, not
// stored: a rule that starts an errand sees it under way at once, inside the
// same decision and on the next event, with no refresh point to forget.

// errandKind is how the kernel treats an errand beyond the fact.
type errandKind uint8

const (
	// errandNamed is an errand the status shows by its name (Hooks.Errand):
	// the first of them under way is Status.Errand.
	errandNamed errandKind = iota
	// errandCounted is an errand that counts in the fact (onErrand holds the
	// bot for it) and that the status does not name: the Newbie Guide visit,
	// the Seven Signs visit, the valuables round, the arena, the warehouse, the gear errand, the
	// enchant, the shadow rental and the exchange. Status.Errand is "" for it, as the
	// present statusErrand has it (the party leader then still hands the bot
	// stranded members), and the Town veto is none of its business.
	errandCounted
	// errandGate is the gatekeeper trip. The status judges it itself (a
	// leader's carry trip is none), and no town errand is up while it is
	// (party_town.go townErrandUp): the travel rule runs below "follow", so
	// holding the member for it would freeze it.
	errandGate
)

// errandOrder is the names of the errands in the order the lists keep them,
// which is statusErrand's (the trainer, the class master, the shop, the
// dyes, the supply trip, the store), then the errands the status does not
// name, and the gatekeeper trip last, with each one's kind. A feature wires by layer, which ranks them otherwise, so the
// list is sorted by this, not by arrival.
var errandOrder = []errandSlot{
	{"train", errandNamed},
	{"classchange", errandNamed},
	{"shop", errandNamed},
	{"dyes", errandNamed},
	{"supply", errandNamed},
	{"store", errandNamed},
	{"newbie", errandCounted},
	{"signs", errandCounted},
	{"valuables", errandCounted},
	{"arena", errandCounted},
	{"warehouse", errandCounted},
	{"gear", errandCounted},
	{"craft", errandCounted},
	{"enchant", errandCounted},
	{"member", errandCounted},
	{"shadow", errandCounted},
	{"exchange", errandCounted},
	{"market", errandCounted},
	{trip.ErrandName, errandGate},
}

type errandSlot struct {
	name string
	kind errandKind
}

func errandRank(name string) int {
	return slices.IndexFunc(errandOrder, func(o errandSlot) bool { return o.name == name })
}

// addErrand holds e in the list, in the place of its name in errandOrder (a
// nil errand is none). It panics for a name that has no place there: an
// errand feature adds its name to the table with its entry.
func (b *Brain) addErrand(e errand.Errand) {
	if e == nil {
		return
	}
	rank := errandRank(e.Name())
	if rank < 0 {
		panic(fmt.Sprintf("brain: the errand %q has no place in errandOrder", e.Name()))
	}
	at, _ := slices.BinarySearchFunc(b.errands, rank, func(have errand.Errand, rank int) int { return errandRank(have.Name()) - rank })
	b.errands = slices.Insert(b.errands, at, e)
}

// errandFact is the errands under way as the one fact (docs/new-brain.md
// section 3): Name the first of them in errandOrder, Active whether any is
// (a gatekeeper trip counts: onErrand), Town whether a town errand is, and
// never while a gatekeeper trip is (townErrandUp), Visits the NPCs they hold.
func (b *Brain) errandFact() facts.Errand {
	f := errand.Fact(b.errands)
	if f.Town && slices.ContainsFunc(b.errands, func(e errand.Errand) bool {
		return errandOrder[errandRank(e.Name())].kind == errandGate && e.Active()
	}) {
		f.Town = false
	}
	return f
}

// statusErrandName is Hooks.Errand of the status: the first under way of the
// errands the status shows by name, "" for none (the trip is the status's to
// judge).
func (b *Brain) statusErrandName() string {
	for _, e := range b.errands {
		if errandOrder[errandRank(e.Name())].kind == errandNamed && e.Active() {
			return e.Name()
		}
	}
	return ""
}

// wireErrands sets what reads the fact, after every feature wired and
// registered its errand: the status's name of the errand and the prompts'
// refusal of an invitation. Both read the list when called, not when set. A
// package that is off has no value here (peek), and its hook stays nil.
func (b *Brain) wireErrands() {
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.Errand = b.statusErrandName
	}
	peek[*prompts.Prompts](b, "prompts").SetOnErrand(func() bool { return b.errandFact().Active })
}
