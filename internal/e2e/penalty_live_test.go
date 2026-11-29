package e2e

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// liftFarmerPenalty has the running farmer f lift the death penalty
// earlier runs left its pinned character (#812): a death to a monster
// raises it on the server's chance roll even without karma
// (RaiseDeathPenaltyLevel, character_deathpenalty.go), so a kit farm's
// character carries the levels of every earlier run's deaths, and with
// its stats lowered it fits fewer spots than the scenario plans for (a
// dwarven fighter at level 7 and penalty 3 earned at a spot that killed
// it, then held none). The GM tops f up to one Scroll: Recovery of its
// level's band per penalty level (gmTopUp), and the bot reads them itself
// (ruleRecover, one per the scroll's reuse) until its status shows level
// 0. Call it once f is at the scenario's level: the band is its level's.
func liftFarmerPenalty(t *testing.T, ctx context.Context, gm *GMClient, f *farmer) {
	t.Helper()
	st := f.bot.Status()
	if st.DeathPenalty == 0 {
		return
	}
	scroll := botclient.RecoveryScroll(st.Level)
	gmTopUp(t, ctx, gm, f, scroll, st.DeathPenalty)
	untilBy(t, ctx, f.name+"'s death penalty lifted", time.Now().Add(stepBound), func() string {
		if p := f.bot.Status().DeathPenalty; p > 0 {
			return fmt.Sprintf("death penalty level %d, carries %d Scrolls: Recovery %d", p, f.carries(scroll), scroll)
		}
		return ""
	})
	t.Logf("%s read Scrolls: Recovery %d: death penalty level %d lifted to 0", f.name, scroll, st.DeathPenalty)
}
