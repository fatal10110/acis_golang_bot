package crafting

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

type holdClock struct{}

func (holdClock) Now() time.Time { return t0 }

func (holdClock) NewTimer(time.Duration) botclient.Timer { panic("no timer") }

// TestPlanUnderTheKeepHook holds gear's plan memo apart from the keep hook (#1613). The
// real gear, multisell and crafting, with the workshop's hook: a batch sword is never
// worn, and the question comes back through multisell's KeepsFallback, under which no
// batch is planned and the sword is worn like any other. A bot with a shadow sword, the
// batch's sword and a weak one falls back to the weak one, so it buys the middle one,
// whatever the hook's own asks fell back to on the way.
func TestPlanUnderTheKeepHook(t *testing.T) {
	const shadow, weak, middle int32 = 9106, 9201, 9202
	data := csData(t, false)
	r := newRigWith(t, rigOpts{dp: func(dp *datapack.Datapack) {
		data(dp)
		s := dp.Items[csArtisan]
		s.ID, s.Duration, s.Stats = shadow, 120, datapack.Stats{PAtk: 80}
		dp.Items[shadow] = s
		dp.Items[weak] = datapack.Item{ID: weak, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 700, Stats: datapack.Stats{PAtk: 10}}
		dp.Items[middle] = datapack.Item{ID: middle, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 5000, Stats: datapack.Stats{PAtk: 30}}
		dp.Prices[weak], dp.Prices[middle] = 700, 5000
		dp.BuyLists[0].Products = append(dp.BuyLists[0].Products, datapack.Product{ItemID: middle, Price: 5000})
	}})
	part := r.cfg.Travel.Gear()[csArtisan].Part()
	r.w.Apply(botclient.ItemList{Items: []Item{
		stackOf(10, adenaItem, 5000000),
		{ObjectID: 39, TemplateID: shadow, Count: 1, BodySlot: part, Equipped: true},
		{ObjectID: 40, TemplateID: csArtisan, Count: 1, BodySlot: part},
		{ObjectID: 41, TemplateID: weak, Count: 1, BodySlot: part},
	}}, t0)
	r.w.Skills[skillCrystallize] = botclient.KnownSkill{ID: skillCrystallize, Level: 2}
	r.w.Skills[botclient.ExpertiseSkill] = botclient.KnownSkill{ID: botclient.ExpertiseSkill, Level: 1}
	h := &r.c.Hooks().Workshop
	h.On = func() bool { return true }
	h.Keep = func() WorkshopKeep { return WorkshopKeep{Crystals: map[int32]int64{botclient.CrystalC: 1}} }
	h.Worth = func(Item) bool { return true }
	p := &r.cfg.Persona
	p.Gear = botclient.GearPolicy{Equip: true, Buy: true, MaxGrade: 5, Shadow: true}
	g := gear.New(gear.Deps{World: r.w, Persona: p, Cfg: r.cfg, Build: func() facts.Build {
		return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Gear: botclient.GearClass{Weapons: []string{"SWORD"}}}}}
	}})
	m := multisell.New(multisell.Deps{World: r.w, Persona: p, Cfg: r.cfg, Clock: holdClock{}, Gear: g})
	m.Hooks().CrystalBatch = r.c.CrystalExchange
	r.c.d.Planned, r.c.d.Refused, r.c.d.KeepsFallback = m.Planned, m.Refused, m.KeepsFallback
	p.Holds = func(_ *botclient.World, it Item) botclient.Hold {
		return botclient.Hold{NoWear: r.c.BatchGear(it.TemplateID)}
	}
	if !p.Holds(r.w, r.w.Inventory.Items[40]).NoWear {
		t.Fatal("fixture: the sword is no batch sword")
	}
	w := g.Worn()
	if kept := g.KeptWeapon(&w); kept.TemplateID != weak {
		t.Fatalf("fixture: the bot falls back to %d, want the weak sword", kept.TemplateID)
	}
	if ids, _ := g.Plan(); !slices.Contains(ids, middle) {
		t.Errorf("plan %v, want the middle sword %d: it beats the weapon the bot falls back to", ids, middle)
	}
}
