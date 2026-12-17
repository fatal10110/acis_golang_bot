package view

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// SkillAt is skill's datapack entry at level; ok is false with no travel map
// or no such entry. It replaces Brain.skillAt.
func SkillAt(m *botclient.TravelMap, skill, level int32) (datapack.Skill, bool) {
	if m == nil {
		return datapack.Skill{}, false
	}
	s, ok := m.Skills()[datapack.SkillRef{ID: skill, Level: level}]
	return s, ok
}

// SkillData is skill's datapack entry at the level the bot knows it; ok is
// false with no travel map or a skill it does not hold. It replaces
// Brain.skillData.
func SkillData(w *botclient.World, m *botclient.TravelMap, skill int32) (datapack.Skill, bool) {
	return SkillAt(m, skill, w.Skills[skill].Level)
}

// MonsterOnly reports whether skill does nothing to a player: an AGGDAMAGE
// without a TargetMe effect (51 Lure), whose aggression the server notifies
// only an attackable (handler/skill/disablers.go disableAggDamage); 28
// Aggression and 18 Aura of Hate land TargetMe on a player too. A skill the
// bot has no datapack entry for is not. It replaces Brain.monsterOnly.
func MonsterOnly(w *botclient.World, m *botclient.TravelMap, skill int32) bool {
	s, ok := SkillData(w, m, skill)
	return ok && s.Type == "AGGDAMAGE" && !slices.ContainsFunc(s.Effects, func(e datapack.Effect) bool { return e.Name == "TargetMe" })
}

// IsShadow reports whether template id is a shadow item. It replaces
// Brain.isShadow.
func IsShadow(m *botclient.TravelMap, id int32) bool {
	return m != nil && m.Shadows()[id]
}

// MerchantPays is what a merchant pays for one item template t: half its
// reference price (the server's sell price). It replaces Brain.merchantPays.
func MerchantPays(m *botclient.TravelMap, t int32) int64 {
	return int64(m.Prices()[t]) / 2
}

// BuyListable reports whether the buy store may list template t: tradable
// with a reference price (the travel map's prices hold only those,
// datapack.Datapack.Prices; the manage list's candidates also show sellable
// untradable items, which the server refuses, privatestore/lists.go
// FillBuy), and sold by no merchant with a fixed spawn (SpawnedSold; Gemstone
// C: the shop errand buys those, as its chain tier does, chainLacks). A
// buylist of no spawned merchant (the Ivory Tower's Sales Cat lists every
// basic material) sells the bot nothing. It replaces Brain.buyListable.
func BuyListable(m *botclient.TravelMap, t int32) bool {
	return m.Prices()[t] > 0 && !m.SpawnedSold()[t]
}

// BuyPrice is the buy store's unit price of template t at markup percent of
// its reference price (docs/crafter-market.md section 4): at least 1, at most
// the largest int32. It replaces Brain.buyPrice.
func BuyPrice(m *botclient.TravelMap, t int32, markup int) int32 {
	p := int64(m.Prices()[t]) * int64(markup) / 100
	return int32(min(max(p, 1), math.MaxInt32))
}

// BowEquipped reports whether the bot wields a bow: a weapon it shoots arrows
// from. It replaces Brain.bowEquipped.
func BowEquipped(w *botclient.World, m *botclient.TravelMap) bool {
	if m == nil {
		return false
	}
	arrows := m.Arrows()
	for _, it := range w.Inventory.Items {
		if _, bow := arrows[it.TemplateID]; bow && it.Equipped {
			return true
		}
	}
	return false
}

// BowWaits reports whether carried item it is a bow the bot carries no
// arrows of its grade for: the server would refuse its every attack
// (NotEnoughArrows, attack/controller.go CheckAndEquipArrows), so the gear
// errand keeps what the bot wields until the shop errand has bought them
// (arrowWants), with the bow or after it. It replaces Brain.bowWaits.
func BowWaits(w *botclient.World, m *botclient.TravelMap, it botclient.Item) bool {
	a, ok := m.Arrows()[it.TemplateID]
	return ok && Carried(w, a) == 0
}

