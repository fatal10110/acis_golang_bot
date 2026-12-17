package botclient_test

// The workshop's specs (docs/new-brain.md section 2, package workshop, rule
// workshop): the crafter outside a clan that rotates between hunting spells and
// town spells (docs/crafter-market.md section 1), seen from outside. The town
// spell's look, stock and sessions are other rules' frames (warehouse, store);
// the specs assert the workshop's part: when the spell starts and ends, which
// of its steps it skips, what it crafts and how the craft step ends.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The workshop specs' cast: the rule, the object the stacks are, the keeper in
// town.
const (
	workshopRule            = "workshop"
	workshopOreObj    int32 = 200
	workshopGemObj    int32 = 201
	workshopKeeperObj int32 = 0x20000021
	workshopTown            = time.Hour
	// workshopReplyBound is the least a book open waits for its page.
	workshopReplyBound = 5 * time.Second
)

// workshopConfig is the workshop persona with its draws fixed (spells of an
// hour, one markup each) over WorkshopTravel, with no spot registry: a bot
// with none stays in its town spells.
func workshopConfig(keeper *botclient.Point) botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona = botclient.WorkshopPersona()
	p := &cfg.Persona
	p.IdleChance, p.AutoShots = 0, false
	p.Workshop.HuntMin, p.Workshop.HuntMax = workshopTown, workshopTown
	p.Workshop.TownMin, p.Workshop.TownMax = workshopTown, workshopTown
	p.Workshop.BuyMarkupMin, p.Workshop.BuyMarkupMax = 70, 70
	p.Workshop.ProductMarkupMin, p.Workshop.ProductMarkupMax = 100, 100
	cfg.Travel = botclient.WorkshopTravel(keeper)
	return cfg
}

// workshopBook is the recipe book of a workshop that knows the sword and the
// helm: both pages.
func workshopBook() []botclient.Event {
	return []botclient.Event{
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.WorkshopSwordRcp, botclient.WorkshopHelmRcp}},
		botclient.RecipeBookItemList{MaxMP: 100},
	}
}

// workshopBurst is the events of a workshop's entry: a dwarven fighter with
// Create Item 1 carrying items, the book given.
func workshopBurst(book []botclient.Event, items []botclient.Item, more ...botclient.Event) []botclient.Event {
	burst := []botclient.Event{me(botclient.DwarvenFighterID, 20, 0), knows(botclient.CreateItemSkill)}
	burst = append(burst, book...)
	burst = append(burst, botclient.ItemList{Items: items})
	return append(burst, more...)
}

// workshopEnter enters the workshop of workshopBurst.
func workshopEnter(t *testing.T, cfg botclient.BrainConfig, book []botclient.Event, items []botclient.Item, more ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(workshopBurst(book, items, more...)...)
	return s
}

// workshopMade is the answer to the craft of recipe.
func workshopMade(recipe int32) botclient.RecipeItemMakeInfo {
	return botclient.RecipeItemMakeInfo{RecipeID: recipe, Dwarven: true, MP: 70, MaxMP: 100, Status: botclient.RecipeMadeSuccess}
}

// Features: workshop.
//
// A workshop that is in town starts its town spell at its first decision; with
// no keeper of the private warehouse in reach it skips the look and the stock
// and crafts from what it carries: RequestRecipeItemMakeSelf from rule
// workshop, one per answer, each at least CraftGap after the one before.
func TestSpecWorkshopCrafts(t *testing.T) {
	s := workshopEnter(t, workshopConfig(nil), workshopBook(), []botclient.Item{stack(workshopOreObj, botclient.WorkshopOre, 4)})
	var prev time.Time
	for i := range 2 {
		f := s.gearFrame(workshopRule, workshopTown)
		p, ok := s.craftDecoded(f).(botwire.ClientRequestRecipeItemMakeSelf)
		if !ok || p.RecipeID != botclient.WorkshopSwordRcp {
			t.Fatalf("frame %d of the workshop = %#v, want a craft of the sword", i, s.craftDecoded(f))
		}
		if i > 0 && f.At.Sub(prev) < botclient.CraftGap {
			t.Fatalf("craft %d went out %s after the one before, want at least %s", i, f.At.Sub(prev), botclient.CraftGap)
		}
		prev = f.At
		s.feed(workshopMade(p.RecipeID))
	}
	s.gearQuiet(workshopRule, 5*time.Minute)
}

