package gear

import (
	"os"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestShadowStockShipped is night 5's farmer (#1677) on the shipped datapack
// (BOT_DATAPACK_XML): a level 64 Silver Ranger wearing the grade B Shadow Dark Elven Long
// Bow, the Strengthened Long Bow it bought kept, and grade D soulshots between the targets
// of a Gastraphetes and of the bow it keeps. It wanted the Gastraphetes, bought it and
// posted a bow for sale.
func TestShadowStockShipped(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		t.Fatalf("load the datapack: %v", err)
	}
	const (
		silverRanger = int32(24)
		rentedBow    = int32(8856) // Shadow Item: Dark Elven Long Bow
		peril        = int32(278)  // Gastraphetes, 8 soulshots a shot
		longBow      = int32(279)  // Strengthened Long Bow, 10 soulshots a shot
		dSoulshot    = int32(1463)
	)
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	rented, kept := tm.ShadowWeapons()[rentedBow], tm.Gear()[longBow]
	items := []botclient.Item{
		{ObjectID: 1, TemplateID: rentedBow, Count: 1, BodySlot: rented.Part(), Equipped: true},
		{ObjectID: 2, TemplateID: longBow, Count: 1, BodySlot: kept.Part()},
		adena(380_000_000),
	}
	r := newRigDP(t, dp, silverRanger, botclient.GearClass{Armor: "LIGHT", Weapons: []string{"BOW"}, Weights: botclient.StatWeights{PAtk: 1, PAtkSpd: 1, PDef: 1, MDef: 1}}, items...)
	r.w.Self.Level = 64
	r.know(botclient.ExpertiseSkill, 4)
	r.p.Gear, r.p.Shop, r.p.Supply = botclient.DefaultPersona().Gear, botclient.DefaultPersona().Shop, botclient.DefaultPersona().Supply
	r.shots = shots.New(shots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Meter: usemeter.New(usemeter.Deps{World: r.w, Persona: r.p, Travel: r.cfg.Travel})})
	r.rebuild()
	low, high := r.shots.Target(r.shots.WeaponOf(peril)), r.shots.Target(r.shots.WeaponOf(longBow))
	if low <= 0 || high <= low {
		t.Fatalf("shot targets %d and %d: want the long bow's the higher", low, high)
	}
	r.bag(append(items, stack(3, dSoulshot, low))...)
	plan, _ := r.g.Plan()
	if slices.Contains(plan, peril) || slices.Contains(plan, longBow) {
		t.Errorf("plan %v holds a grade D bow, want none: the bot keeps the better one", plan)
	}
	w := r.g.Worn()
	if got := r.g.KeptWeapon(&w).TemplateID; got != longBow {
		t.Errorf("kept weapon %d, want the long bow", got)
	}
}
