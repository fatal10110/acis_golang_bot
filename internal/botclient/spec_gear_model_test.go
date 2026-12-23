package botclient_test

// The gear's specs where the character model values the pieces
// (gear_model.go): the bot's class, level, role and skills decide which piece
// it wears, not the stat weights of the piece alone. The travel map of
// GearModelTravel has the class templates and the reference monster the model
// needs; the gear specs' own (GearSpecTravel) has none, so they score by
// StatWeights.

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const (
	gmChest int32 = 0x0400
	gmLegs  int32 = 0x0800
)

// gmPiece is model piece tmpl as object obj, worn when on; part is its body
// part mask.
func gmPiece(obj, tmpl, part int32, on bool) botclient.Item { return gearItem(obj, tmpl, part, on) }

// gmRobes are the robe top and bottom, worn.
func gmRobes() []botclient.Item {
	return []botclient.Item{
		gmPiece(301, botclient.GearModelRobeTop, gmChest, true),
		gmPiece(302, botclient.GearModelRobeBottom, gmLegs, true),
	}
}

// gmMastery are the skills of a mystic that may cast in light armor: the
// robes' Spellcraft and Light Armor Mastery.
func gmMastery() []botclient.KnownSkill {
	return []botclient.KnownSkill{
		{ID: botclient.GearModelSpellcraft, Level: 1, Passive: true},
		{ID: botclient.GearModelLightMast, Level: 1, Passive: true},
	}
}

// gmBot enters a bot of class and level, in role, that knows skills and
// wears and carries items, over the model's game data. The build's own class
// table applies (the persona has none).
func gmBot(t *testing.T, tm *botclient.TravelMap, class, level int32, role botclient.Role, skills []botclient.KnownSkill, items ...botclient.Item) *spec {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Gear.Classes = nil
	cfg.Persona.Role = role
	cfg.Travel = tm
	s := newSpec(t, cfg)
	self := me(class, level, 0)
	// The vitals the class template gives, which the model calibrates by:
	// it holds the stats UserInfo reports to its own.
	hp, mp := botclient.GearModelVitals(class, level)
	self.HP, self.MaxHP, self.MP, self.MaxMP, self.RunSpeed = hp, hp, mp, mp, 120
	s.enter(self, botclient.ItemList{Items: items}, botclient.SkillList{Skills: skills})
	return s
}

// Features: gear.
//
// TestSpecGearWearsTheLightPairItsBuildMayWear has an orc mystic in its
// Support role put on a carried light pair over its robes, both pieces, when
// the armor kinds its build may wear (gearRole, armorKinds, pairPlans) allow
// it: the mastery of light armor, and from level 7. It keeps its robes
// without the mastery, below level 7 and in its Damage role; a human mystic
// never leaves them. The pair is changed only as a pair. What the rows prove
// is that rule, not the model's scoring: they pass with the class templates
// off too (the sets' spec, TestSpecGearModelWearsTheSetThatPaysAMystic, is
// the one the model decides).
func TestSpecGearWearsTheLightPairItsBuildMayWear(t *testing.T) {
	robes := gmRobes()
	pair := []botclient.Item{
		gmPiece(311, botclient.GearModelLightTop, gmChest, false),
		gmPiece(312, botclient.GearModelLightBottom, gmLegs, false),
	}
	for _, tt := range []struct {
		name   string
		class  int32
		level  int32
		role   botclient.Role
		skills []botclient.KnownSkill
		wears  bool
	}{
		{"orc mystic support with the mastery", botclient.GearModelOrcMystic, 7, botclient.RoleSupport, gmMastery(), true},
		{"below level 7", botclient.GearModelOrcMystic, 6, botclient.RoleSupport, gmMastery(), false},
		{"without the mastery", botclient.GearModelOrcMystic, 7, botclient.RoleSupport, gmMastery()[:1], false},
		{"damage role", botclient.GearModelOrcMystic, 7, botclient.RoleDamage, gmMastery(), false},
		{"human mystic", botclient.ClassHumanMystic, 7, botclient.RoleSupport, gmMastery(), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := gmBot(t, botclient.GearModelTravel(), tt.class, tt.level, tt.role, tt.skills, append(slices.Clone(robes), pair...)...)
			if !tt.wears {
				s.gearQuiet(gearRule, time.Minute)
				return
			}
			s.gearWantUse(gearRule, gearWithin, pair[0].ObjectID)
			s.feed(gearWorn(pair[:1], robes[:1]))
			s.gearWantUse(gearRule, gearWithin, pair[1].ObjectID)
			s.feed(gearWorn(pair[1:], robes[1:]))
			s.gearQuiet(gearRule, time.Minute)
		})
	}
}

