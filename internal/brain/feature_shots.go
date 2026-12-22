package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// The shots feature's entry (docs/new-brain.md section 1): rule "shots" in the
// play table, the send hook "shotSent" (the requests the bot made, for the retry
// and for the templates it turned off) and the handler "shotEnabled" (the server's
// answer that enables a template). It sets usemeter's Hooks.Shots, the weapons the
// shots are bought for with the shot items that charge each and the one it buys,
// read at call time. The features above (shop, gear, market, supplytrip) call
// shots' exports down; the hooks of shots they set are Hooks.NextWeapon,
// Hooks.MarketPrices and Hooks.FallsBack.

func init() {
	register(featureEntry{place: "shots", feature: botclient.FeatureShots, tags: []string{"shots"}, wire: wireShots})
}

func wireShots(b *Brain) {
	m := peek[*usemeter.Meter](b, "usemeter")
	s := valueOf(b, "shots", func() *shots.Shots {
		return shots.New(shots.Deps{World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Meter: m})
	})
	if h := m.Hooks(); h != nil {
		h.Shots = s.Meter
	}
	b.supplyRule(botclient.FeatureShots, "shots", rule{run: s.Rule})
	b.supplySent("shotSent", []botclient.ActionKind{botclient.ActAutoShot, botclient.ActAutoShotOff}, s.Sent)
	handleKind(b, "shotEnabled", func(e botclient.ExAutoSoulShot, _ time.Time) { s.Enabled(e) })
}
