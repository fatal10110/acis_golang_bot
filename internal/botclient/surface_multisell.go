package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// What the new brain's multisell package takes from kept code that stays unexported
// here (docs/new-brain/multisell.md, #1161): the lists and rows the travel map indexed
// from the multisell lists, and the constants and the row reading of the exchange
// (exchange.go) the index shares. Constants, accessors and a call into the code the
// index runs; no logic of their own.

// The exchange lists and what they take (exchange.go, store_sell.go).
const (
	// DualList is the Blacksmith Dual Sword list's name (dualList).
	DualList = dualList
	// KindDual is the dual swords' weapon type (kindDual).
	KindDual = kindDual
	// CrystalD and CrystalC are the Crystal: D-Grade and C-Grade templates an
	// exchange row takes (crystalD, crystalC).
	CrystalD = crystalD
	CrystalC = crystalC
)

// LuxuryLists are the Giran luxury shop's lists (luxuryLists), a copy.
func LuxuryLists() []string { return append([]string(nil), luxuryLists...) }

// ExchangeRow is exchangeRow: row of list name as a recipe of gear.
func ExchangeRow(name string, row datapack.MultisellRow, gear map[int32]GearItem) (pieces []int32, crystals [2]int64, adena int64, ok bool) {
	return exchangeRow(name, row, gear)
}

// RowAdena is rowAdena: the adena multisell row row takes before the castle tax, and
// whether it takes adena alone.
func RowAdena(row datapack.MultisellRow) (int64, bool) { return rowAdena(row) }

// ListName is the name of the row's list, what the bypass "multisell <name>" sends.
func (s MultisellSource) ListName() string { return s.list.name }

// ListID is the wire id of the row's list (botwire.MultiSellListID of its name).
func (s MultisellSource) ListID() int32 { return s.list.id }

// ListReach are the spawned NPCs whose dialog opens the row's list, by NPC id.
func (s MultisellSource) ListReach() []MultisellReach { return s.list.reach }

// Row is the row's datapack entry.
func (s MultisellSource) Row() datapack.MultisellRow { return s.list.rows[s.entry] }