// Features: gear.
//
// TestSpecGearModelWearsTheSetThatPaysAMystic has a dark mystic with the
// robes on and two robe sets in its bag put on the set whose skill the model
// values, the one that adds INT to a nuke, and not the one that adds STR,
// though the pieces' stats are the same and the other's ids are the lower.
// Where the model cannot value its gear (no class template) the tie stands
// and the lower ids win, so it is the model that chooses.
func TestSpecGearModelWearsTheSetThatPaysAMystic(t *testing.T) {
	str := []botclient.Item{
		gmPiece(341, botclient.GearModelStrChest, gmChest, false),
		gmPiece(342, botclient.GearModelStrLegs, gmLegs, false),
	}
	intel := []botclient.Item{
		gmPiece(351, botclient.GearModelIntChest, gmChest, false),
		gmPiece(352, botclient.GearModelIntLegs, gmLegs, false),
	}
	nuke := []botclient.KnownSkill{
		{ID: botclient.GearModelSpellcraft, Level: 1, Passive: true},
		{ID: botclient.GearModelWindStrike, Level: 1},
	}
	for _, tt := range []struct {
		name  string
		model bool
		set   []botclient.Item
	}{
		{"the model values the skills", true, intel},
		{"no class template: the lower ids", false, str},
	} {
		t.Run(tt.name, func(t *testing.T) {
			robes := gmRobes()
			tm := botclient.GearModelTravel()
			if !tt.model {
				botclient.GearModelOff(tm)
			}
			s := gmBot(t, tm, botclient.GearModelDarkMystic, 20, botclient.RoleDamage, nuke, slices.Concat(robes, str, intel)...)
			s.gearWantUse(gearRule, gearWithin, tt.set[0].ObjectID)
			s.feed(gearWorn(tt.set[:1], robes[:1]))
			s.gearWantUse(gearRule, gearWithin, tt.set[1].ObjectID)
			s.feed(gearWorn(tt.set[1:], robes[1:]))
			s.gearQuiet(gearRule, time.Minute)
		})
	}
}

// The adena a source's price is bounded by the adena past: the gear tier's
// floor (GearPolicy.KeepAdena of the default persona) for the enchant scrolls,
// the supplies tier's, the reserve (ShopPolicy.KeepAdena; no Scroll of Escape
// is on sale), for the arrows.
const (
	gmLedgerFloor   int64 = 10000
	gmLedgerReserve int64 = 1000
)

// gmLedger is the ledger item id of the board cfg.Market holds, after the
// ledger is built at the spec's now.
func (s *spec) gmLedger(reg *botclient.StoreRegistry, id int32) (botclient.LedgerItem, bool) {
	s.t.Helper()
	botclient.BuildLedger(reg, s.now)
	return reg.Ledger().Item(id)
}

// gmSource is a bot of class and level 10 with Expertise 1 wearing and
// carrying items that lets the ledger count what it lacks: a market board
// over game data tm, built after its sources are set, and adena to pay.
func gmSource(t *testing.T, tm *botclient.TravelMap, class int32, adena int64, items ...botclient.Item) (*spec, *botclient.StoreRegistry) {
	t.Helper()
	cfg := gearConfig()
	if int64(cfg.Persona.Gear.KeepAdena) != gmLedgerFloor || int64(cfg.Persona.Shop.KeepAdena) != gmLedgerReserve {
		t.Fatalf("the default persona's gear floor and reserve are %d and %d, the specs' bounds are made of %d and %d",
			cfg.Persona.Gear.KeepAdena, cfg.Persona.Shop.KeepAdena, gmLedgerFloor, gmLedgerReserve)
	}
	cfg.Travel = tm
	cfg.Market = botclient.NewStoreRegistry([]botclient.Point{{}}, tm, 5, 150)
	items = append(items, botclient.Item{ObjectID: 0x30000001, TemplateID: 57, Count: int32(adena)})
	return gearBot(t, cfg, class, 1, items...), cfg.Market
}

