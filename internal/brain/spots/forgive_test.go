package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestForgive: pvp's karma back to 0 lifts the avoid of the spots its walks failed
// at, ends the run of failed walks and the retry wait, and leaves the spot the bot
// fell back to; a spot avoided for another cause stays avoided.
func TestForgive(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{
		farmSpot("a", 2000, 18, 22), farmSpot("b", 3000, 18, 22), farmSpot("c", 4000, 18, 22),
	}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	var failed []int
	s.Hooks().KarmaWalkFailed = func(spot int) { failed = append(failed, spot) }
	now := at(0)
	s.pickSpot(now)
	s.failedWalk(now)
	s.pickSpot(now)
	s.failedWalk(now)
	if len(failed) != 2 || !s.Avoided(failed[0], now) || !s.Avoided(failed[1], now) {
		t.Fatalf("pvp was told %v, spots avoided %v %v", failed, s.Avoided(0, now), s.Avoided(1, now))
	}
	s.visit.retryAt = now.Add(spotRetry)
	other := 2
	s.visit.avoid.Set(other, now.Add(time.Hour))
	s.pickSpot(now.Add(spotRetry))
	held := s.Farm().Held

	s.Forgive(failed)
	for _, i := range failed {
		if s.Avoided(i, now) {
			t.Errorf("spot %d is still avoided", i)
		}
	}
	if !s.Avoided(other, now) {
		t.Error("a spot avoided for another cause was forgiven")
	}
	if len(s.visit.failed) != 0 || !s.visit.retryAt.IsZero() {
		t.Errorf("the run of failed walks (%v) or the retry wait (%v) is still on", s.visit.failed, s.visit.retryAt)
	}
	if held && s.Farm().Held {
		t.Error("the spot the bot fell back to is still held")
	}
}
