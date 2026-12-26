package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	// czTrainer is a blacksmith of the persona's trainer lists for all three
	// classes of the crafter line.
	czTrainer int32 = 30298
	czCreate        = botclient.CreateItemSkill
	czCrystal       = botclient.CraftCrystallizeSkill
)

var czTrainerInSight = botclient.NPCInfo{ObjectID: trainerID, NPCID: czTrainer, Pos: botclient.Point{X: 100}}

// czOffer is a row of the trainer's skill list, with the SP of
// data/xml/classes/dwarfFighter.xml.
func czOffer(id, level int32) botclient.AcquirableSkill {
	cost := map[[2]int32]int32{
		{czCreate, 2}: 3700, {czCreate, 3}: 13000, {czCreate, 5}: 46000, {czCrystal, 1}: 3700, {czCrystal, 2}: 33000, {czCrystal, 3}: 125000,
	}[[2]int32{id, level}]
	return botclient.AcquirableSkill{ID: id, Level: level, Cost: cost}
}

// czVisit is a workshop of class at level with sp SP, its trainer beside it and
// its skill list open, knowing Create Item create and Crystallize crystal (0 for
// none). Each edit changes its persona first.
func czVisit(t *testing.T, class, level, sp, create, crystal int32, edit ...func(*botclient.Persona)) *spec {
	t.Helper()
	cfg := workshopConfig(nil)
	cfg.Persona.ClassChange.Builds = map[int32]int32{}
	for _, e := range edit {
		e(&cfg.Persona)
	}
	s := newSpec(t, cfg)
	s.enter(me(class, level, sp), czKnows(create, crystal),
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100}, botclient.RecipeBookItemList{MaxMP: 100},
		botclient.ItemList{}, czTrainerInSight)
	s.selectsTrainer()
	s.talksToTrainer()
	s.feed(trainerPage)
	s.want(10*time.Second, "train", botwire.ClientRequestBypassToServer{Command: skillList})
	return s
}

func czKnows(create, crystal int32) botclient.SkillList {
	l := botclient.SkillList{Skills: []botclient.KnownSkill{{ID: czCreate, Level: create}}}
	if crystal > 0 {
		l.Skills = append(l.Skills, botclient.KnownSkill{ID: czCrystal, Level: crystal})
	}
	return l
}

// czLearn plays the learn of sk: the cost asked and answered, then the request.
func (s *spec) czLearn(sk botclient.AcquirableSkill) {
	s.t.Helper()
	s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkillInfo, ID: sk.ID, Level: sk.Level})
	s.feed(botclient.AcquireSkillInfo{ID: sk.ID, Level: sk.Level, Cost: sk.Cost})
	s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkill, ID: sk.ID, Level: sk.Level})
}

// czAsksNothing fails the spec if a skill request goes out within d.
func (s *spec) czAsksNothing(d time.Duration) {
	s.t.Helper()
	for _, p := range s.framesFor(d) {
		if p, ok := p.(botwire.ClientSkillRequest); ok {
			s.t.Fatalf("asked for skill %d level %d (op %d)", p.ID, p.Level, p.Op)
		}
	}
}

// Features: training, workshop.
//
// A workshop of the new brain learns Crystallize beside Create Item, up to level
// 2: level 1 as soon as it can pay it, level 2 only once it has Create Item 5. A
// level above 2 is neither asked for nor saved for. The present brain learns
// Create Item only.
func TestSpecLearnCrystallize(t *testing.T) {
	artisan, warsmith := botclient.CrafterLine()[1], botclient.CrafterLine()[2]
	for _, tc := range []struct {
		name          string
		class, level  int32
		sp, create    int32
		crystal       int32
		offered       []botclient.AcquirableSkill
		learns        []botclient.AcquirableSkill // the new brain's
		presentLearns []botclient.AcquirableSkill
	}{
		{
			name: "an Artisan learns Create Item first, then level 1", class: artisan, level: 20, sp: 100000, create: 1,
			offered:       []botclient.AcquirableSkill{czOffer(czCrystal, 1), czOffer(czCreate, 2)},
			learns:        []botclient.AcquirableSkill{czOffer(czCreate, 2), czOffer(czCrystal, 1)},
			presentLearns: []botclient.AcquirableSkill{czOffer(czCreate, 2)},
		},
		{
			name: "level 1 does not wait for a Create Item level the bot cannot pay", class: artisan, level: 28, sp: 5000, create: 2,
			offered: []botclient.AcquirableSkill{czOffer(czCreate, 3), czOffer(czCrystal, 1)},
			learns:  []botclient.AcquirableSkill{czOffer(czCrystal, 1)},
		},
		{
			name: "level 2 waits for Create Item 5", class: warsmith, level: 41, sp: 40000, create: 4, crystal: 1,
			offered: []botclient.AcquirableSkill{czOffer(czCrystal, 2)},
		},
		{
			name: "Create Item 5, then level 2", class: warsmith, level: 43, sp: 100000, create: 4, crystal: 1,
			offered:       []botclient.AcquirableSkill{czOffer(czCrystal, 2), czOffer(czCreate, 5)},
			learns:        []botclient.AcquirableSkill{czOffer(czCreate, 5), czOffer(czCrystal, 2)},
			presentLearns: []botclient.AcquirableSkill{czOffer(czCreate, 5)},
		},
		{
			name: "a Warsmith past both levels catches up", class: warsmith, level: 52, sp: 200000, create: 5,
			offered: []botclient.AcquirableSkill{czOffer(czCrystal, 1)},
			learns:  []botclient.AcquirableSkill{czOffer(czCrystal, 1), czOffer(czCrystal, 2)},
		},
		{
			name: "no level above 2", class: warsmith, level: 52, sp: 200000, create: 5, crystal: 2,
			offered: []botclient.AcquirableSkill{czOffer(czCrystal, 3)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := czVisit(t, tc.class, tc.level, tc.sp, tc.create, tc.crystal)
			learns := tc.learns
			if !onNewBrain(t) {
				learns = tc.presentLearns
			}
			offer := slices.Clone(tc.offered)
			s.feed(botclient.AcquireSkillList{Skills: offer})
			create, crystal := tc.create, tc.crystal
			for _, sk := range learns {
				s.czLearn(sk)
				// The server answers a learn with the bot's skills, then the list
				// of what is left, the learned skill's next level with it.
				if sk.ID == czCreate {
					create = sk.Level
				} else {
					crystal = sk.Level
				}
				offer = offerWithout(offer, sk.ID)
				if sk.ID == czCrystal && sk.Level == 1 {
					offer = append(offer, czOffer(czCrystal, 2))
				}
				s.feed(czKnows(create, crystal), botclient.AcquireSkillList{Skills: offer})
			}
			s.czAsksNothing(30 * time.Second)
		})
	}
}