// UnarmedBow reports whether gear id is a bow the bot carries none of the
// arrows of and the shop errand never buys them for (Shop.ArrowsMin or
// ArrowsMax 0): BowWaits would keep it off for good, so the gear errand does
// not buy it. It replaces Brain.unarmedBow, with Brain.arrowRow's bool read in
// place (arrowBuys).
func UnarmedBow(w *botclient.World, p *botclient.Persona, m *botclient.TravelMap, id int32) bool {
	if m == nil {
		return false
	}
	a, ok := m.Arrows()[id]
	return ok && Carried(w, a) == 0 && !arrowBuys(w, p, a)
}

// arrowBuys reports whether the shop errand buys arrows id: up to
// Shop.ArrowsMax once fewer than ArrowsMin are carried, never for id 0. It is
// the bool of Brain.arrowRow, whose row nothing here reads.
func arrowBuys(w *botclient.World, p *botclient.Persona, id int32) bool {
	have := Carried(w, id)
	return id != 0 && have < p.Shop.ArrowsMin && p.Shop.ArrowsMax > have
}

// SoldNear reports whether a merchant the shop errand can visit sells item
// (startShop): one in sight, or one spawned within Shop.Reach of where the bot
// stands or heads. It replaces Brain.soldNear.
func SoldNear(w *botclient.World, p *botclient.Persona, m *botclient.TravelMap, item int32) bool {
	for _, o := range w.Objects {
		if o.Kind == botclient.KindNPC && !o.Dead && m.NpcSells(o.NPCID, item) {
			return true
		}
	}
	return SoldWithin(p, m, item, w.Self.Move().To())
}

// SoldWithin reports whether a merchant spawned within Shop.Reach of from
// sells item. It replaces Brain.soldWithin.
func SoldWithin(p *botclient.Persona, m *botclient.TravelMap, item int32, from botclient.Point) bool {
	reach := int64(p.Shop.Reach) * int64(p.Shop.Reach)
	spawns := m.Spawns()
	for npcID := range m.Shops() {
		if slices.ContainsFunc(spawns[npcID], func(at botclient.Point) bool { return dist2(from, at) <= reach }) && m.NpcSells(npcID, item) {
			return true
		}
	}
	return false
}

// SupplyPotion is the HP potion the bot carries for a trip: the best of
// Potions a merchant the shop errand can visit sells (SoldNear), else the
// best one a spawned merchant sells; 0 for none. A newbie village grocer
// sells only the Lesser Healing Potion while town merchants sell the Healing
// Potion too. It replaces Brain.supplyPotion.
func SupplyPotion(w *botclient.World, p *botclient.Persona, m *botclient.TravelMap) int32 {
	if m == nil {
		return 0
	}
	for _, id := range p.Potions {
		if SoldNear(w, p, m, id) {
			return id
		}
	}
	for _, id := range p.Potions {
		if m.SpawnedSold()[id] {
			return id
		}
	}
	return 0
}

// The cures and stones a PvP bot keeps, and the level from which its supply
// list carries the greater cures, as botclient's.
const (
	itemCPPotion          int32 = 5591
	itemGreaterCPPotion   int32 = 5592
	itemAntidote          int32 = 1831
	itemGreaterAntidote   int32 = 1832
	itemBandage           int32 = 1833
	itemEmergencyDressing int32 = 1834
	itemBlueSealStone     int32 = 6360
	itemGreenSealStone    int32 = 6361
	itemRedSealStone      int32 = 6362
	cureGreaterLevel            = 20
)

