package botclient

import (
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Role is the part a bot plays (docs/strategy.md, Design section 4): Support
// plays for a party, Damage farms alone, Crafter is the clan crafter (M9).
// The preset sets it (Persona.Role).
type Role uint8

const (
	// RoleNone compiles no build: a persona without a role plays only its
	// own tables and thresholds, and a step without one is in every role's
	// rotation.
	RoleNone Role = iota
	RoleDamage
	RoleSupport
	RoleCrafter
)

func (r Role) String() string {
	switch r {
	case RoleDamage:
		return "damage"
	case RoleSupport:
		return "support"
	case RoleCrafter:
		return "crafter"
	}
	return "none"
}

// Thresholds are the HP and MP percents the shared rules act on (Persona has
// each one's meaning): the build's defaults, which a persona's own non-zero
// value replaces. A negative value turns the threshold off over the build,
// as 0 does without one: below never holds for it.
type Thresholds struct {
	CriticalHP, CrowdedHP, OutmatchedHP int
	MPReserve                           int
	SitHP, SitMP, StandHP, StandMP      int
}

// defaultThresholds are every role's thresholds: the support persona's
// values from before builds (docs/plan.md, support persona), which the
// later M10 rows tune per row (D24).
var defaultThresholds = Thresholds{
	CriticalHP: 20, CrowdedHP: 80, OutmatchedHP: 50,
	MPReserve: 50,
	SitHP:     40, SitMP: 30, StandHP: 90, StandMP: 90,
}

// Override is t with every non-zero value of o in its place.
func (t Thresholds) Override(o Thresholds) Thresholds {
	pick := func(dst *int, v int) {
		if v != 0 {
			*dst = v
		}
	}
	pick(&t.CriticalHP, o.CriticalHP)
	pick(&t.CrowdedHP, o.CrowdedHP)
	pick(&t.OutmatchedHP, o.OutmatchedHP)
	pick(&t.MPReserve, o.MPReserve)
	pick(&t.SitHP, o.SitHP)
	pick(&t.SitMP, o.SitMP)
	pick(&t.StandHP, o.StandHP)
	pick(&t.StandMP, o.StandMP)
	return t
}

// StepTarget is whom a rotation step is cast on.
type StepTarget uint8

const (
	// TargetEnemy is the bot's combat target.
	TargetEnemy StepTarget = iota
	// TargetSelf is the bot itself (an in-combat self buff or sustain).
	TargetSelf
	// TargetOtherAttacker is an attacker the bot is not fighting (Dryad
	// Root on the second one).
	TargetOtherAttacker
	// TargetLeaderTarget is the party leader's target (a support's assist).
	TargetLeaderTarget
)

// Step is one step of a kit's rotation (docs/strategy.md, Design section 4):
// fight casts the first step whose gates pass, else follows the kit's Melee
// policy. A zero field is no gate. Weapons, Charges, ChargeToMax and Undead
// repeat the datapack, so a row leaves them zero and CompileBuild fills them
// from skillTable (Step.fromTable); a row writes one only to differ.
type Step struct {
	Skill int32
	// From is the level the step starts at (the row's "@N"); CompileBuild
	// leaves it out below that level. 0 starts it with the row. A row leaves
	// it zero, and CompileBuild fills it from skillTable where the skill is
	// granted above the row's first level (rowFrom).
	From int32
	// Weapons: the worn weapon's datapack kind must be one of them, or
	// SHIELD for a worn shield (the server checks the held items). Branch
	// marks a branch gate (a row's "Dagger:" or "Bow:" prefix), which only
	// has to fit the skill's weaponsAllowed; a row writes it only where it
	// is narrower than that. Any other gate is the row's bracket gate, which
	// equals the weaponsAllowed (TestBehaviorRowsShipped).
	Weapons []string
	Branch  bool
	// MinTargetHP casts only while the target's HP percent is at least
	// that, SelfHPBelow only with the bot's HP under it and SelfHPAbove
	// only above it, MPAbove only with its MP above it and MPBelow only
	// under it. A target whose HP the bot has not seen counts as full.
	MinTargetHP, SelfHPBelow, SelfHPAbove int
	MPAbove, MPBelow                      int
	// Within casts only while the target is that close, Beyond only while
	// it is farther (a row's "from beyond N"); Attackers only with at least
	// that many attackers.
	Within, Beyond int32
	Attackers      int
	// Target is whom the step is cast on.
	Target StepTarget
	// Idle casts only out of combat.
	Idle bool
	// Charges casts only with at least that many force charges, the skill's
	// own Charges condition; ChargeToMax casts a charging skill only below
	// its maxCharges at the level the bot knows.
	Charges     int
	ChargeToMax bool
	// Opener casts only as the first attack on a fresh target. Spoil casts
	// only on a target nobody spoiled as far as the bot knows: a fresh one,
	// or one its last Spoil was resisted on (Brain.spoils).
	Opener, Spoil bool
	// Once casts at most once per target, whatever attacks went out on it
	// before (Brain.once): unlike Opener, an earlier attack does not use it
	// up. A cast counts once the server took it (the bot's own
	// MagicSkillUse within castTimeout); a refused one does not, and a new
	// target starts afresh.
	Once bool
	// Undead casts only on an undead monster: a template whose race skill
	// is 4290 (TravelMap.undeadOf). The server refuses a skill of datapack
	// target UNDEAD on any other living target (handler/target
	// cast_rejection.go undeadCastRejection; #978).
	Undead bool
	// Debuff marks an opener or debuff a nearly dead monster is not worth:
	// it casts only on a monster at the persona's DebuffFloor HP percent or
	// more (any player, and a monster whose HP the bot has not seen; #979).
	Debuff bool
	// Filler casts only when no self, sustain or attack step passes (a
	// fourth pass, rankFiller, whatever its Target): a charging self skill
	// fed between the attacks it charges (GL's Sonic Focus, TY's Focused
	// Force). Like an attack it waits for MP at the reserve; unlike one it
	// never uses up the opener, and a TargetSelf filler goes out on the
	// bot. The PvP order casts no filler (docs/pvp/layer.md "PvP order").
	Filler bool
	// Role puts the step in that role's rotation only; RoleNone in every
	// role's. CompileBuild leaves the other roles' steps out.
	Role Role
	// The PvP gates (docs/pvp/layer.md "Step fields"): Vs casts only
	// against a player of one of those archetypes (any player when empty;
	// never a monster); PvP only against a player; Interrupt only as the
	// answer to an interrupt-worthy cast landing later than the step would
	// (pvp_layer.go interruptCast); Hold keeps the step ready while the
	// opponent is a caster or healer, cast only as such an answer, and at
	// reuse against any other opponent; Break only while breaking off
	// (X6b) and Peel only on an enemy attacking the bot's healer or leader
	// (X9): neither is cast before those land. Sighted also puts a TargetSelf
	// step up out of combat once a player of Vs the bot may fight comes
	// within sightedReach (ruleRebuff, sightedBuff; #557).
	Vs                   []charmodel.Archetype
	PvP, Interrupt, Hold bool
	Break, Peel, Sighted bool
}

// stepState is what a step's gates read at one decision.
type stepState struct {
	// weapon is the worn weapon's datapack kind, "" with none worn or none
	// known; shield is whether a shield is worn.
	weapon string
	shield bool
	// hp, maxHP, mp and maxMP are the bot's; targetHP and targetMaxHP the
	// target's, both 1 while unseen.
	hp, maxHP, mp, maxMP  int32
	targetHP, targetMaxHP int32
	// dist is the distance to the target.
	dist int32
	// attackers are the attackers the bot may fight; charges its force
	// charges and maxCharges the most its charging skill (the first
	// ChargeToMax step's) holds at the level the bot knows, 0 unknown.
	attackers           int
	charges, maxCharges int
	inCombat            bool
	// fresh is whether no attack of the bot has gone out on the target
	// (Brain.opened); spoilable whether a Spoil step may cast on it
	// (Brain.spoilable).
	fresh, spoilable bool
	// undead is whether the target is an undead monster (Step.Undead).
	undead bool
	// debuffFloor is the persona's DebuffFloor (Step.Debuff).
	debuffFloor int
	// player is whether the target is a player, vs its archetype (Melee
	// when unknown); interrupt is set in the PvP order's interrupt pass,
	// breaking while the bot breaks off (X6b), peel on an enemy attacking
	// the bot's healer or leader (X9).
	player                    bool
	vs                        charmodel.Archetype
	interrupt, breaking, peel bool
	// onced are the skills the server took a cast of on the target since
	// the bot took it as its target (Brain.once): a Once step's skill
	// among them does not go again.
	onced []int32
	// monsterOnly are the skills of the steps that do nothing to a player
	// (Brain.monsterOnly), set only against one: their steps do not go.
	monsterOnly []int32
}

// Passes reports whether every gate of the step holds in st. Target is not
// a gate: fight picks the target by it.
func (s Step) Passes(st stepState) bool {
	if len(s.Weapons) > 0 && !slices.ContainsFunc(s.Weapons, func(k string) bool {
		return k == "SHIELD" && st.shield || k != "SHIELD" && k == st.weapon
	}) {
		return false
	}
	switch {
	case s.MinTargetHP > 0 && below(st.targetHP, st.targetMaxHP, s.MinTargetHP),
		s.SelfHPBelow > 0 && !below(st.hp, st.maxHP, s.SelfHPBelow),
		s.SelfHPAbove > 0 && !above(st.hp, st.maxHP, s.SelfHPAbove),
		s.MPAbove > 0 && !above(st.mp, st.maxMP, s.MPAbove),
		s.MPBelow > 0 && !below(st.mp, st.maxMP, s.MPBelow),
		s.Within > 0 && st.dist > s.Within,
		s.Beyond > 0 && st.dist <= s.Beyond,
		s.Attackers > 0 && st.attackers < s.Attackers,
		s.Charges > 0 && st.charges < s.Charges,
		s.ChargeToMax && st.charges >= st.maxCharges,
		s.Idle && st.inCombat,
		s.Opener && !st.fresh,
		s.Once && slices.Contains(st.onced, s.Skill),
		s.Spoil && !st.spoilable,
		s.Undead && !st.undead,
		s.Debuff && !st.player && st.debuffFloor > 0 && below(st.targetHP, st.targetMaxHP, st.debuffFloor),
		slices.Contains(st.monsterOnly, s.Skill),
		len(s.Vs) > 0 && (!st.player || !slices.Contains(s.Vs, st.vs)),
		s.PvP && !st.player,
		s.Interrupt && !st.interrupt,
		s.Hold && st.player && !st.interrupt && (st.vs == charmodel.Caster || st.vs == charmodel.Healer),
		s.Break && !st.breaking,
		s.Peel && !st.peel:
		return false
	}
	return true
}

// MeleePolicy is when a kit melees once no rotation step passes.
type MeleePolicy uint8

const (
	// MeleeAlways melees whenever no step passes (fighters).
	MeleeAlways MeleePolicy = iota
	// MeleeUnderReserve melees only with MP under MPReserve (casters).
	MeleeUnderReserve
	// MeleeAlone melees only out of a party, whatever its MP
	// (healers): a healer fighting alone melees between its casts, one in
	// a party keeps its MP for its heals (owner decision on #975).
	MeleeAlone
)

// Allows reports whether the policy melees with MP under the reserve or
// not, in a party or alone.
func (m MeleePolicy) Allows(underReserve, alone bool) bool {
	switch m {
	case MeleeUnderReserve:
		return underReserve
	case MeleeAlone:
		return alone
	}
	return true
}

// Toggle is a combat toggle (docs/strategy.md, Design section 9): fight
// turns it on at engage while the bot's MP is above MPAbove and off once MP
// falls under it; out of combat and before the bot sits it goes off. From
// is the level it starts at, as Step.From. Weapons keeps it on only while
// the worn weapon's datapack kind is one of them, as Step.Weapons (WL's
// Polearm Accuracy, whose bonus applies only <using kind="POLE"/>); it goes
// off with another weapon. Servitor keeps it on only while the bot's
// servitor is out and alive (Transfer Pain, rows WK EL PS); it goes off
// once the servitor dies or leaves.
type Toggle struct {
	Skill, From int32
	MPAbove     int
	Weapons     []string
	Servitor    bool
}

// ClassKit is what one class plays (docs/strategy.md, Design section 4): the
// skills it learns, at which trainers, its rotation, its buffs and heals,
// its combat toggles and Relax, its flee skill and melee policy, its gear,
// its dyes and its row's thresholds.
type ClassKit struct {
	// Skills are the skills the bot learns with SP at a trainer, first
	// listed first; Trainers the NPC template ids of the class's trainers.
	Skills, Trainers []int32
	Rotation         []Step
	// PvP is the row's PvP row (docs/pvp/rows.md): the steps fight casts
	// against a player in the PvP order (docs/pvp/layer.md), before and in
	// place of Rotation's steps of the same skills (pvpSteps); the fighter
	// rows ship in kits_pvp_fighter.go (X7), the mystic rows in X8.
	PvP   []Step
	Buffs []Buff
	Heals []Heal
	// Flee is the skill flee casts first when ready (Dash, Sprint); 0 none.
	Flee  int32
	Melee MeleePolicy
	// ServitorLead holds the first attack on a fresh target, after the
	// servitor's order onto it, for Persona.ServitorLead or until the
	// servitor's first swing at it, so the servitor holds the monster's
	// hate (a mystic summoner row's "after ServitorLead",
	// docs/servitors.md section 2).
	ServitorLead bool
	// Summons are the row's summon skills, its own first: the summon rule
	// casts the first the bot knows, of an XP penalty under expPenaltyMax,
	// whose crystals it carries for the cast plus one upkeep step
	// (summonGate). A line lists its first-profession Crystal D summon
	// (1111, 1226, 1128) after its own as the fallback of a bot holding
	// only Crystal D (owner answer 1, D51). ServitorHeal is the servitor
	// heal the servitor rule casts (1127 Servitor Heal), 0 for none;
	// ServitorBuffs the buffs the rebuff rule keeps on the servitor (1140,
	// 1139, 1141, the line's 1144, 1145 or 1146; never 1299, which holds
	// the servitor in place). All empty for a row without a servitor
	// (docs/servitors.md sections 3 and 4).
	Summons       []int32
	ServitorHeal  int32
	ServitorBuffs []int32
	// Corpse are the row's CORPSE_MOB casts the corpse rule makes
	// (docs/servitors.md section 6): the Necromancer's and the Dark
	// Avenger's; the zero value for every other row.
	Corpse CorpseKit
	// Toggles are the combat toggles; Relax is the toggle ruleRest sits
	// with instead of a plain sit (226 Relax, 296 Chameleon Rest), 0 for
	// none; RelaxFrom is the level it starts at (the row's "@N"):
	// CompileBuild leaves Relax 0 below it, so the bot sits plainly.
	Toggles   []Toggle
	Relax     int32
	RelaxFrom int32
	// Sweep is the dwarven spoil flag (docs/strategy.md, Design section 8):
	// the skill ruleSweep casts on the corpse of a monster the bot spoiled
	// (42 Sweeper), 0 for a kit that does not sweep.
	Sweep int32
	// Thresholds are the row's (docs/strategy.md, "Numbers and summary");
	// the zero value compiles defaultThresholds.
	Thresholds Thresholds
	// SpotMargin is the row's spot margin (docs/strategy.md column 10,
	// packFits): tank 1.5, normal 2.0, glass cannon 3.0. 0, a row
	// without one, leaves the model bound off; SpotPolicy.Margin replaces
	// it.
	SpotMargin float64
	// UndeadSpots makes a bot in no party claim the undead spots of its
	// level in reach first (claimOrder, undeadSpots): the Cleric's and the
	// Bishop's, whose own attacks are undead-only (owner decision on #975).
	UndeadSpots bool
	// ServitorSpotMargin replaces SpotMargin while the bot has a servitor
	// out or can summon one (spotMargin): a summoner row's normal 2.0 over
	// its glass cannon 3.0 (docs/servitors.md section 5). 0 keeps
	// SpotMargin.
	ServitorSpotMargin float64
	// Gear is the class's gear table entry, Dyes its dye symbols: the
	// table the dye errand draws where the model cannot value dyes
	// (dyePlan).
	Gear GearClass
	Dyes []int32
	// DyeStats are the base stats (STR, CON, DEX, INT, WIT, MEN) the
	// class's dyes raise (docs/strategy.md column 11): the dye errand draws
	// the symbols raising one of them with the highest value gain
	// (dyePlan); none lets every symbol the class may draw compete.
	DyeStats []string
	// Base are the skills a profession row tags "(base)" or "(base
	// tree)": the profession knows them from its base class (first merged
	// minLvl under 20), which TestBehaviorRowsShipped checks; the brain does
	// not read it.
	Base []int32
	// Fixed are the skills a second-profession row tags "(fixed)": an
	// attack step ranked behind its successor because the profession's own
	// tree does not raise it, so it stays at the level the first profession
	// reached by 39. TestBehaviorRowsShipped checks each is in the merged
	// tree and absent from the class's own; the brain does not read it.
	Fixed []int32
	// Roles are the row's parts that differ by role (docs/strategy.md,
	// "Numbers and summary": "Support / Damage"); a role without one plays
	// the row's own.
	Roles map[Role]RolePart
}

// RolePart is what one role of a row plays in place of the row's own: its
// learn table when non-nil, its melee policy, and its thresholds, each
// non-zero one over the row's.
type RolePart struct {
	Skills     []int32
	Melee      MeleePolicy
	Thresholds Thresholds
}

// RaceProfile is what a race's lines share (docs/strategy.md, Design section
// 4): the profession each class of its lines takes next, and the armor
// kinds its mystic line may wear besides its robes.
type RaceProfile struct {
	Race int32
	// Professions maps a class id to the profession the bot takes next.
	Professions map[int32]int32
	// MysticArmor are the armor kinds a mystic of the race may wear besides
	// the class's (GearClass.Armor), compiled for the build's level and
	// role.
	MysticArmor []ArmorGrant
}

// ArmorGrant is an armor kind a mystic line may wear in Role from level
// From, the level its class tree grants Mastery at; the gear errand weighs
// it only once the bot knows the mastery (Brain.armorKinds).
type ArmorGrant struct {
	Kind    string
	Mastery int32
	From    int32
	Role    Role
}

// The armor masteries of the orc mystic line (data/xml/classes/orcMystic.xml,
// skills/0200-0299.xml): Light Armor Mastery casts ×1.9 and attacks ×1.25 in
// light armor, Heavy Armor Mastery ×1.71 and ×1.25 in heavy armor, both
// with P. Def.
const (
	skillLightArmorMastery int32 = 252
	skillHeavyArmorMastery int32 = 253
)

// raceMysticArmor are the armor kinds by race a mystic line may wear
// besides robes (docs/strategy.md, "Armor kinds by race", rows OM and OS):
// the orc mystic's Support role wears light armor from 7 and heavy armor
// from 14 when they score higher; its Damage role, and every other race's
// mystic, stays in robes, where Spellcraft ranks every other kind far
// below.
var raceMysticArmor = map[int32][]ArmorGrant{
	3: {
		{Kind: "LIGHT", Mastery: skillLightArmorMastery, From: 7, Role: RoleSupport},
		{Kind: "HEAVY", Mastery: skillHeavyArmorMastery, From: 14, Role: RoleSupport},
	},
}

// dyeStats are the base stats each profession's dyes raise, by the rows of
// docs/strategy.md column 11: a second profession raises its first
// profession's stats but the sword singer (21) and bladedancer (34), which
// raise STR where the knights raise CON (#626).
var dyeStats = func() map[int32][]string {
	t := make(map[int32][]string)
	set := func(stats []string, classes ...int32) {
		for _, c := range classes {
			t[c] = stats
		}
	}
	set([]string{"STR"}, 1, 2, 3, 21, 22, 23, 24, 34, 35, 36, 37, 45, 46, 47, 48, 54, 55, 56, 57)
	set([]string{"CON"}, 4, 5, 6, 19, 20, 32, 33)
	set([]string{"DEX", "STR"}, 7, 8, 9)
	set([]string{"INT"}, 11, 12, 13, 14, 26, 27, 28, 39, 40, 41)
	set([]string{"WIT"}, 15, 16, 17, 29, 30)
	set([]string{"MEN"}, 42, 43, 50, 51, 52)
	return t
}()

// Build is what the bot plays: its race profile, its class kit and its role,
// compiled for its class and level, and the thresholds its rules act on.
type Build struct {
	Race RaceProfile
	Kit  ClassKit
	Role Role
	// Branch is the first profession's class id the bot heads for or plays
	// (chooseLine); 0 for a class no branch table goes on from.
	Branch     int32
	Thresholds Thresholds
}

// FromTable is s with the gates its row leaves to skillTable: its skill's
// weaponsAllowed, its charge conditions, and Undead for a skill that goes at
// undead targets only.
func (s Step) FromTable() Step {
	e := SkillTable[s.Skill]
	if s.Weapons == nil {
		s.Weapons = e.Weapons
	}
	if s.Charges == 0 {
		s.Charges = e.Charges
	}
	s.ChargeToMax = s.ChargeToMax || e.ChargeToMax
	s.Undead = s.Undead || e.Target == "UNDEAD" || e.Target == "AURA_UNDEAD"
	return s
}

// tableSteps is a copy of a row's steps with their gates filled
// (Step.fromTable).
func tableSteps(steps []Step) []Step {
	out := make([]Step, len(steps))
	for i, st := range steps {
		out[i] = st.FromTable()
	}
	return out
}

// rowFrom is the From of a step or toggle of skill on the row of class row:
// from, the one written, else the level skillTable says row is granted the
// skill, when that is above the row's first level, else 0. 0 has no level
// filter on purpose: a death can drop a bot a level under its class's first
// (players.properties AllowDelevel), where the server keeps a skill granted
// up to 9 levels above (skillGrantLookahead), and the bot goes on casting it.
// A class the table grants the skill at no level reads 0 too, so the row test
// (TestSkillTableRowGates) holds every class a row serves in the table.
func rowFrom(from, skill, row int32) int32 {
	if from != 0 {
		return from
	}
	if granted := SkillTable[skill].Granted[row]; granted > firstLevel(row) {
		return granted
	}
	return 0
}

// firstLevel is the level class is played from: 1 for a base class, else the
// level of the transfer that makes it (transferTier of its parent).
func firstLevel(class int32) int32 {
	parent, ok := datapack.ParentClass(class)
	if !ok || parent < 0 {
		return 1
	}
	level, _ := transferTier(parent)
	return level
}

// FromTable is bf marked Party when its skill targets the party.
func (bf Buff) FromTable() Buff {
	bf.Party = bf.Party || SkillTable[bf.Skill].Target == "PARTY"
	return bf
}

// LineKits are the combat parts of the kits by base class, the same for a
// line's every profession without its own row (professionKits): the
// fighters play their base rows (fighterKits, S6), the mystics theirs
// (kits_mystic.go, S7).
var LineKits = map[int32]ClassKit{
	classHumanMystic:  HumanMysticKit,
	classElvenMystic:  ElvenMysticKit,
	classDarkMystic:   DarkMysticKit,
	classOrcMystic:    OrcMysticKit,
	HumanFighter.ID:   HumanFighterKit,
	ElvenFighter.ID:   ElvenFighterKit,
	DarkFighter.ID:    DarkFighterKit,
	OrcFighter.ID:     OrcFighterKit,
	DwarvenFighter.ID: DwarvenFighterKit,
}

// ProfessionKit is the kit of class's nearest profession with one in
// professionKits, and that profession, the kit's row: class itself, else its
// parents up to the base class. ok is false when none has one (the base
// class, a line without profession kits, or an id the profession table does
// not hold).
func ProfessionKit(class int32) (ClassKit, int32, bool) {
	for id := class; id >= 0; {
		if k, ok := ProfessionKits[id]; ok {
			return k, id, true
		}
		parent, ok := datapack.ParentClass(id)
		if !ok {
			break
		}
		id = parent
	}
	return ClassKit{}, 0, false
}

// CompileBuild is the build of a bot of race playing class at level in role
// (docs/strategy.md, Design section 4): its profession's kit
// (professionKits; a second profession plays its first profession's until
// it has its own, docs/strategy.md "Second professions"), else its line's
// (LineKits), with the steps, toggles, heals and buffs the role plays from
// the level reached (a buff another one of the level Replaces left out),
// the role's part of the row (ClassKit.Roles) over the row's learn table,
// melee policy and thresholds (defaultThresholds for a row without its
// own), its spot margin, its class's gear and dyes, and its line: the
// branch choice reads choice (chooseLine) for Branch and the professions,
// and a base class or first profession wields its line's weapon
// (branchWeapons), a first profession its own line's too (lineWeapons).
// The gates of the
// steps and buffs that repeat the datapack are filled from skillTable
// (Step.fromTable, Buff.fromTable), and so is a step's and a toggle's From,
// before the level filters on it (rowFrom). The trainers come from the
// datapack (Brain.build). RoleNone compiles the zero Build. The tables are
// Go tables, checked against the shipped datapack by
// TestBehaviorRowsShipped.
func CompileBuild(race, class, level int32, role Role, choice BranchChoice) Build {
	if role == RoleNone {
		return Build{}
	}
	bd := Build{Role: role, Thresholds: defaultThresholds, Race: RaceProfile{Race: race, Professions: make(map[int32]int32)}}
	k := &bd.Kit
	k.Gear, k.Dyes, k.DyeStats = gearClassOf(defaultGearClasses(), class), defaultDyeTable()[class], dyeStats[class]
	if l, ok := ChooseLine(class, role, choice); ok {
		bd.Branch = l.first
		parent, _ := datapack.ParentClass(class)
		if parent < 0 {
			bd.Race.Professions[class] = l.first
		}
		if parent < 0 || class == l.first {
			bd.Race.Professions[l.first] = l.second
			if w := BranchWeapons[l.second]; w != nil {
				k.Gear.Weapons, k.Gear.Shield = w, false
			}
			if w := LineWeapons[l.second]; w != nil && class == l.first {
				k.Gear.Weapons, k.Gear.Shield = w, false
			}
		}
	}
	line, row, ok := ProfessionKit(class)
	base, isBase := datapack.BaseClass(class)
	if !ok && isBase {
		line, row = LineKits[base], base
	}
	if isBase && slices.Contains(mysticClasses, base) {
		for _, g := range raceMysticArmor[race] {
			if g.From <= level && g.Role == role {
				bd.Race.MysticArmor = append(bd.Race.MysticArmor, g)
			}
		}
	}
	plays := func(r Role) bool { return r == RoleNone || r == role }
	k.Skills, k.Flee, k.Melee, k.Base, k.Fixed = line.Skills, line.Flee, line.Melee, line.Base, line.Fixed
	if line.RelaxFrom <= level {
		k.Relax, k.RelaxFrom = line.Relax, line.RelaxFrom
	}
	k.Sweep, k.SpotMargin, k.ServitorSpotMargin = line.Sweep, line.SpotMargin, line.ServitorSpotMargin
	k.ServitorLead, k.Summons, k.ServitorHeal, k.ServitorBuffs = line.ServitorLead, line.Summons, line.ServitorHeal, line.ServitorBuffs
	k.Corpse, k.UndeadSpots = line.Corpse, line.UndeadSpots
	if line.Thresholds != (Thresholds{}) {
		bd.Thresholds = line.Thresholds
	}
	if part, ok := line.Roles[role]; ok {
		if part.Skills != nil {
			k.Skills = part.Skills
		}
		k.Melee, bd.Thresholds = part.Melee, bd.Thresholds.Override(part.Thresholds)
	}
	for _, st := range line.Rotation {
		st.From = rowFrom(st.From, st.Skill, row)
		if st.From <= level && plays(st.Role) {
			k.Rotation = append(k.Rotation, st.FromTable())
		}
	}
	for _, st := range line.PvP {
		st.From = rowFrom(st.From, st.Skill, row)
		if st.From <= level && plays(st.Role) {
			k.PvP = append(k.PvP, st.FromTable())
		}
	}
	for _, h := range line.Heals {
		if h.From <= level && plays(h.Role) {
			k.Heals = append(k.Heals, h)
		}
	}
	for _, tg := range line.Toggles {
		tg.From = rowFrom(tg.From, tg.Skill, row)
		if tg.From <= level {
			k.Toggles = append(k.Toggles, tg)
		}
	}
	for _, bf := range line.Buffs {
		if bf.From <= level && plays(bf.Role) && !slices.ContainsFunc(line.Buffs, func(x Buff) bool { return x.Replaces == bf.Skill && x.From <= level && plays(x.Role) }) {
			k.Buffs = append(k.Buffs, bf.FromTable())
		}
	}
	return bd
}

// Override is bd with the persona's own tables and thresholds in place of
// the build's, for class: each non-nil table and non-zero threshold or spot
// margin of the persona replaces the build's (docs/strategy.md,
// "Overrides").
func (p *Persona) Override(bd Build, class int32) Build {
	k := &bd.Kit
	if p.LearnSkills != nil {
		k.Skills = p.LearnSkills[class]
	}
	if p.Trainers != nil {
		k.Trainers = p.Trainers[class]
	}
	if p.AttackSkills != nil {
		k.Rotation = make([]Step, len(p.AttackSkills))
		for i, id := range p.AttackSkills {
			k.Rotation[i] = Step{Skill: id}
		}
	}
	if p.Heals != nil {
		k.Heals = p.Heals
	}
	if p.Buffs != nil {
		k.Buffs = p.Buffs
	}
	if p.Summons != nil {
		k.Summons = p.Summons
	}
	if p.ServitorHeal != 0 {
		k.ServitorHeal = p.ServitorHeal
	}
	if p.CorpseSummons != nil {
		k.Corpse.Summons = p.CorpseSummons
	}
	if p.ServitorBuffs != nil {
		k.ServitorBuffs = p.ServitorBuffs
	}
	if p.Gear.Classes != nil {
		k.Gear = gearClassOf(p.Gear.Classes, class)
	}
	if p.Dyes.Symbols != nil {
		k.Dyes = p.Dyes.Symbols[class]
	}
	if p.ClassChange.Builds != nil {
		bd.Race.Professions = p.ClassChange.Builds
	}
	if p.Spots.Margin != 0 {
		k.SpotMargin, k.ServitorSpotMargin = p.Spots.Margin, 0
	}
	bd.Thresholds = bd.Thresholds.Override(Thresholds{
		CriticalHP: p.CriticalHP, CrowdedHP: p.CrowdedHP, OutmatchedHP: p.OutmatchedHP,
		MPReserve: p.MPReserve,
		SitHP:     p.SitHP, SitMP: p.SitMP, StandHP: p.StandHP, StandMP: p.StandMP,
	})
	return bd
}

// buildKey is what a compiled build is for: the persona's switch to the
// servitor lines (Persona.ServitorLines) among it, as it changes the
// branch.
type buildKey struct {
	class, level  int32
	role          Role
	servitorLines bool
}

// build is the bot's build now, with the class's trainers from the travel
// map (TravelMap.trainers) and the persona's overrides: CompileBuild
// runs again whenever the bot's class, level, role or servitor lines switch
// differs from the last compile's (the account and the pinned branch it draws the line from are
// the brain's, fixed for its life), so at entry and on every UserInfo that changed its class or
// level. The overrides are applied at each call, so a persona edited between
// compiles still wins.
func (b *Brain) build() Build {
	s := &b.world.Self
	k := buildKey{s.ClassID, s.Level, b.persona.Role, b.persona.ServitorLines}
	if !b.builtOK || b.builtFor != k {
		race, _ := datapack.ClassRace(s.ClassID)
		choice := BranchChoice{Account: b.cfg.account, Pin: b.cfg.Branch, ServitorLines: k.servitorLines}
		b.built, b.builtFor, b.builtOK = CompileBuild(race, s.ClassID, s.Level, k.role, choice), k, true
	}
	bd := b.built
	if m := b.cfg.Travel; m != nil && k.role != RoleNone {
		bd.Kit.Trainers = m.trainers[s.ClassID]
	}
	return b.persona.Override(bd, s.ClassID)
}

// gearClassOf is the first entry of table for class, an entry without
// classes matching any; the zero GearClass when none does.
func gearClassOf(table []GearClass, class int32) GearClass {
	for _, c := range table {
		if len(c.Classes) == 0 || slices.Contains(c.Classes, class) {
			return c
		}
	}
	return GearClass{}
}

// stepState is the state the gates of steps read at now, fighting id.
func (b *Brain) stepState(id int32, steps []Step, now time.Time) stepState {
	s := &b.world.Self
	from := s.Position(now)
	st := stepState{
		hp: s.HP, maxHP: s.MaxHP, mp: s.MP, maxMP: s.MaxMP, targetHP: 1, targetMaxHP: 1,
		attackers: len(b.attackers(now)), inCombat: s.InCombat, fresh: b.opened != id && b.engaged != id,
		charges: int(s.Charges), debuffFloor: b.persona.DebuffFloor,
	}
	st.spoilable = b.spoilable(id, st.fresh)
	if b.once.target == id {
		st.onced = b.once.skills
	}
	if o := b.world.Object(id); o != nil && o.Kind == KindPlayer {
		// No Spoil on a player: the server spoils only a monster
		// (handler/skill/spoil.go), so it would waste the cast.
		st.player, st.spoilable = true, false
		for _, x := range steps {
			if b.monsterOnly(x.Skill) {
				st.monsterOnly = append(st.monsterOnly, x.Skill)
			}
		}
		if r := b.pvp.opponents[id]; r != nil {
			st.vs = r.Archetype
		}
		st.peel = b.peels(id, now)
	}
	if i := slices.IndexFunc(steps, func(x Step) bool { return x.ChargeToMax }); i >= 0 {
		sk := steps[i].Skill
		st.maxCharges = b.cfg.Travel.MaxChargesOf(sk, b.world.Skills[sk].Level)
	}
	if o := b.world.Objects[id]; o != nil {
		if o.MaxHP > 0 {
			st.targetHP, st.targetMaxHP = o.HP, o.MaxHP
		}
		st.dist = int32(math.Sqrt(float64(dist2(from, o.Position(now)))))
		st.undead = o.Kind != KindPlayer && b.cfg.Travel.UndeadOf(o.NPCID)
	}
	if slices.ContainsFunc(steps, func(x Step) bool { return len(x.Weapons) > 0 }) {
		st.weapon, st.shield = b.wornKind()
	}
	return st
}

// wornKind is the datapack kind of the weapon the bot wields, FIST with
// none (the class's fists) and "" for one the travel map does not know, and
// whether it wears a shield.
func (b *Brain) wornKind() (kind string, shield bool) {
	w := b.worn()
	kind = "FIST"
	if it := w[slotWeapon]; it.ObjectID != 0 {
		kind = ""
		if b.cfg.Travel != nil {
			if tmpl, ok := b.cfg.Travel.WornTemplate(it.TemplateID); ok {
				kind = tmpl.Kind
			}
		}
	}
	return kind, w[slotShield].ObjectID != 0
}

// buffWeapon is the worn weapon's kind when a buff of buffs is gated by
// one, else "".
func (b *Brain) buffWeapon(buffs []Buff) string {
	if !slices.ContainsFunc(buffs, func(bf Buff) bool { return len(bf.Weapons) > 0 }) {
		return ""
	}
	kind, _ := b.wornKind()
	return kind
}

// Fits reports whether the buff's gates let it go out with the worn weapon
// kind weapon on a patient of class.
func (bf Buff) Fits(weapon string, class int32) bool {
	return (len(bf.Weapons) == 0 || slices.Contains(bf.Weapons, weapon)) &&
		(len(bf.Members) == 0 || slices.Contains(bf.Members, class))
}

// classOf is the class of patient id: the bot's own or a party member's.
func (b *Brain) classOf(id int32) int32 {
	if id == b.world.Self.ObjectID {
		return b.world.Self.ClassID
	}
	if m := b.world.Party.Members[id]; m != nil {
		return m.ClassID
	}
	return 0
}
