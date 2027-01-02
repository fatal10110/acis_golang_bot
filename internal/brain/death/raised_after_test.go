package death

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The leader back after a raised member's scroll went out hands the raised life
// that recall (#1732): it still holds the later rules (Recalling) though the cast
// has not started, so that no heal or run drops it.
func TestLeaderBackKeepsTheRecallAsked(t *testing.T) {
	r := newRig(t)
	r.joinParty(t0)
	r.hooks.FollowsHome = func(botclient.Point, time.Time) bool { return true }
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000011, TemplateID: scrollOfEscape, Count: 1}}}, t0)
	r.d.rose(t0)
	r.teleport(leaderID, botclient.Point{X: 5000}, at(time.Second))
	a, ok := r.d.Leave(at(2 * time.Second))
	if !ok || a.Item() != scrollOfEscape {
		t.Fatalf("Leave = %v %v, want the scroll read", a.Kind(), ok)
	}
	r.d.ScrollSent(a, at(2*time.Second))
	back := botclient.CharInfo{ObjectID: leaderID, Name: "Lead"}
	r.w.Apply(back, at(3*time.Second))
	r.d.Event(back, at(3*time.Second))
	if a, ok := r.d.Leave(at(4 * time.Second)); !ok || a.Item() != 0 {
		t.Errorf("Leave = %v %v with the scroll out, want a hold", a.Kind(), ok)
	}
	if !r.d.Recalling(at(4 * time.Second)) {
		t.Error("the recall asked is not under way any more")
	}
}
