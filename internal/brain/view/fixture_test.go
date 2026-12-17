package view

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

const selfID = int32(1)

// newWorld is a world with the bot (object 1, "bot") at 0,0 and nothing else.
func newWorld(t *testing.T) *botclient.World {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot", RunSpeed: 100, WalkSpeed: 50}, t0)
	return w
}

// carry puts count of template in the bag as object obj.
func carry(w *botclient.World, obj, template, count int32, equipped bool) {
	if w.Inventory.Items == nil {
		w.Inventory.Items = make(map[int32]botclient.Item)
	}
	w.Inventory.Items[obj] = botclient.Item{ObjectID: obj, TemplateID: template, Count: count, Equipped: equipped}
}

// Templates of the travel map the tests build.
const (
	merchantNPC = int32(30001)
	bowItem     = int32(1000)
	arrowItem   = int32(1001)
	shadowItem  = int32(1100)
	potionItem  = int32(1060)
	sellsItem   = int32(1832)
	recipeID    = int32(77)
	danceSkill  = int32(60)
	lureSkill   = int32(51)
	summonSkill = int32(70)
	crystalItem = int32(1458)
	weakBuff    = int32(80) // the three buffs of one stack type, by order
	midBuff     = int32(81)
	strongBuff  = int32(82)
)

// travelMap is a travel map over a small datapack: a merchant spawned at
// 1000,0 that sells a potion and a greater antidote, a bow with its arrows, a shadow
// item, a dwarven recipe of level 3, three skills and the weights and prices
// of a few templates.
func travelMap() *botclient.TravelMap {
	dp := &datapack.Datapack{
		Restarts: &restart.Table{},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{
			Spawns: []datapack.Spawn{{NPCID: merchantNPC, Positions: []datapack.Position{{X: 1000}}}},
		}}},
		NPCs: map[int32]datapack.NPC{merchantNPC: {Type: "Merchant"}},
		BuyLists: []datapack.BuyList{{ID: 1, NPCID: merchantNPC, Products: []datapack.Product{
			{ItemID: potionItem, Price: 30, Count: -1}, {ItemID: sellsItem, Price: 20, Count: -1},
		}}},
		Items: map[int32]datapack.Item{
			bowItem:     {Type: "Weapon", Kind: "BOW", Grade: 1, Weight: 10},
			arrowItem:   {Type: "EtcItem", Kind: "ARROW", Grade: 1, Weight: 1},
			shadowItem:  {Type: "Weapon", Kind: "SWORD", Duration: 60, Weight: 5},
			crystalItem: {Type: "EtcItem", Weight: 2},
		},
		Prices:  map[int32]int32{potionItem: 30, sellsItem: 20, 5000: 1001},
		Recipes: map[int32]datapack.Recipe{recipeID: {ID: recipeID, ScrollID: 1900, Level: 3, Dwarven: true}},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: lureSkill, Level: 1}:   {ID: lureSkill, Type: "AGGDAMAGE"},
			{ID: 28, Level: 1}:          {ID: 28, Type: "AGGDAMAGE", Effects: []datapack.Effect{{Name: "TargetMe"}}},
			{ID: danceSkill, Level: 2}:  {ID: danceSkill, Dance: true},
			{ID: summonSkill, Level: 1}: {ID: summonSkill, Type: "SUMMON", ExpPenalty: 0.1, ItemConsumeID: crystalItem, ItemConsumeCount: 2, ItemConsumeIDOT: crystalItem, ItemConsumeCountOT: 1, ItemConsumeSteps: 3},
			{ID: 71, Level: 1}:          {ID: 71, Type: "SUMMON", ExpPenalty: 0.5, ItemConsumeID: crystalItem, ItemConsumeCount: 1},
			{ID: weakBuff, Level: 1}:    {ID: weakBuff, Effects: []datapack.Effect{{Name: "Buff", StackType: "buff_a", StackOrder: 1}}},
			{ID: midBuff, Level: 1}:     {ID: midBuff, Effects: []datapack.Effect{{Name: "Buff", StackType: "buff_a", StackOrder: 2}}},
			{ID: strongBuff, Level: 1}:  {ID: strongBuff, Effects: []datapack.Effect{{Name: "Buff", StackType: "buff_a", StackOrder: 3}}},
		},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}