// Features: workshop.
//
// The look at the private warehouse is the town spell's first step when a
// keeper of it stands within Reach of where the spell began: its frames are the
// warehouse rule's, and a look that is never answered does not hold the spell,
// whose craft step follows. A keeper beyond Reach is none: no look, the crafts
// at once (#835).
func TestSpecWorkshopKeeper(t *testing.T) {
	for _, tt := range []struct {
		name string
		x    int32
		look bool
	}{
		{"a keeper in reach", 7000, true},
		{"a keeper beyond reach", 9000, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			at := botclient.Point{X: tt.x}
			s := workshopEnter(t, workshopConfig(&at), workshopBook(), []botclient.Item{stack(workshopOreObj, botclient.WorkshopOre, 4)},
				botclient.NPCInfo{ObjectID: workshopKeeperObj, NPCID: botclient.KeeperNPC, Pos: at})
			frames := s.played(2 * time.Minute)
			var rules []string
			for _, f := range frames {
				if f.Rule == "warehouse" || f.Rule == workshopRule {
					rules = append(rules, f.Rule)
				}
			}
			if len(rules) == 0 || (rules[0] == "warehouse") != tt.look {
				t.Fatalf("rules of the town spell = %v, want the look first: %t", rules, tt.look)
			}
			if rules[len(rules)-1] != workshopRule {
				t.Fatalf("rules of the town spell = %v, want the crafts to follow the look", rules)
			}
		})
	}
}

// Features: workshop.
//
// A workshop that has not read its recipe book opens the dwarven page, then
// the common page, one open per answer, and crafts once it knows both.
func TestSpecWorkshopOpensBook(t *testing.T) {
	s := workshopEnter(t, workshopConfig(nil), nil, []botclient.Item{stack(workshopOreObj, botclient.WorkshopOre, 4)})
	s.craftRaw(workshopRule, workshopTown, botwire.EncodeRequestRecipeBookOpen(true))
	s.feed(botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.WorkshopSwordRcp}})
	s.craftRaw(workshopRule, workshopTown, botwire.EncodeRequestRecipeBookOpen(false))
	s.feed(botclient.RecipeBookItemList{MaxMP: 100})
	s.craftWant(workshopRule, workshopTown, botwire.ClientRequestRecipeItemMakeSelf{RecipeID: botclient.WorkshopSwordRcp})
}

// Features: workshop.
//
// A book that never comes is asked for again each reply timeout until the
// step's deadline, then the craft step ends: no crafts, no more opens.
func TestSpecWorkshopBookNeverComes(t *testing.T) {
	s := workshopEnter(t, workshopConfig(nil), nil, []botclient.Item{stack(workshopOreObj, botclient.WorkshopOre, 4)})
	opens := 0
	var prev time.Time
	for _, f := range s.played(10 * time.Minute) {
		if f.Rule != workshopRule {
			continue
		}
		if string(f.Frame) != string(botwire.EncodeRequestRecipeBookOpen(true)) {
			t.Fatalf("frame %x of the workshop, want only opens of the dwarven page", f.Frame)
		}
		if opens > 0 && f.At.Sub(prev) < workshopReplyBound {
			t.Fatalf("opened again %s after the last, want at least %s", f.At.Sub(prev), workshopReplyBound)
		}
		opens, prev = opens+1, f.At
	}
	if last := prev.Sub(specStart); opens < 2 || last < 4*time.Minute || last > 6*time.Minute {
		t.Fatalf("%d opens, the last at %s, want them to go on for the step's five minutes", opens, last)
	}
}

