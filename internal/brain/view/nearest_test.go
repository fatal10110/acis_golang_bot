package view

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func TestNearestPlayer(t *testing.T) {
	w := newWorld(t)
	for _, c := range []botclient.CharInfo{
		{ObjectID: 12, Name: "far", Pos: botclient.Point{X: 500}},
		{ObjectID: 11, Name: "near", Pos: botclient.Point{X: 100}},
		{ObjectID: 13, Name: "tie", Pos: botclient.Point{Y: 100}},
	} {
		w.Apply(c, t0)
	}
	w.Apply(botclient.NPCInfo{ObjectID: 99, NPCID: 20001, Pos: botclient.Point{X: 10}}, t0)
	any := func(int32, *botclient.Object) bool { return true }
	if got := NearestPlayer(w, t0, any); got != 11 {
		t.Errorf("the nearest player = %d, want 11 (a tie goes to the lower id, a monster is no player)", got)
	}
	var seen []int32
	got := NearestPlayer(w, t0, func(id int32, _ *botclient.Object) bool { seen = append(seen, id); return id == 12 })
	if got != 12 || len(seen) != 3 || seen[0] != 11 || seen[1] != 13 || seen[2] != 12 {
		t.Errorf("ok ran nearest first: got %d after %v, want 12 after [11 13 12]", got, seen)
	}
	if got := NearestPlayer(w, t0, func(int32, *botclient.Object) bool { return false }); got != 0 {
		t.Errorf("no player passes: got %d, want 0", got)
	}
}
