package datapack

import "slices"

// helperCallers are the NPC templates whose server script calls more monsters
// when they are hit, and whose helpers no spawnlist row and no datapack
// attribute shows: the Imperial Gravekeeper, which calls four Imperial Slaves
// (27180) at 80, 40 and 20 % of its HP (server
// script/ai/individual/imperial_gravekeeper.go, #1628). Its script binds no
// see-creature hook, so it starts no fight, whatever its aggro range says: a
// bot that does not pick it is not called on.
var helperCallers = []int32{27181}

// CallsHelpers reports whether the NPC template npcID is one of helperCallers:
// the new brain picks no fight with it (farming mayFarm, party mayPull), and
// answers it only when it attacks.
func CallsHelpers(npcID int32) bool { return slices.Contains(helperCallers, npcID) }
