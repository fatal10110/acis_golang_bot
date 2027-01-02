package workshop

import (
	"bytes"
	"cmp"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The shot stock tests (#1725): a D sword of two soulshots, the workshop
// keeping 1000 Soulshot D (a ShotStock's Max) of 3 weight each, where the
// weight under its BuyLoad of 45 % holds them, and never fewer than 250.
const (
	shotWeapon int32 = 9107
	shotUnit   int32 = 3
	shotKept   int32 = 1000
	soulshotC  int32 = 1464
	beginners  int32 = 5789
)

// shotData is stockFixture with the weapon, its shots of its grade, the shot
// recipe taking three ore, a C shot no weapon here charges and a beginner's D
// shot, which no workshop crafts; the weights before it stay.
func shotData(dp *datapack.Datapack) {
	etc := maps.Clone(dp.EtcItems)
	stockFixture(dp)
	dp.Items[shotWeapon] = datapack.Item{ID: shotWeapon, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: 1, Soulshots: 2}
	shot := dp.EtcItems[soulshotD]
	shot.Grade, shot.Weight = 1, shotUnit
	maps.Copy(dp.EtcItems, etc)
	dp.EtcItems[soulshotD] = shot
	beginner, c := shot, shot
	beginner.ID, beginner.Sellable = beginners, false
	c.ID, c.Grade = soulshotC, 2
	dp.EtcItems[beginners], dp.EtcItems[soulshotC] = beginner, c
	rcp := dp.Recipes[shotRcp]
	rcp.Materials = []datapack.Ingredient{{ItemID: wsOre, Count: 3}}
	dp.Recipes[shotRcp] = rcp
}

// withShots gives r the shots of its wielded weapon, kept at shotKept.
func withShots(r *rig) *rig {
	r.cfg.Persona.Shop.Soulshots = botclient.ShotStock{Max: shotKept}
	m := usemeter.New(usemeter.Deps{World: r.w, Persona: &r.cfg.Persona, Travel: r.cfg.Travel})
	r.ws.d.Shots = shots.New(shots.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Meter: m})
	return r
}

func wielded() Item {
	return Item{ObjectID: 30, TemplateID: shotWeapon, Count: 1, BodySlot: 0x0080, Equipped: true}
}

// TestStockRequestBanksShots: with the load the other rows leave past the
// half-speed band, the unload banks the shots past what the workshop keeps,
// last, as many as bring the load under unloadPercent.
func TestStockRequestBanksShots(t *testing.T) {
	const obj = 40
	shot := func(n int32) Row { return Row{TemplateID: soulshotD, Count: n, Object: obj} }
	idle := Row{TemplateID: idleTpl, Count: 1, Object: 20}
	sword := Row{TemplateID: wsSword, Count: 1, Object: 10}
	for _, tt := range []struct {
		name   string
		load   int32
		shots  int32
		bag    []Item
		none   bool // no shots dep
		unarms bool // no weapon wielded
		shot   int32
		unit   int // below 0: the shot weighs nothing known
		want   []Row
	}{
		{name: "past the band", load: 70000, shots: 20000, want: []Row{shot(10001)}},
		{name: "never past what it keeps", load: 50000, shots: 3000, want: []Row{shot(2000)}},
		{name: "what the weight leaves room for", load: 55500, shots: 4000, want: []Row{shot(3500)}},
		{name: "never below what it restocks at", load: 70000, shots: 3000, want: []Row{shot(2750)}},
		{name: "what it keeps", load: 70000, shots: 250},
		{name: "under the band", load: 49999, shots: 20000},
		{name: "at the band", load: 50000, shots: 20000, want: []Row{shot(3334)}},
		{name: "the other rows bring it under the band", load: 53000, shots: 20000, bag: []Item{stack(20, idleTpl, 1)}, want: []Row{idle}},
		{name: "after the other rows", load: 70000, shots: 20000, bag: []Item{stack(20, idleTpl, 1), stack(10, wsSword, 1)}, want: []Row{idle, sword, shot(7001)}},
		{name: "no shots", load: 70000, shots: 20000, none: true},
		{name: "a shot no weapon of its own charges", load: 70000, shots: 20000, unarms: true},
		{name: "a shot it crafts none of", load: 70000, shots: 20000, shot: beginners},
		{name: "a shot of unknown weight", load: 70000, shots: 20000, unit: -1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bag := append([]Item{stack(obj, cmp.Or(tt.shot, soulshotD), tt.shots)}, tt.bag...)
			if !tt.unarms {
				bag = append(bag, wielded())
			}
			r := withShots(loaded(t, tt.load, bag, nil, shotData, func(dp *datapack.Datapack) {
				if tt.unit < 0 {
					shot := dp.EtcItems[soulshotD]
					shot.Weight = 0
					dp.EtcItems[soulshotD] = shot
				}
			}))
			if tt.none {
				r.ws.d.Shots = nil
			}
			if got := r.ws.stockRequest(t0); !slices.Equal(got.Deposit, tt.want) {
				t.Errorf("deposit %+v, want %+v", got.Deposit, tt.want)
			}
		})
	}
}

// TestFullShotStockStopsCrafts: the stock request takes no material for a shot
// the bag holds enough of, and the craft step's book is without its recipe.
func TestFullShotStockStopsCrafts(t *testing.T) {
	for _, tt := range []struct {
		name  string
		shots int32
		none  bool
		craft bool
	}{
		{name: "under what it keeps", shots: shotKept - 1, craft: true},
		{name: "what it keeps", shots: shotKept},
		{name: "no shots dep", shots: 5 * shotKept, none: true, craft: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := withShots(newRigWith(t, shotData, wielded(), stack(40, soulshotD, tt.shots)))
			if tt.none {
				r.ws.d.Shots = nil
			}
			r.stocked([]int32{shotRcp, wsHelmRcp}, 3, 0)
			if got := r.ws.stockRequest(t0); slices.Equal(got.Withdraw, []Row{{TemplateID: wsOre, Count: 3}}) != tt.craft {
				t.Errorf("withdraw %+v, want the shot's ore %v", got.Withdraw, tt.craft)
			}
			want := []int32{wsHelmRcp}
			if tt.craft {
				want = []int32{shotRcp, wsHelmRcp}
			}
			if got := r.ws.ownInput(map[int32]int64{wsOre: 3}).Book; !slices.Equal(got, want) {
				t.Errorf("the craft step's book %v, want %v", got, want)
			}
		})
	}
}

// TestLogLoadShots: the load line names each carried shot with what the
// workshop keeps of it, "-" for one it only sells, whatever the load.
func TestLogLoadShots(t *testing.T) {
	r := withShots(loaded(t, 1000, []Item{wielded(), stack(40, soulshotD, 3000), stack(41, soulshotC, 4000)}, nil, shotData))
	var log bytes.Buffer
	r.ws.d.Log = slog.New(slog.NewTextHandler(&log, nil))
	r.ws.logLoad()
	if want := `shots="1464x4000/- 1463x3000/1000"`; !strings.Contains(log.String(), want) {
		t.Errorf("line %q lacks %s", log.String(), want)
	}
}
