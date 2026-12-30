package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() {
	registerSpecs(TestSpecWorkshopCrystallizeKeptFallback)
	registerSpecs(TestSpecStoreProductsKeptFallback)
	registerSpecs(TestSpecHunterOverweightKeptFallback)
}

// The two copies a bot wearing a shadow sword carries of the weapon gear falls
// back to at its expiry. The one of the lower object id is kept.
const (
	keptCopy  int32 = 400
	spareCopy int32 = 401
)

// weaponCopy is a carried copy of template under object id, in worn's slot.
func weaponCopy(id, template int32, worn botclient.Item) botclient.Item {
	return botclient.Item{ObjectID: id, TemplateID: template, Count: 1, BodySlot: worn.BodySlot}
}

// keptSkills is the skill list of skills and the C grade's Expertise, which the
// sword gear falls back to asks.
func keptSkills(skills ...botclient.KnownSkill) botclient.SkillList {
	return botclient.SkillList{Skills: append(skills, msExpertise(2).Skills...)}
}

// Features: workshop, gear.
//
// A workshop wearing a shadow sword carries two copies of a sword whose
// crystals are worth more than it. Its craft step crystallizes the spare and
// never the one it falls back to at the shadow's expiry (#1699). The present
// brain crystallizes both.
func TestSpecWorkshopCrystallizeKeptFallback(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the keep of the fallback weapon from crystallizing is the new brain's only")
	}
	cfg := workshopConfig(nil)
	cfg.Travel = botclient.KeptWeaponCrystalTravel()
	worn := botclient.ShadowWorn(1000)
	kept, spare := weaponCopy(keptCopy, botclient.ShadowCSword, worn), weaponCopy(spareCopy, botclient.ShadowCSword, worn)
	s := workshopEnter(t, cfg, workshopBook(), []botclient.Item{worn, kept, spare}, keptSkills(
		botclient.KnownSkill{ID: botclient.CreateItemSkill, Level: 1}, botclient.KnownSkill{ID: botclient.CraftCrystallizeSkill, Level: 1}))
	s.craftRaw(workshopRule, workshopTown, botwire.EncodeRequestCrystallizeItem(spare.ObjectID, 1))
	crystals := botclient.Item{ObjectID: 600, TemplateID: botclient.CraftCrystals, Count: botclient.CraftCrystalCount}
	s.feed(botclient.SystemMessage{ID: botclient.CraftMsgCrystallized}, botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: spare}, {State: botclient.ItemAdded, Item: crystals},
	}})
	s.gearQuiet(workshopRule, 5*time.Minute)
}

// Features: workshop, store, gear.
//
// A workshop wearing a shadow sword carries two copies of a sword it makes. Its
// sell store lists the spare and not the one it falls back to at the shadow's
// expiry (#1699), though the manage window offers both. The present brain lists
// both.
func TestSpecStoreProductsKeptFallback(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the keep of the fallback weapon from the products store is the new brain's only")
	}
	ask := botwire.EncodeRequestPrivateStoreManageSell()
	worn := botclient.ShadowWorn(1000)
	kept, spare := weaponCopy(keptCopy, botclient.WorkshopSword, worn), weaponCopy(spareCopy, botclient.WorkshopSword, worn)
	s := storeShopEnters(t, func(c *botclient.BrainConfig) {
		c.Travel = botclient.KeptWeaponStoreTravel()
		c.Persona.Gear.Equip = true
		c.Persona.Workshop.ProductMarkupMin, c.Persona.Workshop.ProductMarkupMax = 110, 110
		c.Persona.Workshop.Budget = 100_000
	}, worn, kept, spare, adena(1000))
	s.feed(keptSkills(botclient.KnownSkill{ID: botclient.CreateItemSkill, Level: 1}))
	s.storeExpects(time.Minute, "manage window", ask)
	s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: []botclient.StoreItem{
		{ObjectID: kept.ObjectID, TemplateID: kept.TemplateID, Count: 1, Price: 5000, ReferencePrice: 5000},
		{ObjectID: spare.ObjectID, TemplateID: spare.TemplateID, Count: 1, Price: 5000, ReferencePrice: 5000},
	}})
	s.storeExpects(30*time.Second, "title", botwire.EncodeSetPrivateStoreMsgSell(storeWorkshopTitle))
	s.storeExpects(30*time.Second, "list", storeList(botwire.StoreRow{Object: spare.ObjectID, Count: 1, Price: 5500}))
}

// Features: loot, gear.
//
// A hunter that wears gear, a shadow sword worn, too loaded to move, carries the permanent
// sword it replaced, its heaviest item, and a lighter stack. It drops the stack:
// the sword it falls back to stays (#1699). The present brain drops the sword.
func TestSpecHunterOverweightKeptFallback(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the keep of the fallback weapon from the overweight drop is the new brain's only")
	}
	cfg := hunterConfig(t)
	cfg.Persona.Features |= botclient.FeatureSet(1) << botclient.FeatureGear
	cfg.Persona.Gear = botclient.GearPolicy{Equip: true, MaxGrade: 5}
	botclient.AddShadowGear(cfg.Travel)
	botclient.SetWeights(cfg.Travel, map[int32]int32{lightTpl: 1, botclient.ShadowCSword: 1000})
	worn, kept := keptFallback()
	ui := hunter()
	ui.Load, ui.MaxLoad = hunterMaxLoad, hunterMaxLoad
	s := newSpec(t, cfg)
	s.enter(ui, msExpertise(2), botclient.ItemList{Items: []botclient.Item{worn, kept, {ObjectID: lightObj, TemplateID: lightTpl, Count: 3}}})
	s.want(5*time.Second, "overweight", botwire.ClientRequestDropItem{ObjectID: lightObj, Count: 3})
}
