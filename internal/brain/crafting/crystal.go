package crafting

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The cycle's crystallizing of withdrawn gear ahead of its crafts is crafting-clan's
// (crystal_c.go, crystal_supply.go and crystallize.go of the present brain). The cycle calls
// it from its plan, its input, its deposit rows, its start, its make loop and its send hook;
// this file holds those calls with the answers of a cycle that crystallizes nothing, so the
// package plays the cycle without it. The lane that ports the crystallizing replaces this
// file with its own: the names and signatures here are the ones the cycle calls.

// crystalStep is the cycle's crystallizing: want are the templates and counts of gear the
// plan withdraws to crystallize, stopped is set once a breaker tripped.
type crystalStep struct {
	want    map[int32]int32
	stopped bool
}

// rows are the withdrawal rows of the gear to crystallize.
func (*crystalStep) rows() []Row { return nil }

// planCrystallize picks the gear to crystallize from the fresh warehouse list.
func (*Crafting) planCrystallize() {}

// crystalsDue counts the crystals the crystallizing will give as carried in inv (and as in
// the warehouse list, when fromWarehouse).
func (*Crafting) crystalsDue(_, _ map[int32]int64, _ bool) {}

// crystalLeftovers are the deposit rows of the gear withdrawn to crystallize and left
// whole.
func (*Crafting) crystalLeftovers() []Row { return nil }

// crystalTargets are the items the crystallizing still goes through.
func (*Crafting) crystalTargets() []botclient.Item { return nil }

// notePoolGear notes the gear the cycle's pool holds, at the cycle's start and end.
func (*Crafting) notePoolGear() {}

// crystallizeNext is the cycle's next crystallize frame, ahead of its crafts.
func (*Crafting) crystallizeNext(time.Time) (Action, bool) { return Action{}, false }

// crystallizeSent records a crystallize frame that went out.
func (*Crafting) crystallizeSent(Action, time.Time) {}