// Features: workshop.
//
// The craft step asks the recipe errand to learn the scrolls it can register,
// those of a recipe within its Create Item level, and not the others: rule
// recipe uses the helm's scroll and leaves the shield's, a level 5 recipe.
func TestSpecWorkshopLearns(t *testing.T) {
	for _, tt := range []struct {
		name   string
		scroll int32
		used   bool
	}{
		{"a recipe in reach", botclient.WorkshopHelmScroll, true},
		{"a recipe above Create Item", botclient.WorkshopShieldScroll, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			book := []botclient.Event{
				botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.WorkshopSwordRcp}},
				botclient.RecipeBookItemList{MaxMP: 100},
			}
			s := workshopEnter(t, workshopConfig(nil), book, []botclient.Item{stack(300, tt.scroll, 1)})
			used := false
			for _, f := range s.played(2 * time.Minute) {
				if f.Rule == "recipe" {
					if p, ok := s.craftDecoded(f).(botwire.ClientUseItem); !ok || p.ObjectID != 300 {
						t.Fatalf("frame of rule recipe = %#v, want the scroll used", s.craftDecoded(f))
					}
					used = true
				}
			}
			if used != tt.used {
				t.Fatalf("scroll used: %t, want %t", used, tt.used)
			}
		})
	}
}

// Features: workshop.
//
// A craft the server refuses for a material it misses re-plans from what the
// bot carries: with the ore gone from the bag no craft follows. The same
// answer to a bot that still carries the ore sends the next craft.
func TestSpecWorkshopMissingMaterial(t *testing.T) {
	for _, tt := range []struct {
		name string
		gone bool
	}{
		{"the ore is gone", true},
		{"the ore is carried", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ore := stack(workshopOreObj, botclient.WorkshopOre, 6)
			s := workshopEnter(t, workshopConfig(nil), workshopBook(), []botclient.Item{ore})
			s.craftWant(workshopRule, workshopTown, botwire.ClientRequestRecipeItemMakeSelf{RecipeID: botclient.WorkshopSwordRcp})
			reply := []botclient.Event{botclient.SystemMessage{ID: 854}, botclient.RecipeItemMakeInfo{RecipeID: botclient.WorkshopSwordRcp, Dwarven: true, MP: 70, MaxMP: 100}}
			if tt.gone {
				reply = append([]botclient.Event{botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: ore}}}}, reply...)
			}
			s.feed(reply...)
			crafts := 0
			for _, f := range s.played(5 * time.Minute) {
				if f.Rule == workshopRule {
					crafts++
				}
			}
			if (crafts > 0) != !tt.gone {
				t.Fatalf("%d crafts after the refusal, want some: %t", crafts, !tt.gone)
			}
		})
	}
}

// Features: workshop.
//
// The craft breaker stops a step on TimeoutStreak unanswered crafts and holds
// the crafting of the next spells for BreakerHold: the town spell that starts
// again inside the hold crafts nothing, the one after it crafts again.
func TestSpecWorkshopBreaker(t *testing.T) {
	cfg := workshopConfig(nil)
	cfg.Persona.Workshop.TownMin, cfg.Persona.Workshop.TownMax = 10*time.Minute, 10*time.Minute
	s := workshopEnter(t, cfg, workshopBook(), []botclient.Item{stack(workshopOreObj, botclient.WorkshopOre, 20)})
	for range 3 {
		s.craftWant(workshopRule, workshopTown, botwire.ClientRequestRecipeItemMakeSelf{RecipeID: botclient.WorkshopSwordRcp})
	}
	tripped := s.now
	s.gearQuiet(workshopRule, 25*time.Minute)
	f := s.gearFrame(workshopRule, 20*time.Minute)
	if got := f.At.Sub(tripped); got < 30*time.Minute {
		t.Fatalf("crafted again %s after the breaker tripped, want at least BreakerHold (30m0s)", got)
	}
	if p, ok := s.craftDecoded(f).(botwire.ClientRequestRecipeItemMakeSelf); !ok || p.RecipeID != botclient.WorkshopSwordRcp {
		t.Fatalf("frame after the hold = %#v, want a craft", s.craftDecoded(f))
	}
}

