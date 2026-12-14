package botclient

// This file is the datapack's word on every skill a kit casts, compiled in
// because CompileBuild takes no datapack. TestBehaviorRowsShipped checks that
// it equals the datapack; on a machine that has one, rewrite it with
//
//	BOT_DATAPACK_XML=<data/xml> go test ./internal/botclient -run TestBehaviorRowsShipped -update-skill-table
//
// A lane without the datapack that adds a skill to a kit adds its entry here
// by hand; PR CI has the datapack and fails until this file is exactly what
// the command above writes.

// tableSkill is what the table holds of one skill.
type tableSkill struct {
	// Target is the skill's target as the datapack writes it: PARTY is a party
	// skill, UNDEAD and AURA_UNDEAD go at undead targets only.
	Target string
	// Weapons are the weapon kinds of its weaponsAllowed, sorted; nil casts
	// with any weapon.
	Weapons []string
	// Charges is the number of force charges its Charges condition asks for,
	// and ChargeToMax marks a charging skill, which the server refuses from its
	// maximum up (Step.Charges, Step.ChargeToMax).
	Charges     int
	ChargeToMax bool
	// Granted maps a class to the first character level its merged skill tree
	// grants the skill at.
	Granted map[int32]int32
}

// skillTable is keyed by skill id.
var skillTable = map[int32]tableSkill{
	// Triple Slash
	1: {Target: "ONE", Weapons: []string{"DUAL"}, Granted: map[int32]int32{2: 40, 88: 40}},
	// Power Strike
	3: {Target: "ONE", Weapons: []string{"BIGBLUNT", "BIGSWORD", "BLUNT", "SWORD"}, Granted: map[int32]int32{0: 5, 1: 5, 2: 5, 3: 5, 4: 5, 5: 5, 6: 5, 7: 5, 8: 5, 9: 5, 18: 5, 19: 5, 20: 5, 21: 5, 22: 5, 23: 5, 24: 5, 31: 5, 32: 5, 33: 5, 34: 5, 35: 5, 36: 5, 37: 5, 44: 5, 45: 5, 46: 5, 47: 5, 48: 5, 88: 5, 89: 5, 90: 5, 91: 5, 92: 5, 93: 5, 99: 5, 100: 5, 101: 5, 102: 5, 106: 5, 107: 5, 108: 5, 109: 5, 113: 5, 114: 5}},
	// Dash
	4: {Target: "SELF", Granted: map[int32]int32{7: 20, 8: 20, 9: 20, 92: 20, 93: 20}},
	// Double Sonic Slash
	5: {Target: "ONE", Weapons: []string{"DUAL"}, Charges: 3, Granted: map[int32]int32{2: 49, 88: 49}},
	// Sonic Blaster
	6: {Target: "ONE", Weapons: []string{"BIGBLUNT", "BIGSWORD", "BLUNT", "DUAL", "SWORD"}, Charges: 2, Granted: map[int32]int32{2: 43, 88: 43}},
	// Sonic Storm
	7: {Target: "AREA", Weapons: []string{"BIGBLUNT", "BIGSWORD", "BLUNT", "DUAL", "SWORD"}, Charges: 2, Granted: map[int32]int32{2: 49, 88: 49}},
	// Sonic Focus
	8: {Target: "SELF", Weapons: []string{"BIGBLUNT", "BIGSWORD", "BLUNT", "DUAL", "SWORD"}, ChargeToMax: true, Granted: map[int32]int32{2: 40, 88: 40}},
	// Sonic Buster
	9: {Target: "AREA", Weapons: []string{"BIGBLUNT", "BIGSWORD", "BLUNT", "DUAL", "SWORD"}, Charges: 2, Granted: map[int32]int32{2: 43, 88: 43}},
	// Summon Storm Cubic
	10: {Target: "SELF", Granted: map[int32]int32{14: 40, 20: 40, 96: 40, 99: 40}},
	// Mortal Blow
	16: {Target: "ONE", Weapons: []string{"DAGGER"}, Granted: map[int32]int32{0: 5, 1: 5, 2: 5, 3: 5, 4: 5, 5: 5, 6: 5, 7: 5, 8: 5, 9: 5, 18: 5, 19: 5, 20: 5, 21: 5, 22: 5, 23: 5, 24: 5, 31: 5, 32: 5, 33: 5, 34: 5, 35: 5, 36: 5, 37: 5, 88: 5, 89: 5, 90: 5, 91: 5, 92: 5, 93: 5, 99: 5, 100: 5, 101: 5, 102: 5, 106: 5, 107: 5, 108: 5, 109: 5}},
	// Force Burst
	17: {Target: "AREA", Weapons: []string{"DUALFIST"}, Charges: 1, Granted: map[int32]int32{48: 43, 114: 43}},
	// Aura of Hate
	18: {Target: "AURA", Granted: map[int32]int32{5: 40, 6: 40, 20: 40, 33: 40, 90: 40, 91: 40, 99: 40, 106: 40}},
	// Double Shot
	19: {Target: "ONE", Weapons: []string{"BOW"}, Granted: map[int32]int32{9: 40, 24: 40, 37: 40, 92: 40, 102: 40, 109: 40}},
	// Summon Vampiric Cubic
	22: {Target: "SELF", Granted: map[int32]int32{33: 43, 106: 43}},
	// Burst Shot
	24: {Target: "AREA", Weapons: []string{"BOW"}, Granted: map[int32]int32{9: 46, 24: 46, 92: 46, 102: 46}},
	// Aggression
	28: {Target: "ONE", Granted: map[int32]int32{4: 24, 5: 24, 6: 24, 19: 24, 20: 24, 21: 24, 32: 24, 33: 24, 34: 24, 90: 24, 91: 24, 99: 24, 100: 24, 106: 24, 107: 24}},
	// Iron Punch
	29: {Target: "ONE", Weapons: []string{"DUALFIST"}, Granted: map[int32]int32{44: 5, 45: 5, 46: 5, 47: 5, 48: 5, 113: 5, 114: 5}},
	// Summon Phantom Cubic
	33: {Target: "SELF", Granted: map[int32]int32{33: 40, 41: 40, 106: 40, 111: 40}},
	// Force Storm
	35: {Target: "AREA", Weapons: []string{"DUALFIST"}, Charges: 1, Granted: map[int32]int32{48: 49, 114: 49}},
	// Whirlwind
	36: {Target: "AURA", Weapons: []string{"POLE"}, Granted: map[int32]int32{3: 40, 46: 40, 55: 40, 57: 40, 89: 40, 113: 40, 117: 40, 118: 40}},
	// Sweeper
	42: {Target: "CORPSE_MOB", Granted: map[int32]int32{53: 10, 54: 10, 55: 10, 56: 10, 57: 10, 117: 10, 118: 10}},
	// Divine Heal
	45: {Target: "SELF", Granted: map[int32]int32{4: 28, 5: 28, 6: 28, 90: 28, 91: 28}},
	// Life Scavenge
	46: {Target: "CORPSE_MOB", Granted: map[int32]int32{6: 40, 91: 40}},
	// Thunder Storm
	48: {Target: "AURA", Weapons: []string{"POLE"}, Granted: map[int32]int32{3: 40, 89: 40}},
	// Holy Strike
	49: {Target: "UNDEAD", Granted: map[int32]int32{5: 46, 90: 46}},
	// Focused Force
	50: {Target: "SELF", Weapons: []string{"DUALFIST"}, ChargeToMax: true, Granted: map[int32]int32{47: 24, 48: 24, 114: 24}},
	// Lure
	51: {Target: "ONE", Granted: map[int32]int32{8: 52, 23: 52, 93: 52, 101: 52}},
	// Force Blaster
	54: {Target: "ONE", Weapons: []string{"DUALFIST"}, Charges: 1, Granted: map[int32]int32{47: 24, 48: 24, 114: 24}},
	// Power Shot
	56: {Target: "ONE", Weapons: []string{"BOW"}, Granted: map[int32]int32{0: 5, 1: 5, 2: 5, 3: 5, 4: 5, 5: 5, 6: 5, 7: 5, 8: 5, 9: 5, 18: 5, 19: 5, 20: 5, 21: 5, 22: 5, 23: 5, 24: 5, 31: 5, 32: 5, 33: 5, 34: 5, 35: 5, 36: 5, 37: 5, 88: 5, 89: 5, 90: 5, 91: 5, 92: 5, 93: 5, 99: 5, 100: 5, 101: 5, 102: 5, 106: 5, 107: 5, 108: 5, 109: 5}},
	// Elemental Heal
	58: {Target: "SELF", Granted: map[int32]int32{18: 15, 19: 15, 20: 15, 21: 15, 22: 15, 23: 15, 24: 15, 99: 15, 100: 15, 101: 15, 102: 15}},
	// Summon Life Cubic
	67: {Target: "SELF", Granted: map[int32]int32{20: 43, 28: 40, 99: 43, 104: 40}},
	// Drain Health
	70: {Target: "ONE", Granted: map[int32]int32{4: 20, 5: 20, 6: 20, 31: 15, 32: 15, 33: 15, 34: 15, 35: 15, 36: 15, 37: 15, 90: 20, 91: 20, 106: 15, 107: 15, 108: 15, 109: 15}},
	// Iron Will
	72: {Target: "SELF", Granted: map[int32]int32{5: 43, 6: 43, 90: 43, 91: 43}},
	// Bear Spirit Totem
	76: {Target: "SELF", Weapons: []string{"DUALFIST"}, Granted: map[int32]int32{47: 28, 48: 28, 114: 28}},
	// Attack Aura
	77: {Target: "SELF", Granted: map[int32]int32{18: 10, 19: 10, 20: 10, 21: 10, 22: 10, 23: 10, 24: 10, 31: 10, 32: 10, 33: 10, 34: 10, 35: 10, 36: 10, 37: 10, 99: 10, 100: 10, 101: 10, 102: 10, 106: 10, 107: 10, 108: 10, 109: 10}},
	// War Cry
	78: {Target: "SELF", Granted: map[int32]int32{1: 20, 2: 20, 3: 20, 88: 20, 89: 20}},
	// Majesty
	82: {Target: "SELF", Granted: map[int32]int32{4: 20, 5: 20, 6: 20, 90: 20, 91: 20}},
	// Wolf Spirit Totem
	83: {Target: "SELF", Weapons: []string{"DUALFIST"}, Granted: map[int32]int32{47: 20, 48: 20, 114: 20}},
	// Poison Blade Dance
	84: {Target: "AURA", Weapons: []string{"DUAL"}, Granted: map[int32]int32{34: 55, 107: 55}},
	// Reflect Damage
	86: {Target: "SELF", Granted: map[int32]int32{6: 40, 91: 40}},
	// Defense Aura
	91: {Target: "SELF", Granted: map[int32]int32{18: 5, 19: 5, 20: 5, 21: 5, 22: 5, 23: 5, 24: 5, 31: 5, 32: 5, 33: 5, 34: 5, 35: 5, 36: 5, 37: 5, 99: 5, 100: 5, 101: 5, 102: 5, 106: 5, 107: 5, 108: 5, 109: 5}},
	// Shield Stun
	92: {Target: "ONE", Weapons: []string{"SHIELD"}, Granted: map[int32]int32{4: 20, 5: 20, 6: 20, 90: 20, 91: 20}},
	// Rage
	94: {Target: "SELF", Granted: map[int32]int32{45: 24, 46: 24, 113: 24}},
	// Cripple
	95: {Target: "ONE", Weapons: []string{"DUALFIST", "FIST"}, Granted: map[int32]int32{47: 20, 48: 20, 114: 20}},
	// Bleed
	96: {Target: "ONE", Weapons: []string{"DAGGER"}, Granted: map[int32]int32{7: 24, 8: 24, 9: 24, 22: 24, 23: 24, 24: 24, 35: 24, 36: 24, 37: 24, 92: 24, 93: 24, 101: 24, 102: 24, 108: 24, 109: 24}},
	// Rapid Shot
	99: {Target: "SELF", Granted: map[int32]int32{7: 32, 8: 32, 9: 32, 22: 32, 23: 32, 24: 32, 35: 32, 36: 32, 37: 32, 92: 32, 93: 32, 101: 32, 102: 32, 108: 32, 109: 32}},
	// Stun Attack
	100: {Target: "ONE", Weapons: []string{"BIGBLUNT", "BLUNT"}, Granted: map[int32]int32{1: 20, 2: 20, 3: 20, 45: 20, 46: 20, 50: 20, 51: 20, 52: 20, 54: 20, 55: 20, 56: 20, 57: 20, 88: 20, 89: 20, 113: 20, 115: 20, 116: 20, 117: 20, 118: 20}},
	// Stunning Shot
	101: {Target: "ONE", Weapons: []string{"BOW"}, Granted: map[int32]int32{7: 36, 8: 36, 9: 36, 22: 36, 23: 36, 24: 36, 35: 36, 36: 36, 37: 36, 92: 36, 93: 36, 101: 36, 102: 36, 108: 36, 109: 36}},
	// Entangle
	102: {Target: "ONE", Granted: map[int32]int32{19: 36, 20: 36, 21: 36, 22: 36, 23: 36, 24: 36, 99: 36, 100: 36, 101: 36, 102: 36}},
	// Freezing Strike
	105: {Target: "ONE", Granted: map[int32]int32{32: 36, 33: 36, 34: 36, 35: 36, 36: 36, 37: 36, 106: 36, 107: 36, 108: 36, 109: 36}},
	// Ultimate Defense
	110: {Target: "SELF", Granted: map[int32]int32{4: 20, 5: 20, 6: 20, 19: 20, 20: 20, 21: 20, 32: 20, 33: 20, 34: 20, 90: 20, 91: 20, 99: 20, 100: 20, 106: 20, 107: 20}},
	// Ultimate Evasion
	111: {Target: "SELF", Granted: map[int32]int32{7: 28, 8: 28, 9: 28, 22: 28, 23: 28, 24: 28, 35: 28, 36: 28, 37: 28, 92: 28, 93: 28, 101: 28, 102: 28, 108: 28, 109: 28}},
	// Deflect Arrow
	112: {Target: "SELF", Granted: map[int32]int32{4: 24, 5: 24, 6: 24, 19: 24, 20: 24, 21: 24, 32: 24, 33: 24, 34: 24, 90: 24, 91: 24, 99: 24, 100: 24, 106: 24, 107: 24}},
	// Power Break
	115: {Target: "ONE", Granted: map[int32]int32{32: 32, 33: 32, 34: 32, 35: 32, 36: 32, 37: 32, 106: 32, 107: 32, 108: 32, 109: 32}},
	// Stunning Fist
	120: {Target: "ONE", Weapons: []string{"DUALFIST"}, Granted: map[int32]int32{47: 20, 48: 20, 114: 20}},
	// Battle Roar
	121: {Target: "SELF", Granted: map[int32]int32{1: 28, 2: 28, 3: 28, 45: 28, 46: 28, 88: 28, 89: 28, 113: 28}},
	// Spirit Barrier
	123: {Target: "SELF", Granted: map[int32]int32{20: 40, 21: 40, 23: 40, 24: 40, 99: 40, 100: 40, 101: 40, 102: 40}},
	// Poison
	129: {Target: "ONE", Granted: map[int32]int32{32: 20, 33: 20, 34: 20, 35: 20, 36: 20, 37: 20, 106: 20, 107: 20, 108: 20, 109: 20}},
	// Hawk Eye
	131: {Target: "SELF", Granted: map[int32]int32{9: 40, 92: 40}},
	// Guts
	139: {Target: "SELF", Granted: map[int32]int32{45: 36, 46: 36, 113: 36}},
	// Frenzy
	176: {Target: "SELF", Granted: map[int32]int32{45: 32, 46: 32, 113: 32}},
	// Revival
	181: {Target: "SELF", Granted: map[int32]int32{3: 55, 89: 55}},
	// Fatal Strike
	190: {Target: "ONE", Weapons: []string{"BIGBLUNT", "BIGSWORD", "BLUNT", "SWORD"}, Granted: map[int32]int32{2: 40, 46: 40, 88: 40, 113: 40}},
	// Sting
	223: {Target: "ONE", Weapons: []string{"BIGSWORD", "DAGGER", "DUAL", "SWORD"}, Granted: map[int32]int32{32: 24, 33: 24, 34: 24, 35: 24, 36: 24, 37: 24, 106: 24, 107: 24, 108: 24, 109: 24}},
	// Relax
	226: {Target: "SELF", Granted: map[int32]int32{0: 5, 1: 5, 2: 5, 3: 5, 4: 5, 5: 5, 6: 5, 7: 5, 8: 5, 9: 5, 44: 5, 45: 5, 46: 5, 47: 5, 48: 5, 88: 5, 89: 5, 90: 5, 91: 5, 92: 5, 93: 5, 113: 5, 114: 5}},
	// Sprint
	230: {Target: "SELF", Granted: map[int32]int32{19: 32, 20: 32, 21: 32, 22: 32, 23: 32, 24: 32, 99: 32, 100: 32, 101: 32, 102: 32}},
	// Wild Sweep
	245: {Target: "AREA", Weapons: []string{"POLE"}, Granted: map[int32]int32{1: 20, 2: 20, 3: 20, 45: 20, 46: 20, 54: 20, 55: 20, 56: 20, 57: 20, 88: 20, 89: 20, 113: 20, 117: 20, 118: 20}},
	// Spoil
	254: {Target: "ONE", Granted: map[int32]int32{53: 10, 54: 10, 55: 10, 56: 10, 57: 10, 117: 10, 118: 10}},
	// Power Smash
	255: {Target: "ONE", Weapons: []string{"BIGBLUNT", "BIGSWORD", "BLUNT", "SWORD"}, Granted: map[int32]int32{1: 20, 2: 20, 3: 20, 45: 20, 46: 20, 88: 20, 89: 20, 113: 20}},
	// Accuracy
	256: {Target: "SELF", Granted: map[int32]int32{1: 24, 2: 24, 3: 24, 7: 24, 8: 24, 9: 24, 22: 24, 23: 24, 24: 24, 35: 24, 36: 24, 37: 24, 45: 24, 46: 24, 88: 24, 89: 24, 92: 24, 93: 24, 101: 24, 102: 24, 108: 24, 109: 24, 113: 24}},
	// Hammer Crush
	260: {Target: "ONE", Weapons: []string{"BIGBLUNT", "BLUNT"}, Granted: map[int32]int32{2: 40, 46: 40, 51: 40, 52: 40, 55: 40, 57: 40, 88: 40, 113: 40, 115: 40, 116: 40, 117: 40, 118: 40}},
	// Triple Sonic Slash
	261: {Target: "ONE", Weapons: []string{"DUAL"}, Charges: 4, Granted: map[int32]int32{2: 55, 88: 55}},
	// Holy Blessing
	262: {Target: "ONE", Granted: map[int32]int32{5: 40, 90: 40}},
	// Deadly Blow
	263: {Target: "ONE", Weapons: []string{"DAGGER"}, Granted: map[int32]int32{8: 40, 23: 40, 36: 40, 93: 40, 101: 40, 108: 40}},
	// Song of Earth
	264: {Target: "PARTY", Granted: map[int32]int32{21: 55, 100: 55}},
	// Song of Warding
	267: {Target: "PARTY", Granted: map[int32]int32{21: 40, 100: 40}},
	// Song of Wind
	268: {Target: "PARTY", Granted: map[int32]int32{21: 46, 100: 46}},
	// Song of Hunter
	269: {Target: "PARTY", Granted: map[int32]int32{21: 49, 100: 49}},
	// Dance of the Warrior
	271: {Target: "PARTY", Weapons: []string{"DUAL"}, Granted: map[int32]int32{34: 55, 107: 55}},
	// Dance of Inspiration
	272: {Target: "PARTY", Weapons: []string{"DUAL"}, Granted: map[int32]int32{34: 46, 107: 46}},
	// Dance of Fire
	274: {Target: "PARTY", Weapons: []string{"DUAL"}, Granted: map[int32]int32{34: 40, 107: 40}},
	// Dance of Fury
	275: {Target: "PARTY", Weapons: []string{"DUAL"}, Granted: map[int32]int32{34: 58, 107: 58}},
	// Lightning Strike
	279: {Target: "ONE", Granted: map[int32]int32{33: 58, 106: 58}},
	// Burning Fist
	280: {Target: "ONE", Weapons: []string{"DUALFIST"}, Granted: map[int32]int32{48: 40, 114: 40}},
	// Soul Breaker
	281: {Target: "ONE", Weapons: []string{"DUALFIST"}, Granted: map[int32]int32{48: 40, 114: 40}},
	// Puma Spirit Totem
	282: {Target: "SELF", Weapons: []string{"DUALFIST"}, Granted: map[int32]int32{48: 40, 114: 40}},
	// Summon Dark Panther
	283: {Target: "SELF", Granted: map[int32]int32{6: 40, 91: 40}},
	// Hurricane Assault
	284: {Target: "ONE", Weapons: []string{"DUALFIST"}, Charges: 2, Granted: map[int32]int32{47: 36, 48: 36, 114: 36}},
	// Lionheart
	287: {Target: "SELF", Granted: map[int32]int32{1: 36, 2: 36, 3: 36, 45: 36, 46: 36, 88: 36, 89: 36, 113: 36}},
	// Guard Stance
	288: {Target: "SELF", Granted: map[int32]int32{20: 43, 33: 43, 99: 43, 106: 43}},
	// Life Leech
	289: {Target: "ONE", Granted: map[int32]int32{33: 40, 106: 40}},
	// Bison Spirit Totem
	292: {Target: "SELF", Weapons: []string{"DUALFIST"}, Granted: map[int32]int32{48: 68, 114: 68}},
	// Chameleon Rest
	296: {Target: "SELF", Granted: map[int32]int32{23: 46, 101: 46}},
	// Duelist Spirit
	297: {Target: "SELF", Granted: map[int32]int32{2: 64, 88: 64}},
	// Soul of Sagittarius
	303: {Target: "SELF", Granted: map[int32]int32{9: 46, 24: 46, 37: 46, 92: 46, 102: 46, 109: 46}},
	// Song of Vitality
	304: {Target: "PARTY", Granted: map[int32]int32{21: 66, 100: 66}},
	// Dance of the Vampire
	310: {Target: "PARTY", Weapons: []string{"DUAL"}, Granted: map[int32]int32{34: 74, 107: 74}},
	// Vicious Stance
	312: {Target: "SELF", Granted: map[int32]int32{1: 20, 2: 20, 3: 20, 7: 20, 8: 20, 9: 20, 22: 20, 23: 20, 24: 20, 35: 20, 36: 20, 37: 20, 45: 20, 46: 20, 88: 20, 89: 20, 92: 20, 93: 20, 101: 20, 102: 20, 108: 20, 109: 20, 113: 20}},
	// Fatal Counter
	314: {Target: "ONE", Weapons: []string{"BOW"}, Granted: map[int32]int32{37: 60, 109: 60}},
	// Crush of Doom
	315: {Target: "ONE", Weapons: []string{"BIGBLUNT", "BIGSWORD"}, Granted: map[int32]int32{46: 60, 113: 60}},
	// Wrath
	320: {Target: "AREA", Weapons: []string{"POLE"}, Granted: map[int32]int32{3: 66, 46: 66, 55: 66, 57: 66, 89: 66, 113: 66, 117: 66, 118: 66}},
	// Blinding Blow
	321: {Target: "ONE", Weapons: []string{"DAGGER"}, Granted: map[int32]int32{23: 66, 36: 66, 101: 66, 108: 66}},
	// Shield Fortress
	322: {Target: "SELF", Granted: map[int32]int32{5: 64, 6: 64, 20: 64, 33: 64, 90: 64, 91: 64, 99: 64, 106: 64}},
	// Tribunal
	400: {Target: "ONE", Weapons: []string{"BIGBLUNT", "BIGSWORD", "BLUNT", "SWORD"}, Granted: map[int32]int32{5: 55, 20: 55, 90: 55, 99: 55}},
	// Judgment
	401: {Target: "ONE", Weapons: []string{"BIGBLUNT", "BIGSWORD", "BLUNT", "SWORD"}, Granted: map[int32]int32{6: 55, 33: 55, 91: 55, 106: 55}},
	// Arrest
	402: {Target: "ONE", Granted: map[int32]int32{20: 55, 21: 55, 33: 55, 34: 55, 99: 55, 100: 55, 106: 55, 107: 55}},
	// Shackle
	403: {Target: "ONE", Granted: map[int32]int32{5: 55, 6: 55, 90: 55, 91: 55}},
	// Demonic Blade Dance
	408: {Target: "AURA", Weapons: []string{"DUAL"}, Granted: map[int32]int32{34: 55, 107: 55}},
	// Critical Blow
	409: {Target: "ONE", Weapons: []string{"DAGGER"}, Granted: map[int32]int32{8: 55, 93: 55}},
	// Mortal Strike
	410: {Target: "SELF", Weapons: []string{"DAGGER"}, Granted: map[int32]int32{23: 58, 36: 58, 101: 58, 108: 58}},
	// Rapid Fire
	413: {Target: "SELF", Weapons: []string{"BOW"}, Granted: map[int32]int32{24: 60, 102: 60}},
	// Dead Eye
	414: {Target: "SELF", Weapons: []string{"BOW"}, Granted: map[int32]int32{37: 60, 109: 60}},
	// Spirit of Sagittarius
	415: {Target: "SELF", Granted: map[int32]int32{9: 58, 24: 58, 37: 58, 92: 58, 102: 58, 109: 58}},
	// Blessing of Sagittarius
	416: {Target: "SELF", Granted: map[int32]int32{9: 58, 24: 58, 92: 58, 102: 58}},
	// Zealot
	420: {Target: "SELF", Granted: map[int32]int32{46: 58, 48: 58, 113: 58, 114: 58}},
	// Fell Swoop
	421: {Target: "SELF", Weapons: []string{"POLE"}, Granted: map[int32]int32{3: 58, 89: 58}},
	// Polearm Accuracy
	422: {Target: "SELF", Granted: map[int32]int32{3: 58, 46: 58, 55: 58, 57: 58, 89: 58, 113: 58, 117: 58, 118: 58}},
	// War Frenzy
	424: {Target: "SELF", Granted: map[int32]int32{2: 58, 3: 58, 46: 58, 48: 58, 55: 58, 57: 58, 88: 58, 89: 58, 113: 58, 114: 58, 117: 58, 118: 58}},
	// Soul Cry
	1001: {Target: "SELF", Granted: map[int32]int32{49: 1, 50: 1, 51: 1, 52: 1, 115: 1, 116: 1}},
	// Flame Chant
	1002: {Target: "PARTY", Granted: map[int32]int32{50: 30, 51: 30, 52: 30, 115: 30, 116: 30}},
	// Chant of Fire
	1006: {Target: "PARTY", Granted: map[int32]int32{50: 20, 51: 20, 52: 20, 115: 20, 116: 20}},
	// Chant of Battle
	1007: {Target: "PARTY", Granted: map[int32]int32{49: 14, 50: 14, 51: 14, 52: 14, 115: 14, 116: 14}},
	// Chant of Shielding
	1009: {Target: "PARTY", Granted: map[int32]int32{50: 20, 51: 20, 52: 20, 115: 20, 116: 20}},
	// Soul Shield
	1010: {Target: "ONE", Granted: map[int32]int32{49: 7, 50: 7, 51: 7, 52: 7, 115: 7, 116: 7}},
	// Heal
	1011: {Target: "ONE", Granted: map[int32]int32{10: 7, 11: 7, 12: 7, 13: 7, 14: 7, 15: 7, 16: 7, 17: 7, 25: 7, 26: 7, 27: 7, 28: 7, 29: 7, 30: 7, 38: 7, 39: 7, 40: 7, 41: 7, 42: 7, 43: 7, 94: 7, 95: 7, 96: 7, 97: 7, 98: 7, 103: 7, 104: 7, 105: 7, 110: 7, 111: 7, 112: 7}},
	// Recharge
	1013: {Target: "ONE", Granted: map[int32]int32{29: 30, 30: 30, 42: 30, 43: 30, 105: 30, 112: 30}},
	// Battle Heal
	1015: {Target: "ONE", Granted: map[int32]int32{10: 14, 11: 14, 12: 14, 13: 14, 14: 14, 15: 14, 16: 14, 17: 14, 25: 14, 26: 14, 27: 14, 28: 14, 29: 14, 30: 14, 38: 14, 39: 14, 40: 14, 41: 14, 42: 14, 43: 14, 94: 14, 95: 14, 96: 14, 97: 14, 98: 14, 103: 14, 104: 14, 105: 14, 110: 14, 111: 14, 112: 14}},
	// Vitalize
	1020: {Target: "ONE", Granted: map[int32]int32{16: 48, 30: 48, 97: 48, 105: 48}},
	// Group Heal
	1027: {Target: "PARTY", Granted: map[int32]int32{10: 14, 11: 14, 12: 14, 13: 14, 14: 14, 15: 14, 16: 14, 17: 14, 25: 14, 26: 14, 27: 14, 28: 14, 29: 14, 30: 14, 38: 14, 39: 14, 40: 14, 41: 14, 42: 14, 43: 14, 94: 14, 95: 14, 96: 14, 97: 14, 98: 14, 103: 14, 104: 14, 105: 14, 110: 14, 111: 14, 112: 14}},
	// Might of Heaven
	1028: {Target: "UNDEAD", Granted: map[int32]int32{16: 40, 30: 40, 97: 40, 105: 40}},
	// Disrupt Undead
	1031: {Target: "UNDEAD", Granted: map[int32]int32{15: 20, 16: 20, 17: 20, 29: 20, 30: 20, 42: 20, 43: 20, 97: 20, 98: 20, 105: 20, 112: 20}},
	// Mental Shield
	1035: {Target: "ONE", Granted: map[int32]int32{15: 25, 16: 25, 17: 25, 29: 25, 30: 25, 42: 25, 43: 25, 97: 25, 98: 25, 105: 25, 112: 25}},
	// Magic Barrier
	1036: {Target: "ONE", Granted: map[int32]int32{17: 44, 98: 44}},
	// Shield
	1040: {Target: "ONE", Granted: map[int32]int32{10: 7, 11: 7, 12: 7, 13: 7, 14: 7, 15: 7, 16: 7, 17: 7, 25: 7, 26: 7, 27: 7, 28: 7, 29: 7, 30: 7, 38: 7, 39: 7, 40: 7, 41: 7, 42: 7, 43: 7, 94: 7, 95: 7, 96: 7, 97: 7, 98: 7, 103: 7, 104: 7, 105: 7, 110: 7, 111: 7, 112: 7}},
	// Holy Weapon
	1043: {Target: "PARTY_MEMBER", Granted: map[int32]int32{15: 25, 16: 25, 17: 25, 29: 25, 30: 25, 97: 25, 98: 25, 105: 25}},
	// Blessed Body
	1045: {Target: "ONE", Granted: map[int32]int32{17: 44, 98: 44}},
	// Mana Regeneration
	1047: {Target: "SELF", Granted: map[int32]int32{27: 40, 103: 40}},
	// Blessed Soul
	1048: {Target: "ONE", Granted: map[int32]int32{17: 44, 98: 44}},
	// Greater Empower
	1059: {Target: "ONE", Granted: map[int32]int32{42: 25, 43: 25, 112: 25}},
	// Berserker Spirit
	1062: {Target: "PARTY_MEMBER", Granted: map[int32]int32{15: 35, 16: 35, 17: 35, 97: 35, 98: 35}},
	// Silence
	1064: {Target: "ONE", Granted: map[int32]int32{13: 40, 40: 40, 95: 40, 110: 40}},
	// Might
	1068: {Target: "ONE", Granted: map[int32]int32{10: 7, 11: 7, 12: 7, 13: 7, 14: 7, 15: 7, 16: 7, 17: 7, 25: 7, 26: 7, 27: 7, 28: 7, 29: 7, 30: 7, 38: 7, 39: 7, 40: 7, 41: 7, 42: 7, 43: 7, 94: 7, 95: 7, 96: 7, 97: 7, 98: 7, 103: 7, 104: 7, 105: 7, 110: 7, 111: 7, 112: 7}},
	// Focus
	1077: {Target: "ONE", Granted: map[int32]int32{15: 25, 16: 25, 17: 25, 42: 25, 43: 25, 97: 25, 98: 25, 112: 25}},
	// Concentration
	1078: {Target: "ONE", Granted: map[int32]int32{11: 20, 12: 20, 13: 20, 14: 20, 15: 20, 16: 20, 17: 20, 26: 20, 27: 20, 28: 20, 29: 20, 30: 20, 39: 20, 40: 20, 41: 20, 42: 20, 43: 20, 94: 20, 95: 20, 96: 20, 97: 20, 98: 20, 103: 20, 104: 20, 105: 20, 110: 20, 111: 20, 112: 20}},
	// Surrender To Fire
	1083: {Target: "ONE", Granted: map[int32]int32{11: 25, 12: 25, 13: 25, 14: 25, 94: 25, 95: 25, 96: 25}},
	// Acumen
	1085: {Target: "ONE", Granted: map[int32]int32{15: 20, 16: 20, 17: 20, 97: 20, 98: 20}},
	// Haste
	1086: {Target: "ONE", Granted: map[int32]int32{17: 44, 98: 44}},
	// Agility
	1087: {Target: "ONE", Granted: map[int32]int32{29: 25, 30: 25, 105: 25}},
	// Life Drain
	1090: {Target: "ONE", Granted: map[int32]int32{49: 7, 50: 7, 51: 7, 52: 7, 115: 7, 116: 7}},
	// Fear
	1092: {Target: "ONE", Granted: map[int32]int32{49: 14, 50: 14, 51: 14, 52: 14, 115: 14, 116: 14}},
	// Venom
	1095: {Target: "ONE", Granted: map[int32]int32{49: 7, 50: 7, 51: 7, 52: 7, 115: 7, 116: 7}},
	// Dreaming Spirit
	1097: {Target: "ONE", Granted: map[int32]int32{49: 7, 50: 7, 51: 7, 52: 7, 115: 7, 116: 7}},
	// Chill Flame
	1100: {Target: "ONE", Granted: map[int32]int32{49: 7, 50: 7, 51: 7, 52: 7, 115: 7, 116: 7}},
	// Aura Sink
	1102: {Target: "ONE", Granted: map[int32]int32{50: 25, 51: 25, 52: 25, 115: 25, 116: 25}},
	// Frost Flame
	1107: {Target: "ONE", Granted: map[int32]int32{50: 20, 51: 20, 52: 20, 115: 20, 116: 20}},
	// Summon Kat the Cat
	1111: {Target: "SELF", Granted: map[int32]int32{11: 20, 12: 20, 13: 20, 14: 20, 94: 20, 95: 20, 96: 20}},
	// Servitor Heal
	1127: {Target: "SUMMON", Granted: map[int32]int32{11: 20, 12: 20, 13: 20, 14: 20, 26: 20, 27: 20, 28: 20, 39: 20, 40: 20, 41: 20, 94: 20, 95: 20, 96: 20, 103: 20, 104: 20, 110: 20, 111: 20}},
	// Summon Shadow
	1128: {Target: "SELF", Granted: map[int32]int32{39: 20, 40: 20, 41: 20, 110: 20, 111: 20}},
	// Summon Reanimated Man
	1129: {Target: "CORPSE_MOB", Granted: map[int32]int32{13: 44, 95: 44}},
	// Servitor Magic Shield
	1139: {Target: "SUMMON", Granted: map[int32]int32{14: 44, 28: 44, 41: 44, 96: 44, 104: 44, 111: 44}},
	// Servitor Physical Shield
	1140: {Target: "SUMMON", Granted: map[int32]int32{14: 40, 28: 40, 41: 40, 96: 40, 104: 40, 111: 40}},
	// Servitor Haste
	1141: {Target: "SUMMON", Granted: map[int32]int32{14: 44, 28: 44, 41: 44, 96: 44, 104: 44, 111: 44}},
	// Fast Servitor
	1144: {Target: "SUMMON", Granted: map[int32]int32{11: 35, 12: 35, 13: 35, 14: 35, 94: 35, 95: 35, 96: 35}},
	// Bright Servitor
	1145: {Target: "SUMMON", Granted: map[int32]int32{26: 35, 27: 35, 28: 35, 103: 35, 104: 35}},
	// Mighty Servitor
	1146: {Target: "SUMMON", Granted: map[int32]int32{39: 35, 40: 35, 41: 35, 110: 35, 111: 35}},
	// Vampiric Touch
	1147: {Target: "ONE", Granted: map[int32]int32{10: 14, 11: 14, 12: 14, 13: 14, 14: 14, 15: 14, 16: 14, 17: 14, 38: 14, 39: 14, 40: 14, 41: 14, 42: 14, 43: 14, 94: 14, 95: 14, 96: 14, 97: 14, 98: 14, 110: 14, 111: 14, 112: 14}},
	// Death Spike
	1148: {Target: "ONE", Granted: map[int32]int32{13: 44, 40: 44, 95: 44, 110: 44}},
	// Corpse Life Drain
	1151: {Target: "CORPSE_MOB", Granted: map[int32]int32{11: 30, 12: 30, 13: 30, 14: 30, 39: 30, 40: 30, 41: 30, 94: 30, 95: 30, 96: 30, 110: 30, 111: 30}},
	// Corpse Burst
	1155: {Target: "AREA_CORPSE_MOB", Granted: map[int32]int32{13: 48, 95: 48}},
	// Body To Mind
	1157: {Target: "SELF", Granted: map[int32]int32{11: 25, 12: 25, 13: 25, 14: 25, 39: 25, 40: 25, 41: 25, 94: 25, 95: 25, 96: 25, 110: 25, 111: 25}},
	// Slow
	1160: {Target: "ONE", Granted: map[int32]int32{11: 35, 12: 35, 13: 35, 14: 35, 39: 35, 40: 35, 41: 35, 94: 35, 95: 35, 96: 35, 110: 35, 111: 35}},
	// Curse: Weakness
	1164: {Target: "ONE", Granted: map[int32]int32{10: 14, 11: 14, 12: 14, 13: 14, 14: 14, 15: 14, 16: 14, 17: 14, 25: 14, 26: 14, 27: 14, 28: 14, 29: 14, 30: 14, 94: 14, 95: 14, 96: 14, 97: 14, 98: 14, 103: 14, 104: 14, 105: 14}},
	// Curse: Poison
	1168: {Target: "ONE", Granted: map[int32]int32{10: 7, 11: 7, 12: 7, 13: 7, 14: 7, 15: 7, 16: 7, 17: 7, 38: 7, 39: 7, 40: 7, 41: 7, 42: 7, 43: 7, 94: 7, 95: 7, 96: 7, 97: 7, 98: 7, 110: 7, 111: 7, 112: 7}},
	// Aura Burn
	1172: {Target: "ONE", Granted: map[int32]int32{11: 20, 12: 20, 13: 20, 14: 20, 26: 20, 27: 20, 28: 20, 39: 20, 40: 20, 41: 20, 94: 20, 95: 20, 96: 20, 103: 20, 104: 20, 110: 20, 111: 20}},
	// Aqua Swirl
	1175: {Target: "ONE", Granted: map[int32]int32{26: 20, 27: 20, 28: 20, 103: 20, 104: 20}},
	// Tempest
	1176: {Target: "AREA", Granted: map[int32]int32{40: 48, 110: 48}},
	// Wind Strike
	1177: {Target: "ONE", Granted: map[int32]int32{10: 1, 11: 1, 12: 1, 13: 1, 14: 1, 15: 1, 16: 1, 17: 1, 25: 1, 26: 1, 27: 1, 28: 1, 29: 1, 30: 1, 38: 1, 39: 1, 40: 1, 41: 1, 42: 1, 43: 1, 94: 1, 95: 1, 96: 1, 97: 1, 98: 1, 103: 1, 104: 1, 105: 1, 110: 1, 111: 1, 112: 1}},
	// Twister
	1178: {Target: "ONE", Granted: map[int32]int32{39: 20, 40: 20, 41: 20, 110: 20, 111: 20}},
	// Ice Bolt
	1184: {Target: "ONE", Granted: map[int32]int32{10: 7, 11: 7, 12: 7, 13: 7, 14: 7, 15: 7, 16: 7, 17: 7, 25: 7, 26: 7, 27: 7, 28: 7, 29: 7, 30: 7, 38: 7, 39: 7, 40: 7, 41: 7, 42: 7, 43: 7, 94: 7, 95: 7, 96: 7, 97: 7, 98: 7, 103: 7, 104: 7, 105: 7, 110: 7, 111: 7, 112: 7}},
	// Dryad Root
	1201: {Target: "ONE", Granted: map[int32]int32{15: 25, 16: 25, 17: 25, 29: 25, 30: 25, 42: 25, 43: 25, 97: 25, 98: 25, 105: 25, 112: 25}},
	// Wind Walk
	1204: {Target: "ONE", Granted: map[int32]int32{15: 20, 16: 20, 17: 20, 29: 20, 30: 20, 42: 20, 43: 20, 97: 20, 98: 20, 105: 20, 112: 20}},
	// Wind Shackle
	1206: {Target: "ONE", Granted: map[int32]int32{25: 14, 26: 14, 27: 14, 28: 14, 29: 14, 30: 14, 38: 14, 39: 14, 40: 14, 41: 14, 42: 14, 43: 14, 103: 14, 104: 14, 105: 14, 110: 14, 111: 14, 112: 14}},
	// Seal of Binding
	1208: {Target: "AURA", Granted: map[int32]int32{50: 25, 51: 25, 52: 25, 115: 25, 116: 25}},
	// Self Heal
	1216: {Target: "SELF", Granted: map[int32]int32{10: 1, 11: 1, 12: 1, 13: 1, 14: 1, 15: 1, 16: 1, 17: 1, 25: 1, 26: 1, 27: 1, 28: 1, 29: 1, 30: 1, 38: 1, 39: 1, 40: 1, 41: 1, 42: 1, 43: 1, 94: 1, 95: 1, 96: 1, 97: 1, 98: 1, 103: 1, 104: 1, 105: 1, 110: 1, 111: 1, 112: 1}},
	// Greater Heal
	1217: {Target: "ONE", Granted: map[int32]int32{16: 40, 30: 48, 43: 48, 97: 40, 105: 48, 112: 48}},
	// Greater Battle Heal
	1218: {Target: "ONE", Granted: map[int32]int32{16: 40, 97: 40}},
	// Greater Group Heal
	1219: {Target: "PARTY", Granted: map[int32]int32{16: 40, 43: 48, 97: 40, 112: 48}},
	// Blaze
	1220: {Target: "ONE", Granted: map[int32]int32{11: 20, 12: 20, 13: 20, 14: 20, 94: 20, 95: 20, 96: 20}},
	// Curse Chaos
	1222: {Target: "ONE", Granted: map[int32]int32{11: 35, 12: 35, 13: 35, 14: 35, 39: 35, 40: 35, 41: 35, 94: 35, 95: 35, 96: 35, 110: 35, 111: 35}},
	// Summon Boxer the Unicorn
	1226: {Target: "SELF", Granted: map[int32]int32{26: 20, 27: 20, 28: 20, 103: 20, 104: 20}},
	// Chant of Life
	1229: {Target: "PARTY", Granted: map[int32]int32{50: 20, 51: 20, 52: 20, 115: 20, 116: 20}},
	// Prominence
	1230: {Target: "ONE", Granted: map[int32]int32{12: 40, 94: 40}},
	// Aura Flare
	1231: {Target: "ONE", Granted: map[int32]int32{12: 40, 27: 40, 94: 40, 103: 40}},
	// Blazing Skin
	1232: {Target: "ONE", Granted: map[int32]int32{12: 40, 94: 40}},
	// Vampiric Claw
	1234: {Target: "ONE", Granted: map[int32]int32{13: 40, 40: 40, 95: 40, 110: 40}},
	// Hydro Blast
	1235: {Target: "ONE", Granted: map[int32]int32{27: 40, 103: 40}},
	// Frost Bolt
	1236: {Target: "ONE", Granted: map[int32]int32{27: 40, 103: 40}},
	// Ice Dagger
	1237: {Target: "ONE", Granted: map[int32]int32{27: 44, 103: 44}},
	// Freezing Skin
	1238: {Target: "ONE", Granted: map[int32]int32{27: 40, 103: 40}},
	// Hurricane
	1239: {Target: "ONE", Granted: map[int32]int32{40: 40, 110: 40}},
	// Guidance
	1240: {Target: "ONE", Granted: map[int32]int32{17: 40, 43: 40, 98: 40, 112: 40}},
	// Death Whisper
	1242: {Target: "ONE", Granted: map[int32]int32{17: 40, 43: 40, 98: 40, 112: 40}},
	// Bless Shield
	1243: {Target: "ONE", Granted: map[int32]int32{17: 40, 30: 40, 98: 40, 105: 40}},
	// Steal Essence
	1245: {Target: "ONE", Granted: map[int32]int32{51: 40, 52: 40, 115: 40, 116: 40}},
	// Chant of Fury
	1251: {Target: "PARTY", Granted: map[int32]int32{52: 48, 116: 48}},
	// Restore Life
	1258: {Target: "ONE", Granted: map[int32]int32{16: 44, 97: 44}},
	// Transfer Pain
	1262: {Target: "SELF", Granted: map[int32]int32{13: 40, 14: 40, 28: 40, 41: 40, 95: 40, 96: 40, 104: 40, 111: 40}},
	// Solar Spark
	1264: {Target: "ONE", Granted: map[int32]int32{26: 25, 27: 25, 28: 25, 103: 25, 104: 25}},
	// Solar Flare
	1265: {Target: "ONE", Granted: map[int32]int32{27: 40, 103: 40}},
	// Shadow Spark
	1266: {Target: "ONE", Granted: map[int32]int32{39: 25, 40: 25, 41: 25, 110: 25, 111: 25}},
	// Shadow Flare
	1267: {Target: "ONE", Granted: map[int32]int32{40: 40, 110: 40}},
	// Vampiric Rage
	1268: {Target: "ONE", Granted: map[int32]int32{42: 30, 43: 30, 112: 30}},
	// Energy Bolt
	1274: {Target: "ONE", Granted: map[int32]int32{11: 20, 12: 20, 13: 20, 14: 20, 26: 20, 27: 20, 28: 20, 94: 20, 95: 20, 96: 20, 103: 20, 104: 20}},
	// Aura Bolt
	1275: {Target: "ONE", Granted: map[int32]int32{12: 40, 27: 40, 94: 40, 103: 40}},
	// Summon Kai the Cat
	1276: {Target: "SELF", Granted: map[int32]int32{14: 40, 96: 40}},
	// Summon Merrow the Unicorn
	1277: {Target: "SELF", Granted: map[int32]int32{28: 40, 104: 40}},
	// Summon Soulless
	1278: {Target: "SELF", Granted: map[int32]int32{41: 40, 111: 40}},
	// Aqua Splash
	1295: {Target: "AREA", Granted: map[int32]int32{27: 58, 103: 58}},
	// Rain of Fire
	1296: {Target: "AREA", Granted: map[int32]int32{12: 58, 94: 58}},
	// Wild Magic
	1303: {Target: "ONE", Granted: map[int32]int32{30: 62, 43: 62, 105: 62, 112: 62}},
	// Advanced Block
	1304: {Target: "ONE", Granted: map[int32]int32{30: 58, 105: 58}},
	// Prayer
	1307: {Target: "PARTY", Granted: map[int32]int32{16: 66, 97: 66}},
	// Chant of Vampire
	1310: {Target: "PARTY", Granted: map[int32]int32{52: 44, 116: 44}},
	// Summon Feline Queen
	1331: {Target: "SELF", Granted: map[int32]int32{14: 56, 96: 56}},
	// Summon Unicorn Seraphim
	1332: {Target: "SELF", Granted: map[int32]int32{28: 56, 104: 56}},
	// Summon Nightshade
	1333: {Target: "SELF", Granted: map[int32]int32{41: 56, 111: 56}},
	// Summon Cursed Man
	1334: {Target: "CORPSE_MOB", Granted: map[int32]int32{13: 56, 95: 56}},
	// Greater Might
	1388: {Target: "ONE", Granted: map[int32]int32{17: 58, 98: 58}},
	// Greater Shield
	1389: {Target: "ONE", Granted: map[int32]int32{17: 58, 98: 58}},
	// War Chant
	1390: {Target: "PARTY", Granted: map[int32]int32{52: 58, 116: 58}},
	// Trance
	1394: {Target: "ONE", Granted: map[int32]int32{16: 56, 30: 56, 97: 56, 105: 56}},
	// Clarity
	1397: {Target: "ONE", Granted: map[int32]int32{30: 58, 105: 58}},
	// Major Heal
	1401: {Target: "ONE", Granted: map[int32]int32{16: 56, 30: 56, 97: 56, 105: 56}},
	// Major Group Heal
	1402: {Target: "PARTY", Granted: map[int32]int32{16: 58, 97: 58}},
}