// gmWantLedger fails the spec unless the ledger lists item id as units of
// demand from source (units 0: not listed), outstanding and hunted at price
// a unit: the price the bot's source piece publishes.
func (s *spec) gmWantLedger(reg *botclient.StoreRegistry, id int32, units int64, source botclient.LedgerSource, price int64) {
	s.t.Helper()
	it, ok := s.gmLedger(reg, id)
	if ok != (units > 0) || ok && (it.Units != units || it.Outstanding != units || it.Source != source || it.Hunt != price) {
		s.t.Fatalf("ledger item %d = %+v, %v; want %d units from source %v hunted at %d", id, it, ok, units, source, price)
	}
}

// Features: gear, demand.
//
// TestSpecGearLedgerPublishesTheScrollsItLacks has a bot wearing a D weapon
// or D full armor publish the plain enchant scrolls it lacks to the safe
// level, +3 (+4 for the full armor), less the ones it carries (plain or
// blessed), as demand the ledger counts, hunted at the scroll's reference
// price but for the adena past the gear floor, shared by the units; the
// ledger lists no scroll a spawned NPC sells, and none the piece needs no
// more of.
func TestSpecGearLedgerPublishesTheScrollsItLacks(t *testing.T) {
	worn := func(obj, tmpl, part int32, enchant uint16) botclient.Item {
		it := gearItem(obj, tmpl, part, true)
		it.Enchant = enchant
		return it
	}
	sword := func(enchant uint16) botclient.Item { return worn(201, botclient.GearLedgerSwordD, gearRHand, enchant) }
	mail := func(enchant uint16) botclient.Item {
		return worn(203, botclient.GearLedgerMailD, gearFullArmor, enchant)
	}
	scrolls := func(obj, tmpl, n int32) botclient.Item {
		return botclient.Item{ObjectID: obj, TemplateID: tmpl, Count: n, SubCategory: 5}
	}
	const rich = 1_000_000
	for _, tt := range []struct {
		name   string
		items  []botclient.Item
		src    botclient.GearLedgerSources
		adena  int64
		scroll int32
		units  int64 // 0: not listed
		price  int64 // what the scroll is hunted at
	}{
		{"+0, no scroll", []botclient.Item{sword(0)}, botclient.GearLedgerSources{}, rich, botclient.GearLedgerScrollW, 3, 50000},
		{"+1, a plain scroll carried", []botclient.Item{sword(1), scrolls(210, botclient.GearLedgerScrollW, 1)}, botclient.GearLedgerSources{}, rich, botclient.GearLedgerScrollW, 1, 50000},
		{"+2, a blessed scroll carried", []botclient.Item{sword(2), scrolls(210, botclient.GearLedgerBlessedW, 1)}, botclient.GearLedgerSources{}, rich, botclient.GearLedgerScrollW, 0, 0},
		{"+3, the safe level", []botclient.Item{sword(3)}, botclient.GearLedgerSources{}, rich, botclient.GearLedgerScrollW, 0, 0},
		{"+0, the scroll NPC-sold", []botclient.Item{sword(0)}, botclient.GearLedgerSources{WeaponScrollSold: true}, rich, botclient.GearLedgerScrollW, 0, 0},
		// The price is what the adena past the floor pays a unit of the 3.
		{"+0, adena for 7000 a scroll", []botclient.Item{sword(0)}, botclient.GearLedgerSources{}, gmLedgerFloor + 3*7000, botclient.GearLedgerScrollW, 3, 7000},
		{"+0, adena past 7000 a scroll", []botclient.Item{sword(0)}, botclient.GearLedgerSources{}, gmLedgerFloor + 3*7000 + 2, botclient.GearLedgerScrollW, 3, 7000},
		{"+0, no adena past the floor", []botclient.Item{sword(0)}, botclient.GearLedgerSources{}, gmLedgerFloor, botclient.GearLedgerScrollW, 3, 0},
		// A full armor's safe level is one higher: +0 lacks 4, +4 none.
		{"a full armor +0, the armor scroll dropped", []botclient.Item{mail(0)}, botclient.GearLedgerSources{ArmorScrollDropped: true}, rich, botclient.GearLedgerScrollA, 4, 6000},
		{"a full armor +1, a scroll carried", []botclient.Item{mail(1), scrolls(211, botclient.GearLedgerScrollA, 1)}, botclient.GearLedgerSources{ArmorScrollDropped: true}, rich, botclient.GearLedgerScrollA, 2, 6000},
		{"a full armor +3", []botclient.Item{mail(3)}, botclient.GearLedgerSources{ArmorScrollDropped: true}, rich, botclient.GearLedgerScrollA, 1, 6000},
		{"a full armor +4, the safe level", []botclient.Item{mail(4)}, botclient.GearLedgerSources{ArmorScrollDropped: true}, rich, botclient.GearLedgerScrollA, 0, 0},
		{"a full armor +0, the armor scroll NPC-sold", []botclient.Item{mail(0)}, botclient.GearLedgerSources{}, rich, botclient.GearLedgerScrollA, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, reg := gmSource(t, botclient.GearLedgerTravel(tt.src), gearClassFighter, tt.adena, tt.items...)
			s.played(5 * time.Minute)
			s.gmWantLedger(reg, tt.scroll, tt.units, botclient.SourceDropped, tt.price)
		})
	}
}

