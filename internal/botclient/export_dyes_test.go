package botclient

// The dye specs' seam: game data with the symbols of the dye tests and a
// Symbol Maker's spawn.

// The dye of a symbol the specs draw (hennas.xml), the Symbol Maker's NPC
// template and the draw links' symbols.
const (
	DyeMakerNPC = makerNPC
	DyeStr      = dyeStr
	DyeDex      = dyeDex
	DyeStr2     = dyeStr2
	DyeDex2     = dyeDex2
)

// DyeTravel is game data with the symbols of the dye tests (testHennas) and
// one Symbol Maker spawned at maker, so a bot with no maker in sight walks
// to it. It has no merchant: the bot draws with the dyes it carries.
func DyeTravel(maker Point) *TravelMap {
	m := &TravelMap{spawns: map[int32][]Point{makerNPC: {maker}}}
	m.setHennas(testHennas())
	return m
}

// The system messages that refuse a draw or a removal (henna.go,
// warehouse.go).
const (
	DyeMsgNotEnoughItems = msgNotEnoughItems
	DyeMsgCantDraw       = msgCantDrawSymbol
	DyeMsgSymbolsFull    = msgSymbolsFull
	DyeMsgNotEnoughAdena = msgNotEnoughAdena
)
