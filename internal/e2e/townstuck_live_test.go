package e2e

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// gludioLanding is where Gludio's gatekeeper lands a traveller
// (teleports.xml), in town.
var gludioLanding = botclient.Point{X: -12787, Y: 122779, Z: -3114}

// TestLiveTownStuck replays #905 live: a level 1 Elven Mystic playing
// support (the support preset's role), solo, with no adena, enters the
// world in Gludio, where every spot of its level lies past Wander and the
// teleport toward one costs more than it carries. It claims a far spot of
// its level (claimFar) and walks there through its walker until it stands
// at it; runWatched checks its walker never desynced. The bot is recalled
// to Gludio and logged out first, so its new brain picks from Gludio with
// no spot held. It goes back to level 1 at the end.
func TestLiveTownStuck(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 32*time.Minute)
	dp, err := datapack.Load(tg.Config().Datapack)
	if err != nil {
		t.Fatal(err)
	}
	spots, travel := botclient.NewSpotRegistry(dp.Spots(), 1), travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	account, _ := tg.Account("ts", 1)
	setup := botSetup{
		class: &botclient.ElvenMystic,
		persona: func() botclient.Persona {
			p := botclient.DefaultPersona()
			p.Role = botclient.RoleSupport
			// No loot: the bot stays as poor as the home run's.
			p.Loot.Pickup = false
			return p
		},
		brain: func(cfg *botclient.BrainConfig) { cfg.Spots, cfg.Travel = spots, travel },
	}
	run := func() *farmer { return runWatched(t, ctx, tg, account, setup) }
	f := run()
	if lvl := levelOf(t, ctx, f); lvl > 1 {
		t.Logf("%s is level %d from an earlier run: back to 1", f.name, lvl)
		levelTo(t, ctx, gm, f, 1)
	}
	gmTeleport(t, ctx, gm, gludioLanding)
	if err := gm.Command(ctx, "recall "+f.name); err != nil {
		t.Fatal(err)
	}
	if _, err := gm.Await(ctx, EntryTimeout, charInfoOf(f.id)); err != nil {
		t.Fatalf("%s recalled to Gludio: %v", f.name, err)
	}
	waitFor(t, ctx, f.name+" in Gludio", func() bool { return within(f.bot.Status().Position, gludioLanding, 3000) })
	f.stop()
	f = run()
	t.Cleanup(func() { backToLevel1(t, gm, f) })
	waitFor(t, ctx, f.name+"'s position", func() bool { return f.bot.Status().Position != botclient.Point{} })
	if at := f.bot.Status().Position; !within(at, gludioLanding, 3000) {
		t.Fatalf("%s entered at %v, not in Gludio", f.name, at)
	}

	p := botclient.DefaultPersona().Spots
	all := dp.Spots()
	var held datapack.Spot
	waitFor(t, ctx, f.name+" claims a spot", func() bool {
		st := f.bot.Status()
		if st.Spot == "" {
			return false
		}
		i := slices.IndexFunc(all, func(s datapack.Spot) bool { return s.Maker == st.Spot })
		if i < 0 {
			t.Fatalf("%s holds %q, not a spot of the registry", f.name, st.Spot)
		}
		held = all[i]
		return true
	})
	line := math.Hypot(float64(held.Center.X-gludioLanding.X), float64(held.Center.Y-gludioLanding.Y))
	t.Logf("%s holds %s: levels %d-%d, %.0f from Gludio", f.name, held.Maker, held.MinLevel, held.MaxLevel, line)
	if !fitsAny(botclient.SpotStatus{MinLevel: held.MinLevel, MaxLevel: held.MaxLevel, AggroLevel: held.AggroLevel}, []int{1}) {
		t.Fatalf("%s holds %s, which does not fit level 1", f.name, held.Maker)
	}
	if line <= float64(p.Wander) || line > float64(p.FarWalk) {
		t.Fatalf("%s holds %s, %.0f from Gludio, not past Wander %d within FarWalk %d", f.name, held.Maker, line, p.Wander, p.FarWalk)
	}
	leash := float64(p.Leash)
	waitForBy(t, ctx, f.name+" at "+held.Maker, time.Now().Add(26*time.Minute), func() bool {
		st := f.bot.Status()
		if st.Spot != held.Maker {
			t.Fatalf("%s gave %s up for %q (walk %q, no spot %q)", f.name, held.Maker, st.Spot, st.Walk, st.NoSpot)
		}
		return math.Hypot(float64(st.Position.X-held.Center.X), float64(st.Position.Y-held.Center.Y)) <= leash
	})
	t.Logf("%s reached %s at %v", f.name, held.Maker, f.bot.Status().Position)
}
