package botclient

import (
	"maps"
	"slices"
)

// planCache is the last gear plan (planGear) kept with every input it read,
// so a call whose inputs all hold returns it instead of planning again
// (#881): the market (marketWants, marketRows), the workshop chain
// (planChain, wantsCraft), the board demand (demandPieces), the shop
// (shopPlan, buyRows) and the grade jump (jumpGoal) all read the plan, most
// of them with nothing changed since the last one. The inputs are compared
// by value, not by an event count: the world's generation moves with every
// chat line and every other player's cast in a busy town, while the plan's
// inputs hold. The travel map and the persona's other policies (shop,
// supply, PvP) are no input that moves: they are built once and never
// written after (a new travel map is a new pointer in the key). Owned by
// the brain goroutine, like the rest of gearState.
type planCache struct {
	ok bool
	planInputs
	// items are the inventory's items: the worn and carried gear, the
	// adena, and the carried shots (shotsBacked).
	items map[int32]Item
	// skills are the bot's skills: Expertise (gearGrade), the armor
	// masteries and the craft levels (workshopKeep, through hold).
	skills map[int32]KnownSkill
	// prices and storeItems are the market prices and store-only pieces
	// (planPieces, piecePrice): rebuilt from the listings read and the
	// faded prices, which the clock ends (listingsTick).
	prices     map[int32]int64
	storeItems []int32
	// refused are the templates the gear errand never wears again, and
	// exchangeRefused the exchange rows never planned again.
	refused         map[int32]bool
	exchangeRefused map[multisellSource]bool
	// stored and known are the bot's own warehouse as last known
	// (WarehouseStatus): its set pieces count as owned (shopPool), and an
	// unknown one holds the second set (secondBuy, setsUnknown).
	stored []WarehouseItem
	known  bool
	// ids and set are the plan.
	ids, set []int32
}

// planInputs are the inputs of a plan computed for the comparison: key the
// ones that compare with ==, and the answers of the reads behind which
// state no event of the bot's own tells.
type planInputs struct {
	key planKey
	// noWear are the carried items the keep hook holds back from wearing
	// (Hold.NoWear, read by upgrade and wearPool), by object id: the
	// persona's own hook's answers, the clan member's hold left out when
	// it is wired (member stands for it).
	noWear map[int32]bool
	// member are the clan member hold's inputs (memberInputs).
	member memberInputs
	// grades are the shot grades the clan's crafters make (sourced,
	// through shotsBacked): the shared craft board's.
	grades []int
}

// planKey is the part of a gear plan's inputs that compares with ==: the
// scalars it reads, and for the deeper reads the values standing in for
// them.
type planKey struct {
	// jump is the grade jump goal's price the plan weighs pieces against
	// (worthBefore).
	jump            int64
	travel          *TravelMap
	gear            gearPolicyKey
	level, class    int32
	load, maxLoad   int32
	clan            int32
	dwarven, common int
	model           *gearModel
	// sets is the model the bot picks its armor by (setValuer).
	sets                 *gearModel
	pvp                  *gearPvP
	floor                int64
	fought, meterMinutes float64
}

// planInputsOf are the inputs of a plan priced against jump now. The gear
// model (valuer) is the same one while the worn set, the reported stats,
// the dyes, the skills, the class, the level and the role hold, and its PvP
// side the same while the mix's rows do (gearPvP); the set model
// (setValuer) the same while those and the spot it values against do. floor is the gear tier's
// floor: the reserve with the clan member's and the valuables' fees. The
// use meter's minutes move only in combat (shotTarget, through shotNeed).
func (b *Brain) planInputsOf(jump int64) planInputs {
	s := &b.world.Self
	in := planInputs{
		key: planKey{
			jump: jump, travel: b.cfg.Travel, gear: gearKeyOf(&b.persona.Gear),
			level: s.Level, class: s.ClassID, load: s.Load, maxLoad: s.MaxLoad,
			clan: b.world.Clan.ID, dwarven: len(b.world.Recipes.Dwarven), common: len(b.world.Recipes.Common),
			floor: b.floor(tierGear), fought: b.meter.fought, meterMinutes: b.meter.minutes,
		},
		grades: b.memberShotGrades(),
	}
	if v := b.valuer(); v != nil {
		in.key.model, in.key.pvp, in.key.sets = v, v.pvp, b.setValuer()
	}
	if b.persona.Holds != nil {
		own := b.hold
		if b.member.wired {
			own, in.member = b.ownHold, b.memberInputsOf()
		}
		for _, it := range b.world.Inventory.Items {
			if !it.Equipped && it.Augmentation == 0 && own(it).NoWear {
				if in.noWear == nil {
					in.noWear = make(map[int32]bool)
				}
				in.noWear[it.ObjectID] = true
			}
		}
	}
	return in
}

