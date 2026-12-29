package datapack

import "slices"

// helperCallers are the NPC templates whose server script calls more monsters
// when they are hit, and whose helpers no spawnlist row and no datapack
// attribute shows: the Imperial Gravekeeper, which calls four Imperial Slaves
// (27180) at 80, 40 and 20 % of its HP (server
// script/ai/individual/imperial_gravekeeper.go, #1628). Its script binds no
// see-creature hook, so it starts no fight itself, whatever its aggro range
// says. Its Slaves do: they never despawn, the server lets them go when it
// dies, and they attack every player they see (script/ai/warrior/
// aggressive_immediate.go, model/actor/npc/party_links.go). So not picking
// the caller is not enough about its ground (Spot.HelperCaller).
var helperCallers = []int32{27181}

// CallsHelpers reports whether the NPC template npcID is one of helperCallers:
// the new brain picks no fight with it (farming mayFarm, party mayPull),
// answers it only when it attacks, and farms no spot on its ground.
func CallsHelpers(npcID int32) bool { return slices.Contains(helperCallers, npcID) }
