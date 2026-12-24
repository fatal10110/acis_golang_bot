package botclient

import "time"

// What the new brain's market package (internal/brain/market, #1163) takes from kept
// code that stays unexported here: the store types of the world model, the kinds of
// the market board's listings, the server messages a workshop order is answered by and
// the craft level a project's chain is planned at. Constants and a type alias; no
// logic of their own.

// The private store types of UserInfo and CharInfo a market visit looks for
// (storeTypeSell, storeTypeBuy, storeTypeManufacture).
const (
	StoreTypeSell        = storeTypeSell
	StoreTypeBuy         = storeTypeBuy
	StoreTypeManufacture = storeTypeManufacture
)

// StoreKind is the kind of a market board listing (storeKind).
type StoreKind = storeKind

// The kinds of listing the board holds (storeSell, storeBuy, storeManufacture).
const (
	StoreKindSell        = storeSell
	StoreKindBuy         = storeBuy
	StoreKindManufacture = storeManufacture
)

// The system messages that tell a workshop order's outcome (recipe.go, combat_rules.go,
// warehouse.go).
const (
	MsgMissingS2S1ToCreate          = msgMissingS2S1ToCreate
	MsgNotEnoughAdena               = msgNotEnoughAdena
	MsgNotEnoughMP                  = msgNotEnoughMP
	MsgCantOperateStoreDuringCombat = msgCantOperateStoreDuringCombat
)

// ProjectCraftLevel is the craft level a recipe project's chain is planned at, and so a
// seen workshop's (projectCraftLevel).
const ProjectCraftLevel = projectCraftLevel

// What the new brain's demand code of the market (internal/brain/market, docs/new-brain/demand.md)
// takes from kept code that stays unexported here: the ledger's index and its hunting state, the
// scroll hunt's tally and the plain enchant scroll of a kind and grade.

// LedgerIndex is the ledger's index of items by source (DH3, DH8): the next-grade goal and the
// sourced test.
func (r *StoreRegistry) LedgerIndex() *ledgerIndex { return r.index }

// Hunting reports whether the ledger has built its hunt orders (DH4).
func (l *Ledger) Hunting() bool { return l.hunting() }

// ScrollKind is what a scroll hunt event is (scrollKind).
type ScrollKind = scrollKind

// The kinds of scroll hunt event the tally counts.
const (
	ScrollHunted = scrollHunted
	ScrollFound  = scrollFound
	ScrollParty  = scrollParty
)

// NoteScroll tallies a hunt event of a tracked scroll and returns the tally after it; false for
// a scroll the registry does not track.
func (r *StoreRegistry) NoteScroll(item int32, kind ScrollKind) (ScrollHuntCount, bool) {
	return r.noteScroll(item, kind)
}

// ScrollLogDue reports whether a hunt of scroll item is logged now (once a scrollLogGap).
func (r *StoreRegistry) ScrollLogDue(item int32, now time.Time) bool {
	return r.scrollLogDue(item, now)
}

// NormalScroll is the plain enchant scroll of a weapon or armor kind and crystal grade, 0 for
// none (NormalScrolls).
func NormalScroll(weapon bool, grade int32) int32 {
	return NormalScrolls[enchantScroll{weapon: weapon, grade: grade}]
}
