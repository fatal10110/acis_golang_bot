package e2e

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// gludioLanding is where Gludio's gatekeeper lands a traveller
// (teleports.xml), in town.
var gludioLanding = botclient.Point{X: -12787, Y: 122779, Z: -3114}

// noSpotNone and noSpotRoute are Status.NoSpot for a bot with no spot of
// its level in walking reach and no trip its adena pays, and for one whose
// every far walk to a farther one passes aggressive monsters above its
// level (botclient logNoSpot, claimFar).
const (
	noSpotNone  = "no spot: none of its level in walking reach, no trip its adena pays"
	noSpotRoute = noSpotNone + ", every walk to a farther one passes aggressive monsters above its level"
)

// TestLiveTownStuck replays #905 and #915 live: a level 1 Elven Mystic
// playing support (the support preset's role), solo, with no adena, enters
// the world in Gludio, where every spot of its level lies past Wander and
// the teleport toward one (the elven village, 9,200) costs more than it
// carries. Either it claims a spot past Wander by the far walk (claimFar,
// #915), whose route passes no aggressive spot outlevelling it, and
// reaches it alive, or it stays in town and its status says why
// (Status.NoSpot): it does not walk out along a route like the one whose
// aggressive monsters killed a level 1 elf of this scenario 7,000 units
// out of Gludio (an earlier attempt at #905).
// The bot is recalled to Gludio and logged out first, so its new brain
// picks from Gludio with no spot held. It goes back to level 1 at the end.
func TestLiveTownStuck(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 28*time.Minute)
	dp, err := datapack.Load(tg.Config().Datapack)
	if err != nil {
		t.Fatal(err)
	}
	spots, travel := botclient.NewSpotRegistry(dp.Spots(), 1), travelMap(t, tg)
	gm := enterGM(t, ctx, tg)
	account, _ := tg.Account("tn", 1)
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

	waitForBy(t, ctx, f.name+" claims a far spot or says why it holds none", time.Now().Add(5*time.Minute), func() bool {
		st := f.bot.Status()
		return st.Spot != "" || st.NoSpot == noSpotNone || st.NoSpot == noSpotRoute
	})
	st := f.bot.Status()
	if st.Spot == "" {
		if !within(st.Position, gludioLanding, 3000) {
			t.Fatalf("%s at %v, not in Gludio", f.name, st.Position)
		}
		t.Logf("%s in Gludio at %v: %s", f.name, st.Position, st.NoSpot)
		return
	}
	// The far walk: it reaches the spot alive.
	var center botclient.Point
	for _, sp := range dp.Spots() {
		if sp.Maker == st.Spot {
			center = botclient.Point{X: sp.Center.X, Y: sp.Center.Y}
		}
	}
	t.Logf("%s walks from %v to %s at %v", f.name, st.Position, st.Spot, center)
	waitForBy(t, ctx, f.name+" at "+st.Spot, time.Now().Add(18*time.Minute), func() bool {
		st := f.bot.Status()
		if st.MaxHP > 0 && st.HP == 0 {
			t.Fatalf("%s died at %v on its far walk to %s", f.name, st.Position, st.Spot)
		}
		return within(st.Position, center, 2000)
	})
	t.Logf("%s reached %s at %v", f.name, st.Spot, f.bot.Status().Position)
}
