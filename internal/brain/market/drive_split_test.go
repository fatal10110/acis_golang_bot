package market

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestDriveWantsSplit: on a board of both brains the workshop reads the roster the organizer counts
// (DriveBoard.Assign): the recipes go to the workshops that read the board even when present-brain
// workshops come first by owner, so every recipe asked is asked for by one that asks. Self is the
// first owner of the board's four workshops, present-brain ones may come before it.
func TestDriveWantsSplit(t *testing.T) {
	board := &botclient.DriveBoard{Asks: []botclient.DriveAsk{
		{Scroll: driveA, Recipe: 1, Level: 4, Workshops: 1, Worth: 150_000},
		{Scroll: driveB, Recipe: 2, Level: 4, Workshops: 1, Worth: 150_000},
	}}
	books := map[int32][]int32{selfID: nil, selfID + 1: nil, selfID + 2: nil, selfID + 3: nil}
	// old lists the owners of the present brain's workshops.
	tests := []struct {
		name string
		old  []int32
		want []int32
	}{
		{name: "all on the new brain: self takes the first recipe", want: []int32{driveA, driveC}},
		{name: "self is the only present-brain workshop: no recipe of the drive", old: []int32{selfID}, want: []int32{driveC}},
		{name: "self and the next one are the present brain's: the drive's first recipe is not self's", old: []int32{selfID, selfID + 1}, want: []int32{driveC}},
		{name: "the others are the present brain's: self takes the first recipe", old: []int32{selfID + 1, selfID + 2, selfID + 3}, want: []int32{driveA, driveC}},
		{name: "present-brain workshops before self: they take no slot, self takes the first recipe", old: []int32{selfID - 2, selfID - 1}, want: []int32{driveA, driveC}},
		{name: "all on the present brain: none", old: []int32{selfID - 1, selfID, selfID + 1, selfID + 2, selfID + 3}, want: []int32{driveC}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := driveRig(t, books, board)
			reg := r.cfg.Market
			for _, o := range tt.old {
				var e botclient.RosterEntry
				e.SetOwner(o)
				e.SetTown(0)
				e.SetCreateItem(4)
				reg.SetRoster(o, &e)
			}
			if got := wanted(r); !slices.Equal(got, tt.want) {
				t.Fatalf("wants = %v, want %v", got, tt.want)
			}
		})
	}
}
