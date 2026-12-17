package view

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// townNames are the names of the towns of the datapack's TownZone.xml by
// their townId, each the text of a server NpcString (model/npcstring
// table.go, the id beside it), copied here as the bot imports no server
// package. A castle town takes its castle's town name, NpcString 1001000
// plus the castleId of its zone, as the server names a castle's town in its
// tax page (network/castle_tax.go townNameNpcString): Heine is Innadril's
// town. A village takes the 1010001-and-up string naming it. Floran (16)
// and Primeval Isle (19) have no string on the server, so no name. A second
// copy of botclient's table, which its party and workshop files still read.
var townNames = map[int]string{
	1:  "The Dark Elf Village",   // 1010003
	2:  "Talking Island Village", // 1010001
	3:  "The Elven Village",      // 1010002
	4:  "Orc Village",            // 1010008
	5:  "The Village of Gludin",  // 1010004
	6:  "Dwarven Village",        // 1010009
	7:  "Gludio",                 // 1001001, castle 1
	8:  "Dion",                   // 1001002, castle 2
	9:  "Giran",                  // 1001003, castle 3
	10: "Oren",                   // 1001004, castle 4
	11: "Hunters Village",        // 1010020
	12: "Aden",                   // 1001005, castle 5
	13: "Goddard",                // 1001007, castle 7
	14: "Rune",                   // 1001008, castle 8
	15: "Innadril",               // 1001006, castle 6
	17: "Schuttgart",             // 1001009, castle 9
}

// TownName is the name of town id (a TownZone townId), "" for a town the
// server names not.
func TownName(id int) string { return townNames[id] }

// NearTownRadius is how far from a town's point (TravelMap.Towns) outside
// its town zone the status still names the town as near: a town zone
// reaches about 7000 from its gatekeepers (Giran's), so this is a few
// thousand past its edge.
const NearTownRadius = 10000

// TownAt is the townId of the town zone of zones that holds at horizontally,
// 0 for none: a town's point is a gatekeeper's spawn, whose height a zone's
// narrow band may miss though it stands in the town.
func TownAt(zones []datapack.Zone, at botclient.Point) int {
	for _, z := range zones {
		if z.TownID != 0 && z.Contains(at.X, at.Y, z.MinZ()) {
			return z.TownID
		}
	}
	return 0
}

// InTown reports at inside a zone of town id, its height in the band as the
// server tests a zone.
func InTown(zones []datapack.Zone, id int, at botclient.Point) bool {
	for _, z := range zones {
		if z.TownID == id && z.Contains(at.X, at.Y, at.Z) {
			return true
		}
	}
	return false
}

// TownStatus sets st's Town to nearest, the travel map's town nearest to
// st.Position (the status feature's nearestTown, a fact here: nil without a
// travel map), and TownName and InTown from that town's zones, towns
// (TravelMap.Zones().Towns): the name inside them or within NearTownRadius of
// the town's point, none past it or for a town the server names not. It
// replaces Brain.townStatus.
func TownStatus(st *botclient.Status, towns []datapack.Zone, nearest *botclient.Point) {
	st.Town, st.TownName, st.InTown = nearest, "", false
	if st.Town == nil {
		return
	}
	id := TownAt(towns, *st.Town)
	name := townNames[id]
	if name == "" {
		return
	}
	st.InTown = InTown(towns, id, st.Position)
	if st.InTown || botclient.Dist2D(st.Position, *st.Town) <= NearTownRadius {
		st.TownName = name
	}
}
