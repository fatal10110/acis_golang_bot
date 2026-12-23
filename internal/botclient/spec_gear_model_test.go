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
// TestSpecGearModelWearsThePairTheModelPrefers has an orc mystic in its
// Support role put on a carried light pair over its robes, both pieces, when
// the armor kinds its build may wear (gearRole, armorKinds, pairPlans) allow
// it: the mastery of light armor, and from level 7. It keeps its robes
// without the mastery, below level 7 and in its Damage role; a human mystic
// never leaves them.
func TestSpecGearModelWearsThePairTheModelPrefers(t *testing.T) {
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

// gmLedger is the ledger item id of the board cfg.Market holds, after the
// ledger is built at the spec's now.
func (s *spec) gmLedger(reg *botclient.StoreRegistry, id int32) (botclient.LedgerItem, bool) {
	s.t.Helper()
	botclient.BuildLedger(reg, s.now)
	return reg.Ledger().Item(id)
}

// gmSource is a bot of class and level 10 with Expertise 1 wearing and
// carrying items that lets the ledger count what it lacks: a market board
// over game data tm, built after its sources are set, and the adena to pay.
func gmSource(t *testing.T, tm *botclient.TravelMap, class int32, items ...botclient.Item) (*spec, *botclient.StoreRegistry) {
	t.Helper()
	cfg := gearConfig()
	cfg.Travel = tm
	cfg.Market = botclient.NewStoreRegistry([]botclient.Point{{}}, tm, 5, 150)
	items = append(items, botclient.Item{ObjectID: 0x30000001, TemplateID: 57, Count: 1_000_000})
	return gearBot(t, cfg, class, 1, items...), cfg.Market
}

// Features: gear, demand.
//
// TestSpecGearLedgerPublishesTheScrollsItLacks has a bot wearing a D weapon
// publish the plain enchant scrolls it lacks to the safe level +3, less the
// ones it carries (plain or blessed), as demand the ledger counts, when the
// scroll comes from a drop; the ledger lists no scroll a spawned NPC sells,
// and none the weapon needs no more of.
func TestSpecGearLedgerPublishesTheScrollsItLacks(t *testing.T) {
	sword := func(enchant uint16) botclient.Item {
		it := gearItem(201, botclient.GearLedgerSwordD, gearRHand, true)
		it.Enchant = enchant
		return it
	}
	scrolls := func(obj, tmpl, n int32) botclient.Item {
		return botclient.Item{ObjectID: obj, TemplateID: tmpl, Count: n, SubCategory: 5}
	}
	for _, tt := range []struct {
		name  string
		items []botclient.Item
		sold  bool
		units int64 // 0: not listed
	}{
		{"+0, no scroll", []botclient.Item{sword(0)}, false, 3},
		{"+1, a plain scroll carried", []botclient.Item{sword(1), scrolls(210, botclient.GearLedgerScrollW, 1)}, false, 1},
		{"+2, a blessed scroll carried", []botclient.Item{sword(2), scrolls(210, botclient.GearLedgerBlessedW, 1)}, false, 0},
		{"+3, the safe level", []botclient.Item{sword(3)}, false, 0},
		{"+0, the scroll NPC-sold", []botclient.Item{sword(0)}, true, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tm := botclient.GearLedgerTravel(botclient.GearLedgerSources{WeaponScrollSold: tt.sold})
			s, reg := gmSource(t, tm, gearClassFighter, tt.items...)
			s.played(5 * time.Minute)
			it, ok := s.gmLedger(reg, botclient.GearLedgerScrollW)
			if ok != (tt.units > 0) || ok && (it.Units != tt.units || it.Outstanding != tt.units || it.Source != botclient.SourceDropped) {
				t.Fatalf("ledger scroll %+v, %v; want %d units dropped", it, ok, tt.units)
			}
		})
	}
}

// Features: gear, demand.
//
// TestSpecGearLedgerPublishesTheArrowsItLacks has a bot wearing a D bow
// publish the arrows it would buy as demand the ledger counts, when a craft
// or a drop makes them; the ledger lists no arrow a spawned NPC sells,
// whatever else makes it, and none the bot carries enough of.
func TestSpecGearLedgerPublishesTheArrowsItLacks(t *testing.T) {
	bow := gearItem(202, botclient.GearLedgerBow, gearBothHands, true)
	arrows := func(n int32) botclient.Item {
		return botclient.Item{ObjectID: 220, TemplateID: botclient.GearLedgerBoneArrow, Count: n, SubCategory: 5}
	}
	for _, tt := range []struct {
		name   string
		items  []botclient.Item
		src    botclient.GearLedgerSources
		units  int64 // 0: not listed
		source botclient.LedgerSource
	}{
		{"crafted", []botclient.Item{bow}, botclient.GearLedgerSources{ArrowsCrafted: true}, 1000, botclient.SourceCrafted},
		{"dropped, a few carried", []botclient.Item{bow, arrows(150)}, botclient.GearLedgerSources{ArrowsDropped: true}, 850, botclient.SourceDropped},
		{"dropped, enough carried", []botclient.Item{bow, arrows(200)}, botclient.GearLedgerSources{ArrowsDropped: true}, 0, 0},
		{"NPC-sold, also crafted and dropped", []botclient.Item{bow}, botclient.GearLedgerSources{ArrowsSold: true, ArrowsCrafted: true, ArrowsDropped: true}, 0, 0},
		{"no source", []botclient.Item{bow}, botclient.GearLedgerSources{}, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, reg := gmSource(t, botclient.GearLedgerTravel(tt.src), gearClassHawkeye, tt.items...)
			s.played(5 * time.Minute)
			it, ok := s.gmLedger(reg, botclient.GearLedgerBoneArrow)
			if ok != (tt.units > 0) || ok && (it.Units != tt.units || it.Outstanding != tt.units || it.Source != tt.source) {
				t.Fatalf("ledger bone arrows %+v, %v; want %d units from source %v", it, ok, tt.units, tt.source)
			}
			if _, ok := s.gmLedger(reg, gearWoodenArrow); ok {
				t.Fatal("ledger lists the NPC-sold wooden arrows")
			}
		})
	}
}