// Features: gear, demand.
//
// TestSpecGearLedgerPublishesTheArrowsItLacks has a bot wearing a D bow
// publish the arrows it would buy as demand the ledger counts, when a craft
// or a drop makes them, hunted at the arrow's reference price but for the
// adena past the reserve (the supplies tier's floor), shared by the units; the ledger lists no arrow
// a spawned NPC sells, whatever else makes it, and none the bot carries
// enough of.
func TestSpecGearLedgerPublishesTheArrowsItLacks(t *testing.T) {
	bow := gearItem(202, botclient.GearLedgerBow, gearBothHands, true)
	arrows := func(n int32) botclient.Item {
		return botclient.Item{ObjectID: 220, TemplateID: botclient.GearLedgerBoneArrow, Count: n, SubCategory: 5}
	}
	const rich = 1_000_000
	for _, tt := range []struct {
		name   string
		items  []botclient.Item
		src    botclient.GearLedgerSources
		adena  int64
		units  int64 // 0: not listed
		source botclient.LedgerSource
		price  int64
	}{
		{"crafted", []botclient.Item{bow}, botclient.GearLedgerSources{ArrowsCrafted: true}, rich, 1000, botclient.SourceCrafted, 3},
		{"dropped, a few carried", []botclient.Item{bow, arrows(150)}, botclient.GearLedgerSources{ArrowsDropped: true}, rich, 850, botclient.SourceDropped, 3},
		{"dropped, adena for 2 an arrow", []botclient.Item{bow, arrows(150)}, botclient.GearLedgerSources{ArrowsDropped: true}, gmLedgerReserve + 850*2, 850, botclient.SourceDropped, 2},
		{"dropped, an adena short of 2 an arrow", []botclient.Item{bow, arrows(150)}, botclient.GearLedgerSources{ArrowsDropped: true}, gmLedgerReserve + 850*2 - 1, 850, botclient.SourceDropped, 1},
		{"dropped, enough carried", []botclient.Item{bow, arrows(200)}, botclient.GearLedgerSources{ArrowsDropped: true}, rich, 0, 0, 0},
		{"NPC-sold, also crafted and dropped", []botclient.Item{bow}, botclient.GearLedgerSources{ArrowsSold: true, ArrowsCrafted: true, ArrowsDropped: true}, rich, 0, 0, 0},
		{"no source", []botclient.Item{bow}, botclient.GearLedgerSources{}, rich, 0, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, reg := gmSource(t, botclient.GearLedgerTravel(tt.src), gearClassHawkeye, tt.adena, tt.items...)
			s.played(5 * time.Minute)
			s.gmWantLedger(reg, botclient.GearLedgerBoneArrow, tt.units, tt.source, tt.price)
			if _, ok := s.gmLedger(reg, gearWoodenArrow); ok {
				t.Fatal("ledger lists the NPC-sold wooden arrows")
			}
		})
	}
}