// SupplyCures are the cures the supply list carries (PvPPolicy.CureStock):
// none at 0; else Antidotes and Bandages, and from cureGreaterLevel the
// Greater Antidotes and Emergency Dressings a merchant the shop errand can
// visit sells (SoldNear). It replaces Brain.supplyCures.
func SupplyCures(w *botclient.World, p *botclient.Persona, m *botclient.TravelMap) []int32 {
	if p.PvP.CureStock <= 0 {
		return nil
	}
	out := []int32{itemAntidote, itemBandage}
	if w.Self.Level >= cureGreaterLevel && m != nil {
		for _, id := range []int32{itemGreaterAntidote, itemEmergencyDressing} {
			if SoldNear(w, p, m, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// KeepsPvPItem reports whether the bot keeps template id for its PvP fights
// (D37): every cure while PvPPolicy.CureStock is above 0, the CP potions with
// PvPPolicy.KeepCPPotions, and the seal stones in Seven Signs member mode
// (D43): never sold, deposited or traded, and never contributed. It replaces
// Brain.keepsPvPItem.
func KeepsPvPItem(w *botclient.World, p *botclient.Persona, id int32) bool {
	switch id {
	case itemAntidote, itemGreaterAntidote, itemBandage, itemEmergencyDressing:
		return p.PvP.CureStock > 0
	case itemCPPotion, itemGreaterCPPotion:
		return p.PvP.KeepCPPotions
	case itemBlueSealStone, itemGreenSealStone, itemRedSealStone:
		return SignsMode(w, p)
	}
	return false
}

// kindDual is the dual swords' weapon type, as botclient's.
const kindDual = "DUAL"

// GearClass is the build's gear table entry; the zero GearClass when the table
// has none for the bot's class. It replaces Brain.gearClass: the build is a
// fact (facts.Build).
func GearClass(b facts.Build) botclient.GearClass { return b.Kit.Gear }

// DualsOn reports whether the gear plan ranks list 1001's dual swords: with
// GearPolicy.Buy and Equip, for a class wielding duals (gc, GearClass of the
// build). It replaces Brain.dualsOn.
func DualsOn(p *botclient.Persona, m *botclient.TravelMap, gc botclient.GearClass) bool {
	g := &p.Gear
	return g.Buy && g.Equip && m != nil && len(m.DualGear()) > 0 && slices.Contains(gc.Weapons, kindDual)
}

// Workshops reports whether the brain plays the workshop: its persona has the
// feature and town spells, and the travel map is there. It replaces
// Brain.workshops.
func Workshops(p *botclient.Persona, m *botclient.TravelMap) bool {
	return p.Has(botclient.FeatureWorkshop) && p.Workshop.TownMax > 0 && m != nil
}

// HuntLeads reports whether hunt, claimHunt's values, ranks a leader's spots
// ahead of the party's exp an hour: a workshop's party farms its crafting loot
// (#1008), so a workshop leader of a wide band ranks by its hunt targets
// wherever one of its spots has a value. It replaces Brain.huntLeads.
func HuntLeads(p *botclient.Persona, m *botclient.TravelMap, hunt map[int]float64) bool {
	return Workshops(p, m) && len(hunt) > 0
}

// Crafting reports whether the brain plays the crafter's cycle: its persona
// has the feature and a cycle, and there is a craft board and the recipes. It
// replaces Brain.crafting.
func Crafting(p *botclient.Persona, cfg *botclient.BrainConfig) bool {
	return p.Has(botclient.FeatureCrafting) && p.Crafter.CheckEvery > 0 && cfg.CraftBoard != nil && cfg.Travel != nil && cfg.Travel.Recipes() != nil
}

// MemberActive reports whether the clan member option plays: the persona has
// the feature and sets it, the bot is in a clan with a crafter on the board,
// and the travel map has the recipes. It replaces Brain.memberActive.
func MemberActive(w *botclient.World, p *botclient.Persona, cfg *botclient.BrainConfig) bool {
	board, m, clan := cfg.CraftBoard, cfg.Travel, w.Clan.ID
	return p.Has(botclient.FeatureClanMember) && p.ClanMember && board != nil && m != nil && m.Recipes() != nil && clan != 0 && len(board.Crafters(clan)) > 0
}

// MemberShotGrades are the shot grades the crafters of the bot's clan can make
// now (CrafterEntry.ShotGrades), none unless the option is active. It replaces
// Brain.memberShotGrades.
func MemberShotGrades(w *botclient.World, p *botclient.Persona, cfg *botclient.BrainConfig) []int {
	if !MemberActive(w, p, cfg) {
		return nil
	}
	var out []int
	for _, e := range cfg.CraftBoard.Crafters(w.Clan.ID) {
		for _, g := range e.ShotGrades {
			if !slices.Contains(out, g) {
				out = append(out, g)
			}
		}
	}
	return out
}

// ItemSaleOn reports whether the bot sells what it holds to the board's buyers
// by a customer sale: a market board and a travel map, the bot neither a
// workshop (it uses what it finds) nor a clan member whose clan crafters keep
// its loot (memberHold). It replaces Brain.itemSaleOn.
func ItemSaleOn(w *botclient.World, p *botclient.Persona, cfg *botclient.BrainConfig) bool {
	return cfg.Market != nil && cfg.Travel != nil && !Workshops(p, cfg.Travel) && !MemberActive(w, p, cfg)
}

// ScrollSaleOn reports whether the bot sells its graded recipe scrolls to
// workshops: the option on, a travel map with the recipes, and the bot neither
// a workshop (it registers its scrolls, spareScroll) nor a clan member whose
// clan crafters keep every scroll (memberHold). It replaces
// Brain.scrollSaleOn.
func ScrollSaleOn(w *botclient.World, p *botclient.Persona, cfg *botclient.BrainConfig) bool {
	m := cfg.Travel
	return p.Project.SellScrolls && m != nil && m.Recipes() != nil && !Workshops(p, m) && !MemberActive(w, p, cfg)
}

// ProjectsOn reports whether the option plays: the persona has the feature and
// sets it, and the travel map has the recipes. It replaces Brain.projectsOn.
func ProjectsOn(p *botclient.Persona, cfg *botclient.BrainConfig) bool {
	return p.Has(botclient.FeatureRecipeProject) && p.Project.Enabled && cfg.Projects() != nil && cfg.Travel != nil && cfg.Travel.Recipes() != nil
}

// Rotates reports whether the bot rotates between town and farming spells
// (townRota): a persona that hops between towns (the feature, and a hop span
// in its policy) and has town spells, and a brain with a spot registry. A
// workshop rotates on its own (workshopCycle). It replaces Brain.rotates, with
// Brain.hops read in place.
func Rotates(p *botclient.Persona, cfg *botclient.BrainConfig) bool {
	hops := p.Has(botclient.FeatureTownHops) && p.Town.HopMax > 0
	return hops && p.Town.StayMax > 0 && cfg.Spots != nil && !Workshops(p, cfg.Travel)
}

// SummonAffords reports whether the bot carries the crystals of a cast of
// summon skill level sk plus one upkeep step (docs/servitors.md section 4, the
// D49 reagent gate): the cast's alone would summon a servitor the first
// checkpoint sends away. It replaces Brain.summonAffords.
func SummonAffords(w *botclient.World, sk datapack.Skill) bool {
	need := make(map[int32]int32, 2)
	if sk.ItemConsumeID > 0 && sk.ItemConsumeCount > 0 {
		need[sk.ItemConsumeID] += sk.ItemConsumeCount
	}
	// The upkeep of one checkpoint: no item, no count or no checkpoint pays
	// none (summon/lifetime.go InitialNextConsumeTime; live_lifecycle.go
	// TickServitor pays only above 0), as botclient's upkeepCost.
	if sk.ItemConsumeIDOT > 0 && sk.ItemConsumeCountOT > 0 && sk.ItemConsumeSteps > 0 {
		need[sk.ItemConsumeIDOT] += sk.ItemConsumeCountOT
	}
	for item, n := range need {
		if Carried(w, item) < n {
			return false
		}
	}
	return true
}

// expPenaltyMax is the XP penalty from which the bot never summons, as
// botclient's.
const expPenaltyMax = 0.5

// SummonFrom is the first summon of list the bot can cast now: one it knows,
// of a SUMMON skill of an XP penalty under expPenaltyMax, whose crystals it
// carries for the cast plus one upkeep step (SummonAffords). The zero value
// for none or without a travel map. It replaces Brain.summonFrom.
func SummonFrom(w *botclient.World, m *botclient.TravelMap, list []int32) datapack.SkillRef {
	if m == nil {
		return datapack.SkillRef{}
	}
	skills := m.Skills()
	for _, id := range list {
		k, ok := w.Skills[id]
		if !ok {
			continue
		}
		ref := datapack.SkillRef{ID: id, Level: k.Level}
		sk, ok := skills[ref]
		if !ok || sk.Type != "SUMMON" || sk.ExpPenalty >= expPenaltyMax || !SummonAffords(w, sk) {
			continue
		}
		return ref
	}
	return datapack.SkillRef{}
}

// rebuffBefore is how much of a buff of skill must be left before it is
// recast: SongRebuffBefore for a song or dance (at the level the bot knows),
// RebuffBefore for any other. Without a travel map every skill is the latter.
// It is Brain.rebuffBefore, which no feature owns.
func rebuffBefore(w *botclient.World, p *botclient.Persona, m *botclient.TravelMap, skill int32) time.Duration {
	if m != nil && m.Skills()[datapack.SkillRef{ID: skill, Level: w.Skills[skill].Level}].Dance {
		return p.SongRebuffBefore
	}
	return p.RebuffBefore
}

// BuffDue reports whether the buff skill may go out on a patient at now under
// the stack rule (docs/strategy.md, Design section 4): only while the patient
// holds no effect of the skill's stack type at an equal or higher stack order,
// except the skill's own effect at its order with under RebuffBefore left (a
// song or dance: SongRebuffBefore), which it renews. A weaker effect of the
// type is upgraded, as the server replaces it. A skill without a known stack
// type (no travel map, no stacking effect) is due while its own effect is
// missing or ends within that margin. buffs and levels are the patient's
// effects and their levels (the kernel's effectsOf: the bot's own or a party
// member's). It replaces Brain.buffDue.
func BuffDue(w *botclient.World, p *botclient.Persona, m *botclient.TravelMap, buffs botclient.Buffs, levels map[int32]int32, skill int32, now time.Time) bool {
	return BuffDueWithin(w, m, buffs, levels, skill, rebuffBefore(w, p, m, skill), now)
}

// BuffDueWithin is BuffDue with before in place of RebuffBefore: with none,
// whether the buff is missing (Status.BuffsMissing). It replaces
// Brain.buffDueWithin.
func BuffDueWithin(w *botclient.World, m *botclient.TravelMap, buffs botclient.Buffs, levels map[int32]int32, skill int32, before time.Duration, now time.Time) bool {
	mine, ok := m.SkillStackOf(skill, w.Skills[skill].Level)
	if !ok {
		return buffs.Due(skill, before, now)
	}
	for e := range buffs {
		st, ok := m.SkillStackOf(e, levels[e])
		switch {
		case !ok || st.Kind() != mine.Kind() || st.Order() < mine.Order():
			continue
		case st.Order() > mine.Order(), e != skill, !buffs.Due(skill, before, now):
			return false
		}
	}
	return true
}

// warehouseMaxRows is how many rows of one warehouse withdrawal the server
// takes, as botclient's.
const warehouseMaxRows = 80

// WithdrawRows are the stored rows that withdraw want, in object order, and
// whether they keep the bot out of the half-speed band within
// warehouseMaxRows rows; prefix cuts them at the first row that would not,
// instead. It replaces Brain.withdrawRows.
func WithdrawRows(w *botclient.World, m *botclient.TravelMap, stored []botclient.WarehouseRow, want map[int32]int64, prefix bool) ([]botclient.WarehouseRow, bool) {
	self, weights := &w.Self, m.Weights()
	load, left := int64(self.Load), maps.Clone(want)
	var rows []botclient.WarehouseRow
	for _, r := range stored {
		n := min(int64(r.Count), left[r.TemplateID])
		if n <= 0 {
			continue
		}
		add := int64(weights[r.TemplateID]) * n
		if len(rows) == warehouseMaxRows || self.MaxLoad > 0 && weightBand(int32(min(load+add, 1<<31-1)), self.MaxLoad) >= slowBand {
			if prefix {
				return rows, false
			}
			return nil, false
		}
		load, left[r.TemplateID] = load+add, left[r.TemplateID]-n
		rows = append(rows, botclient.WarehouseRow{TemplateID: r.TemplateID, Count: int32(n), Object: r.Object})
	}
	return rows, true
}
