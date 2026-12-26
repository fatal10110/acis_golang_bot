package botmetrics

import "testing"

// TestMetricsSendLimitBreaches: a breach counts per bot and limit, sums in
// the snapshot with every limit listed, survives a removal, and a nil Bot or
// an unknown limit records nothing.
func TestMetricsSendLimitBreaches(t *testing.T) {
	r := NewRegistry()
	a, b := r.NewBot(), r.NewBot()
	if s := r.Collect(t0); len(s.SendLimitBreaches) != int(SendLimits) {
		t.Fatalf("limits listed = %v, want all %d at zero", s.SendLimitBreaches, SendLimits)
	}
	a.SendLimitBreach(SendBypass)
	b.SendLimitBreach(SendBypass)
	b.SendLimitBreach(SendFrames)
	b.SendLimitBreach(SendLimits)
	var none *Bot
	none.SendLimitBreach(SendEmote)
	r.Remove(b)
	got := r.Collect(t0).SendLimitBreaches
	for l := range SendLimits {
		want := map[SendLimit]uint64{SendBypass: 2, SendFrames: 1}[l]
		if got[SendLimitName(l)] != want {
			t.Errorf("%s = %d, want %d", SendLimitName(l), got[SendLimitName(l)], want)
		}
	}
}

// TestMetricsSendLimitStops: a stop counts per bot and limit apart from the
// breaches, sums in the snapshot with every limit listed, survives a removal,
// and a nil Bot or an unknown limit records nothing.
func TestMetricsSendLimitStops(t *testing.T) {
	r := NewRegistry()
	a, b := r.NewBot(), r.NewBot()
	if s := r.Collect(t0); len(s.SendLimitStops) != int(SendLimits) {
		t.Fatalf("limits listed = %v, want all %d at zero", s.SendLimitStops, SendLimits)
	}
	a.SendLimitStop(SendBypass)
	b.SendLimitStop(SendBypass)
	b.SendLimitStop(SendFrames)
	b.SendLimitStop(SendLimits)
	var none *Bot
	none.SendLimitStop(SendEmote)
	r.Remove(b)
	s := r.Collect(t0)
	for l := range SendLimits {
		want := map[SendLimit]uint64{SendBypass: 2, SendFrames: 1}[l]
		if s.SendLimitStops[SendLimitName(l)] != want {
			t.Errorf("%s = %d, want %d", SendLimitName(l), s.SendLimitStops[SendLimitName(l)], want)
		}
		if s.SendLimitBreaches[SendLimitName(l)] != 0 {
			t.Errorf("%s breaches = %d, a stop is not a breach", SendLimitName(l), s.SendLimitBreaches[SendLimitName(l)])
		}
	}
}