// Features: training, workshop.
//
// With the persona switch off, the new brain's visit learns no Crystallize.
func TestSpecLearnCrystallizeOff(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the switch is read by the new brain only")
	}
	s := czVisit(t, botclient.CrafterLine()[1], 20, 100000, 1, 0,
		func(p *botclient.Persona) { p.LearnCrystallize = false })
	s.feed(botclient.AcquireSkillList{Skills: []botclient.AcquirableSkill{czOffer(czCrystal, 1)}})
	s.czAsksNothing(30 * time.Second)
}

// Features: training, workshop.
//
// SP short of Create Item 5 with enough for level 2: nothing is learned, and the
// visit comes due again at Create Item 5's SP, which buys it first. A level 3
// the bot cannot pay makes no visit due.
func TestSpecLearnCrystallizeSaves(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the switch is read by the new brain only")
	}
	warsmith := botclient.CrafterLine()[2]
	t.Run("short of Create Item 5", func(t *testing.T) {
		s := czVisit(t, warsmith, 43, 40000, 4, 1)
		s.feed(botclient.AcquireSkillList{Skills: []botclient.AcquirableSkill{czOffer(czCreate, 5), czOffer(czCrystal, 2)}})
		s.czAsksNothing(30 * time.Second)
		s.feed(me(warsmith, 43, 46000))
		s.selectsTrainer()
	})
	t.Run("short of level 2", func(t *testing.T) {
		s := czVisit(t, warsmith, 43, 10000, 5, 1)
		s.feed(botclient.AcquireSkillList{Skills: []botclient.AcquirableSkill{czOffer(czCrystal, 2)}})
		s.czAsksNothing(30 * time.Second)
		s.feed(me(warsmith, 43, 33000))
		s.selectsTrainer()
	})
	t.Run("level 3 is not saved for", func(t *testing.T) {
		s := czVisit(t, warsmith, 52, 100000, 5, 2)
		s.feed(botclient.AcquireSkillList{Skills: []botclient.AcquirableSkill{czOffer(czCrystal, 3)}})
		s.czAsksNothing(30 * time.Second)
		s.feed(me(warsmith, 52, 200000))
		for _, p := range s.framesFor(time.Minute) {
			if p, ok := p.(botwire.ClientAction); ok {
				t.Fatalf("clicked object %d: a visit came due", p.ObjectID)
			}
		}
	})
}

// Features: training, crafting, shop, workshop.
//
// A workshop that knows no Crystallize buys no D gear for its Crystal D. Its
// trainer visit learns level 1; the shop errand then buys the D-grade boots a
// spawned merchant sells and the craft step crystallizes them.
func TestSpecLearnCrystallizeToCrystalD(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the switch is read by the new brain only")
	}
	cfg := workshopConfig(nil)
	cfg.Travel, cfg.Nav = botclient.CraftDGearTravel(), botclient.FixtureNav(t)
	cfg.Persona.TrainerReach = 0
	cfg.Persona.ClassChange.Builds = map[int32]int32{}
	s := newSpec(t, cfg)
	s.enter(me(botclient.CrafterLine()[1], 36, 5000), czKnows(2, 0),
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.CraftDRecipe}},
		botclient.RecipeBookItemList{MaxMP: 100},
		botclient.ItemList{Items: []botclient.Item{stack(100, adenaItem, supplyAdena)}}, czTrainerInSight)
	s.selectsTrainer()
	s.talksToTrainer()
	s.feed(trainerPage)
	s.want(10*time.Second, "train", botwire.ClientRequestBypassToServer{Command: skillList})
	s.feed(botclient.AcquireSkillList{Skills: []botclient.AcquirableSkill{czOffer(czCrystal, 1)}})
	s.czLearn(czOffer(czCrystal, 1))
	s.feed(czKnows(2, 1), botclient.AcquireSkillList{})
	s.supplyBuyWindow(int64(supplyAdena), datapack.Product{ItemID: botclient.CraftDBoots, Price: botclient.CraftDBootsPrice})
	s.wantShop(10*time.Second, buy(botclient.CraftCShopList, botwire.BuyRow{Item: botclient.CraftDBoots, Count: 1}))
	boots := botclient.Item{ObjectID: 970, TemplateID: botclient.CraftDBoots, Count: 1}
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: boots}}})
	s.craftRaw(workshopRule, 5*time.Minute, botwire.EncodeRequestCrystallizeItem(boots.ObjectID, 1))
}
