package gear

import (
	"maps"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// planCache is the last gear plan (planGear) kept with every input it read, so a call
// whose inputs all hold returns it instead of planning again (#881): the market, the
// workshop chain, the board demand, the shop and the grade jump all read the plan, most
// of them with nothing changed since the last one. The inputs are compared by value,
// not by an event count: the world's generation moves with every chat line and every
// other player's cast in a busy town, while the plan's inputs hold. The travel map and
// the persona's other policies (shop, supply, PvP) are no input that moves: they are
// built once and never written after (a new travel map is a new pointer in the key).
// Owned by the brain goroutine, like the rest of Gear.
type planCache struct {
	ok bool
	planInputs
	// items are the inventory's items: the worn and carried gear, the adena, and the
	// carried shots (Shots.Backed).
	items map[int32]Item
	// skills are the bot's skills: Expertise (grade), the armor masteries and the craft
	// levels (the clan member's hold, through hold).
	skills map[int32]botclient.KnownSkill
	// prices and storeItems are the market prices and store-only pieces
	// (Hooks.Listings): rebuilt from the listings read and the faded prices, which the
	// clock ends.
	prices     map[int32]int64
	storeItems []int32
	// refused are the templates the gear errand never wears again, and exchangeRefused
	// the exchange rows never planned again.
	refused         map[int32]bool
	exchangeRefused map[botclient.MultisellSource]bool
	// stored and known are the bot's own warehouse as last known (Hooks.Warehouse): its
	// set pieces count as owned (shopPool), and an unknown one holds the second set
	// (secondBuy, setsUnknown).
	stored []botclient.WarehouseItem
	known  bool
	// ids and set are the plan.
	ids, set []int32
}

// planInputs are the inputs of a plan computed for the comparison: key the ones that
// compare with ==, and the answers of the reads behind which state no event of the
// bot's own tells.
type planInputs struct {
	key planKey
	// noWear are the carried items the keep hook holds back from wearing (Hold.NoWear,
	// read by upgrade and wearPool), by object id: the persona's own hook's answers, the
	// clan member's hold left out when it is wired (member stands for it).
	noWear map[int32]bool
	// member are the clan member hold's inputs (Hooks.MemberInputs).
	member MemberInputs
	// grades are the shot grades the clan's crafters make (Shots.Sourced, through
	// Backed): the shared craft board's.
	grades []int
}

// planKey is the part of a gear plan's inputs that compares with ==: the scalars it
// reads, and for the deeper reads the values standing in for them.
type planKey struct {
	// jump is the grade jump goal's price the plan weighs pieces against (worthBefore).
	jump            int64
	travel          *botclient.TravelMap
	gear            gearPolicyKey
	level, class    int32
	load, maxLoad   int32
	clan            int32
	dwarven, common int
	model           *gearModel
	// sets is the model the bot picks its armor by (setValuer).
	sets                 *gearModel
	pvp                  *pvpSide
	floor                int64
	fought, meterMinutes float64
}

// planInputsOf are the inputs of a plan priced against jump now. The gear model
// (valuer) is the same one while the worn set, the reported stats, the dyes, the
// skills, the class, the level and the role hold, and its PvP side the same while the
// mix's rows do (pvpSide); the set model (setValuer) the same while those and the spot
// it values against do. floor is the gear tier's floor: the reserve with the clan
// member's and the valuables' fees. The use meter's minutes move only in combat
// (shotTarget, through shotNeed).
func (g *Gear) planInputsOf(jump int64) planInputs {
	w, s := g.d.World, &g.d.World.Self
	in := planInputs{
		key: planKey{
			jump: jump, travel: g.travel(), gear: gearKeyOf(&g.d.Persona.Gear),
			level: s.Level, class: s.ClassID, load: s.Load, maxLoad: s.MaxLoad,
			clan: w.Clan.ID, dwarven: len(w.Recipes.Dwarven), common: len(w.Recipes.Common),
			floor: g.d.Shop.Floor(needs.TierGear), fought: g.d.Meter.Fought(), meterMinutes: g.d.Meter.Minutes(),
		},
		grades: view.MemberShotGrades(w, g.d.Persona, g.d.Cfg),
	}
	if v := g.valuer(); v != nil {
		in.key.model, in.key.pvp, in.key.sets = v, v.pvp, g.setValuer()
	}
	if g.d.Persona.Holds != nil {
		own := g.hold
		if g.d.Hooks.MemberInputs != nil {
			own, in.member = g.ownHold, g.d.Hooks.MemberInputs()
		}
		for _, it := range w.Inventory.Items {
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

// equal reports whether m and o are the same inputs.
func (m *MemberInputs) equal(o *MemberInputs) bool {
	return m.Active == o.Active && maps.Equal(m.Materials, o.Materials) && maps.Equal(m.Valued, o.Valued)
}

// exchangeRefused is the exchange rows the bot never plans again (Hooks.ExchangeRefused).
func (g *Gear) exchangeRefused() map[botclient.MultisellSource]bool {
	if g.d.Hooks.ExchangeRefused == nil {
		return nil
	}
	return g.d.Hooks.ExchangeRefused()
}

// holds reports whether c's plan was made from inputs that all hold now, in and the
// state the plan reads.
func (c *planCache) holds(g *Gear, in *planInputs) bool {
	prices, items := g.listings()
	st := g.warehouse()
	return c.ok && c.key == in.key && maps.Equal(c.noWear, in.noWear) && c.member.equal(&in.member) && slices.Equal(c.grades, in.grades) &&
		maps.Equal(c.items, g.d.World.Inventory.Items) && maps.Equal(c.skills, g.d.World.Skills) &&
		maps.Equal(c.prices, prices) && slices.Equal(c.storeItems, items) &&
		maps.Equal(c.refused, g.refused) && maps.Equal(c.exchangeRefused, g.exchangeRefused()) &&
		c.known == st.Known && slices.Equal(c.stored, st.Contents)
}

// keep stores the plan ids and set made from in and the state now.
func (c *planCache) keep(g *Gear, in planInputs, ids, set []int32) {
	prices, items := g.listings()
	st := g.warehouse()
	*c = planCache{
		ok: true, planInputs: in,
		items: maps.Clone(g.d.World.Inventory.Items), skills: maps.Clone(g.d.World.Skills),
		prices: maps.Clone(prices), storeItems: slices.Clone(items),
		refused: maps.Clone(g.refused), exchangeRefused: maps.Clone(g.exchangeRefused()), ids: ids, set: set,
		stored: slices.Clone(st.Contents), known: st.Known,
	}
}

// gearPolicyKey is a GearPolicy's fields but Classes, which the build's class entry
// (class) stands for: it follows the class and the level, and a persona is compiled
// once.
type gearPolicyKey struct {
	equip, jewelry, buy, shadow, otherArmor            bool
	maxGrade, keepAdena, saveFrom, before, shadowRenew int32
	saveWorth, shotFactor, setBonus                    float64
}

func gearKeyOf(p *botclient.GearPolicy) gearPolicyKey {
	return gearPolicyKey{
		equip: p.Equip, jewelry: p.Jewelry, buy: p.Buy, shadow: p.Shadow, otherArmor: p.OtherArmor,
		maxGrade: p.MaxGrade, keepAdena: p.KeepAdena, saveFrom: p.SaveFrom, before: p.SaveBefore, shadowRenew: p.ShadowRenew,
		saveWorth: p.SaveWorth, shotFactor: p.ShotFactor, setBonus: p.SetBonus,
	}
}
