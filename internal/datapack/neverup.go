package datapack

import (
	"strings"

	"github.com/fatal10110/acis_golang/shared/model/spawn"
)

// randomSetMaker is the maker type that starts no NPC on its own when
// on_start_spawn is 0: another maker's script event has to wake it (server
// script/maker InstantSpawnRandom).
const randomSetMaker = "maker_instant_spawn_random"

// neverUp is the makers the server never has up in normal play (#1645), by
// lower-case name: a random set member that does not start at boot and that
// no maker which can be up names, straight or through other members.
//
// The server wakes a maker by its name, ignoring case (Npcs.MakerEvent),
// named by another maker's AI parameter (maker_name, maker_name1 to
// maker_name3). Any parameter is read as naming one, so no sender type has to
// be known. Only a random set member is judged: a maker of another type that
// is off at boot may be woken by a script that names it itself
// (frintessa_evilate_maker), and an event or a spawn time starts a maker
// whatever its on_start_spawn says.
func neverUp(makers []*spawn.Maker) map[string]*spawn.Maker {
	asleep := make(map[string]*spawn.Maker)
	var up []*spawn.Maker
	for _, m := range makers {
		if m.AIType == randomSetMaker && !m.OnStart() && m.EventName() == "" && m.SpawnTime.Kind == spawn.SpawnTimeNone {
			asleep[strings.ToLower(m.Name)] = m
		} else {
			up = append(up, m)
		}
	}
	for i := 0; i < len(up); i++ {
		for _, v := range up[i].AIParams {
			name := strings.ToLower(v)
			if m, ok := asleep[name]; ok {
				delete(asleep, name)
				up = append(up, m)
			}
		}
	}
	return asleep
}
