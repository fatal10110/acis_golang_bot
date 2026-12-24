package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestWorkshopWants reads the plan's buys net of what the bot carries since it was made: a
// lack, an ore and a scroll still not carried; each spent once carried.
func TestWorkshopWants(t *testing.T) {
	r := newRig(t, nil, adena(10000))
	scroll := needs.Want{Row: needs.Row{Item: 9100, Count: 1}, Tier: needs.TierWorkshop, Most: 500}
	r.m.buys = workshopBuys{
		lacks:     []datapack.Ingredient{{ItemID: chainY, Count: 3}},
		ore:       []datapack.Ingredient{{ItemID: chainX, Count: 4}},
		carriedAt: map[int32]int32{chainY: 0, chainX: 0},
		scrolls:   []needs.Want{scroll},
	}
	got := r.m.WorkshopWants()
	if len(got) != 2 || got[0].Item != chainY || got[0].Count != 3 || got[0].Tier != needs.TierWorkshop || got[1] != scroll {
		t.Fatalf("WorkshopWants = %+v, want the lack and the scroll", got)
	}
	if ore := r.m.WorkshopOre(); len(ore) != 1 || ore[0] != (needs.Row{Item: chainX, Count: 4}) {
		t.Fatalf("WorkshopOre = %v, want the four X", ore)
	}
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(10000), {ObjectID: 21, TemplateID: chainY, Count: 1}, {ObjectID: 22, TemplateID: chainX, Count: 4}, {ObjectID: 23, TemplateID: 9100, Count: 1}}}, t0)
	if got := r.m.WorkshopWants(); len(got) != 1 || got[0].Count != 2 {
		t.Fatalf("WorkshopWants = %+v, want the Y down to two and the scroll spent", got)
	}
	if ore := r.m.WorkshopOre(); len(ore) != 0 {
		t.Fatalf("WorkshopOre = %v, want none once carried", ore)
	}
}

// TestPlanWorkshopWants plans nothing for a bot that does not play the workshop, or while
// the private warehouse is unknown, and not again within workshopBuysGap.
func TestPlanWorkshopWants(t *testing.T) {
	r := newRig(t, nil, adena(10000))
	r.m.planWorkshopWants(t0)
	if !r.m.buys.next.IsZero() {
		t.Fatal("a bot that does not play the workshop planned")
	}
	r.p.Features |= 1 << botclient.FeatureWorkshop
	r.p.Workshop.TownMax = time.Hour
	r.useWarehouse()
	r.m.planWorkshopWants(t0)
	if !r.m.buys.next.Equal(at(workshopBuysGap)) || len(r.m.buys.lacks)+len(r.m.buys.ore)+len(r.m.buys.scrolls) != 0 {
		t.Fatalf("buys %+v, want the plan made and empty with the warehouse unknown", r.m.buys)
	}
	r.m.buys.lacks = []datapack.Ingredient{{ItemID: chainY, Count: 1}}
	r.m.planWorkshopWants(at(workshopBuysGap - time.Second))
	if len(r.m.buys.lacks) != 1 {
		t.Fatal("the plan ran again inside workshopBuysGap")
	}
}

// TestScrollWant holds the gates of a recipe scroll's want: none under a zero value, one
// the bot carries or stores, one past the book's room; else it is a want at the target's
// capped value.
func TestScrollWant(t *testing.T) {
	r := newRig(t, nil, adena(10000))
	r.p.Spots.RecipeValueMax = 700
	tg := craftplan.Target{Product: shirt, Recipe: chainTop, Scroll: 9100, Value: 900}
	got := r.m.scrollWant(tg, nil, map[bool]int{})
	if got.Item != 9100 || got.Count != 1 || got.Most != 700 || got.Tier != needs.TierWorkshop {
		t.Fatalf("scrollWant = %+v, want one scroll at the capped 700", got)
	}
	if got := r.m.scrollWant(tg, map[int32]int64{9100: 1}, nil); got.Count != 0 {
		t.Errorf("scrollWant of a stored scroll = %+v, want none", got)
	}
	tg.Value = 0
	if got := r.m.scrollWant(tg, nil, nil); got.Count != 0 {
		t.Errorf("scrollWant of a worthless target = %+v, want none", got)
	}
}