// Features: workshop.
//
// The craft breaker's hold is the Bot's, not the session's: a workshop that
// reconnects inside it crafts nothing until it has passed.
func TestSpecWorkshopBreakerOutlivesSession(t *testing.T) {
	cfg := workshopConfig(nil)
	cfg.Persona.Workshop.TownMin, cfg.Persona.Workshop.TownMax = 10*time.Minute, 10*time.Minute
	items := []botclient.Item{stack(workshopOreObj, botclient.WorkshopOre, 20)}
	s := workshopEnter(t, cfg, workshopBook(), items)
	for range 3 {
		s.craftWant(workshopRule, workshopTown, botwire.ClientRequestRecipeItemMakeSelf{RecipeID: botclient.WorkshopSwordRcp})
	}
	tripped := s.now
	s.gearQuiet(workshopRule, time.Minute)
	s.d.End(s.now)
	s.now = s.now.Add(time.Minute)
	s.enter(workshopBurst(workshopBook(), items)...)
	s.gearQuiet(workshopRule, 20*time.Minute)
	f := s.gearFrame(workshopRule, 20*time.Minute)
	if got := f.At.Sub(tripped); got < 30*time.Minute {
		t.Fatalf("crafted again %s after the breaker tripped, want at least BreakerHold (30m0s)", got)
	}
}

// Features: workshop.
//
// The craft step crystallizes the gear it carries and does not want: a piece
// whose crystals are worth more than it, within the Crystallize skill's grade,
// that nothing keeps. RequestCrystallizeItem goes out under rule workshop,
// one per answer, at least CraftGap apart; a bot with no Crystallize skill
// crystallizes nothing.
func TestSpecWorkshopCrystallizes(t *testing.T) {
	weapon := func(obj int32) botclient.Item {
		return botclient.Item{ObjectID: obj, TemplateID: botclient.CraftWeapon, Count: 1}
	}
	skills := func(level int32) botclient.SkillList {
		return botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.CreateItemSkill, Level: 1}, {ID: botclient.CraftCrystallizeSkill, Level: level}}}
	}
	enter := func(t *testing.T, level int32) *spec {
		cfg := workshopConfig(nil)
		cfg.Travel = botclient.WorkshopCrystalTravel()
		return workshopEnter(t, cfg, workshopBook(), []botclient.Item{weapon(400), weapon(401)}, skills(level))
	}
	t.Run("one per answer", func(t *testing.T) {
		s := enter(t, 1)
		first := s.craftRaw(workshopRule, workshopTown, botwire.EncodeRequestCrystallizeItem(400, 1))
		crystals := botclient.Item{ObjectID: 600, TemplateID: botclient.CraftCrystals, Count: botclient.CraftCrystalCount}
		s.feed(botclient.SystemMessage{ID: botclient.CraftMsgCrystallized}, botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: botclient.ItemRemoved, Item: weapon(400)}, {State: botclient.ItemAdded, Item: crystals},
		}})
		second := s.craftRaw(workshopRule, workshopTown, botwire.EncodeRequestCrystallizeItem(401, 1))
		if got := second.At.Sub(first.At); got < botclient.CraftGap {
			t.Fatalf("the second crystallize went out %s after the first, want at least %s", got, botclient.CraftGap)
		}
	})
	t.Run("no Crystallize skill", func(t *testing.T) {
		enter(t, 0).gearQuiet(workshopRule, 5*time.Minute)
	})
}

// Features: workshop.
//
// A workshop whose book holds no recipe it aims at and that carries no scroll
// it can register is on the farm path (#901): the panel's inspection says so.
// The same workshop with a target recipe in its book is not.
func TestSpecWorkshopFarms(t *testing.T) {
	for _, tt := range []struct {
		name  string
		book  []botclient.Event
		farms bool
	}{
		{"an empty book", []botclient.Event{botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100}, botclient.RecipeBookItemList{MaxMP: 100}}, true},
		{"a recipe worth making", workshopBook(), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := workshopEnter(t, workshopConfig(nil), tt.book, nil)
			s.framesFor(5 * time.Second)
			ch := processInspect(s)
			s.feed(botclient.ItemList{})
			in := processInspection(t, ch)
			if in.Workshop == nil || in.Workshop.Farms != tt.farms {
				t.Fatalf("workshop inspection = %+v, want farms %t", in.Workshop, tt.farms)
			}
		})
	}
}
