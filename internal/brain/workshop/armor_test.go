package workshop

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The armor chain's fixture (#1574): a C-grade boots made of two parts and a Gemstone a spawned
// merchant sells, beside the fixture's sword and helm (grade 0).
const (
	armBoots, armPart, armGem, armDGear int32 = 9201, 9211, 9212, 9202
	armBootsRcp, armDRcp                int32 = 9221, 9222
	armMerchant                         int32 = 30090
)

// armorData adds to the workshop fixture the C-grade boots, a D-grade piece, and the merchant
// that sells the Gemstone.
func armorData(dp *datapack.Datapack) {
	dp.Recipes[armBootsRcp] = datapack.Recipe{
		ID: armBootsRcp, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: armPart, Count: 2}, {ItemID: armGem, Count: 9}}, Product: datapack.Ingredient{ItemID: armBoots, Count: 1},
	}
	dp.Recipes[armDRcp] = datapack.Recipe{
		ID: armDRcp, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: armPart, Count: 1}}, Product: datapack.Ingredient{ItemID: armDGear, Count: 1},
	}
	dp.Items[armBoots] = datapack.Item{ID: armBoots, Type: "Armor", BodyPart: "feet", Grade: 2, Price: 126000}
	dp.Items[armDGear] = datapack.Item{ID: armDGear, Type: "Armor", BodyPart: "gloves", Grade: 1, Price: 50000}
	dp.Prices[armBoots], dp.Prices[armDGear], dp.Prices[armPart], dp.Prices[armGem] = 126000, 50000, 1000, 1000
	dp.NPCs[armMerchant] = datapack.NPC{Type: "Merchant"}
	dp.Spawnlist.Makers[0].Spawns = append(dp.Spawnlist.Makers[0].Spawns, datapack.Spawn{NPCID: armMerchant, Positions: []datapack.Position{{X: 4000}}})
	dp.BuyLists = []datapack.BuyList{{ID: 1, NPCID: armMerchant, Products: []datapack.Product{{ItemID: armGem, Price: 1000}}}}
}

// armorRig is a workshop whose book holds the boots, the D-grade piece and the sword, over
// armorData, logging to log.
func armorRig(t testing.TB, log *bytes.Buffer, items ...botclient.Item) *rig {
	t.Helper()
	r := newRigWith(t, armorData, items...)
	r.w.Recipes.Dwarven = []int32{wsSwordRcp, armBootsRcp, armDRcp}
	if log != nil {
		r.ws.d.Log = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		}}))
	}
	return r
}

// TestWaits: each learned target of the C grade or better reports the base materials its chain
// lacks from the carried stock and the private warehouse's, ascending; one the stock covers
// reports none; a D-grade or ungraded product, and a recipe not in the book, report nothing.
func TestWaits(t *testing.T) {
	tests := []struct {
		name    string
		carried []Item
		stored  []botclient.WarehouseItem
		want    []Wait
	}{
		{
			name: "nothing held",
			want: []Wait{{Product: armBoots, Recipe: armBootsRcp, Lacks: []datapack.Ingredient{{ItemID: armPart, Count: 2}, {ItemID: armGem, Count: 9}}}},
		},
		{
			name: "the parts carried: the gemstone waits", carried: []Item{stack(10, armPart, 2)},
			want: []Wait{{Product: armBoots, Recipe: armBootsRcp, Lacks: []datapack.Ingredient{{ItemID: armGem, Count: 9}}}},
		},
		{
			name: "part stored, gemstone carried", carried: []Item{stack(11, armGem, 9)},
			stored: []botclient.WarehouseItem{{ObjectID: 700, TemplateID: armPart, Count: 2}},
			want:   []Wait{{Product: armBoots, Recipe: armBootsRcp}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := armorRig(t, nil, tt.carried...)
			r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 2}
			r.wh.private = botclient.WarehouseStatus{Known: true, Contents: tt.stored}
			if got := r.ws.Waits(); !slices.EqualFunc(got, tt.want, func(a, b Wait) bool {
				return a.Product == b.Product && a.Recipe == b.Recipe && slices.Equal(a.Lacks, b.Lacks)
			}) {
				t.Fatalf("waits = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestLogWaits: the town spell's craft step logs one line a C-grade target, once a spell, the
// materials short with their counts, "nothing" for a chain the stock covers.
func TestLogWaits(t *testing.T) {
	var log bytes.Buffer
	r := armorRig(t, &log, stack(10, armPart, 2))
	r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 2}
	r.wh.private = botclient.WarehouseStatus{Known: true}
	r.ws.Rotate(t0)
	for range 3 {
		r.ws.Rule(r.now)
		r.now = r.now.Add(time.Second)
	}
	lines := strings.Split(strings.TrimSpace(log.String()), "\n")
	want := `level=INFO msg="workshop waits" product=9201 recipe=9221 for=9212x9`
	if n := strings.Count(log.String(), "workshop waits"); n != 1 || !slices.Contains(lines, want) {
		t.Fatalf("log = %q, want the one line %q", log.String(), want)
	}
}

// TestStockRequestSoldLacks: a gear target whose chain lacks only what a spawned merchant sells is
// covered (the market plans the shop errand's buy of it), so its parts carried stay carried and the
// ones stored are withdrawn; with a part short as well it is not, and the carried parts but one
// unit go to the warehouse.
func TestStockRequestSoldLacks(t *testing.T) {
	tests := []struct {
		name         string
		carried      []Item
		stored       []botclient.WarehouseItem
		wantWithdraw []Row
		wantDeposit  []Row
	}{
		{name: "parts carried, gemstone to buy", carried: []Item{stack(10, armPart, 2)}},
		{
			name:         "parts stored, gemstone to buy",
			stored:       []botclient.WarehouseItem{{ObjectID: 700, TemplateID: armPart, Count: 2}},
			wantWithdraw: []Row{{TemplateID: armPart, Count: 2}},
		},
		{name: "a part short too", carried: []Item{stack(10, armPart, 1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := armorRig(t, nil, tt.carried...)
			r.w.Recipes.Dwarven = []int32{armBootsRcp}
			r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 2}
			r.wh.private = botclient.WarehouseStatus{Known: true, Contents: tt.stored}
			got := r.ws.stockRequest(t0)
			if !slices.Equal(got.Withdraw, tt.wantWithdraw) || !slices.Equal(got.Deposit, tt.wantDeposit) {
				t.Fatalf("request = withdraw %v deposit %v, want withdraw %v deposit %v", got.Withdraw, got.Deposit, tt.wantWithdraw, tt.wantDeposit)
			}
		})
	}
}