// memberInputs are what the clan member's keep hook (memberKeep) reads
// beside the plan's other inputs, so its answers need no asking while they
// and those hold: each answer weighs the item against the gear the bot
// would wear (upgrade, fallsBack, keepsForSet), which is the plan's work
// over again (#881). The rest it reads (the recipe scrolls, the graded
// templates) are the travel map's.
type memberInputs struct {
	// active is memberActive, and false while the hook is being asked.
	active bool
	// materials are the materials the member keeps (memberMaterials): the
	// clan crafters' books and the clan warehouse as last seen.
	materials map[int32]bool
	// valued are the carried graded items that pass the valuable test but
	// its gear part (valuableUnworn), by object id: a valuable is not held.
	valued map[int32]bool
}

// memberInputsOf are the clan member hold's inputs now.
func (b *Brain) memberInputsOf() memberInputs {
	if b.member.inHold || !b.memberActive() {
		return memberInputs{}
	}
	in := memberInputs{active: true, materials: b.memberMaterials()}
	for _, it := range b.world.Inventory.Items {
		if _, graded := b.cfg.Travel.crystals[it.TemplateID]; graded && b.valuableUnworn(it) {
			if in.valued == nil {
				in.valued = make(map[int32]bool)
			}
			in.valued[it.ObjectID] = true
		}
	}
	return in
}

// equal reports whether m and o are the same inputs.
func (m *memberInputs) equal(o *memberInputs) bool {
	return m.active == o.active && maps.Equal(m.materials, o.materials) && maps.Equal(m.valued, o.valued)
}

// holds reports whether c's plan was made from inputs that all hold now,
// in and the brain's state.
func (c *planCache) holds(b *Brain, in *planInputs) bool {
	l := &b.listings
	return c.ok && c.key == in.key && maps.Equal(c.noWear, in.noWear) && c.member.equal(&in.member) && slices.Equal(c.grades, in.grades) &&
		maps.Equal(c.items, b.world.Inventory.Items) && maps.Equal(c.skills, b.world.Skills) &&
		maps.Equal(c.prices, l.prices) && slices.Equal(c.storeItems, l.items) &&
		maps.Equal(c.refused, b.gear.refused) && maps.Equal(c.exchangeRefused, b.exchange.refused) &&
		c.known == b.wh.private.Known && slices.Equal(c.stored, b.wh.private.Contents)
}

// keep stores the plan ids and set made from in and the brain's state now.
func (c *planCache) keep(b *Brain, in planInputs, ids, set []int32) {
	l := &b.listings
	*c = planCache{
		ok: true, planInputs: in,
		items: maps.Clone(b.world.Inventory.Items), skills: maps.Clone(b.world.Skills),
		prices: maps.Clone(l.prices), storeItems: slices.Clone(l.items),
		refused: maps.Clone(b.gear.refused), exchangeRefused: maps.Clone(b.exchange.refused), ids: ids, set: set,
		stored: slices.Clone(b.wh.private.Contents), known: b.wh.private.Known,
	}
}

// gearPolicyKey is a GearPolicy's fields but Classes, which the build's
// class entry (gearClass) stands for: it follows the class and the level,
// and a persona is compiled once.
type gearPolicyKey struct {
	equip, jewelry, buy, shadow, otherArmor            bool
	maxGrade, keepAdena, saveFrom, before, shadowRenew int32
	saveWorth, shotFactor, setBonus                    float64
}

func gearKeyOf(p *GearPolicy) gearPolicyKey {
	return gearPolicyKey{
		equip: p.Equip, jewelry: p.Jewelry, buy: p.Buy, shadow: p.Shadow, otherArmor: p.OtherArmor,
		maxGrade: p.MaxGrade, keepAdena: p.KeepAdena, saveFrom: p.SaveFrom, before: p.SaveBefore, shadowRenew: p.ShadowRenew,
		saveWorth: p.SaveWorth, shotFactor: p.ShotFactor, setBonus: p.SetBonus,
	}
}
