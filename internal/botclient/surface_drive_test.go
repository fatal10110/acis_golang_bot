package botclient

import (
	"slices"
	"testing"
)

// driveWorkshop is a roster entry of owner at Create Item 4 with book; reads says whether the workshop
// reads the drive's board (the new brain's does).
func driveWorkshop(owner int32, reads bool, book ...int32) RosterEntry {
	return RosterEntry{owner: owner, createItem: 4, book: book, readsDrive: reads}
}

// TestDriveAssignSplit: the drive gives a recipe only to a workshop that reads its board, so a recipe
// is never assigned to a present-brain workshop (it never asks for it) and every asked recipe goes to
// an asker, at most as many as the askers there are. The present-brain workshops have the lowest
// owners, so an assignment that ignores the brain gives them the first slots.
func TestDriveAssignSplit(t *testing.T) {
	b := &DriveBoard{Asks: []DriveAsk{
		{Scroll: 11, Recipe: 1, Level: 4, Workshops: 2},
		{Scroll: 12, Recipe: 2, Level: 4, Workshops: 2},
	}}
	tests := []struct {
		name   string
		roster []RosterEntry
		want   map[int32]int32
	}{
		{
			name: "all on the new brain",
			roster: []RosterEntry{
				driveWorkshop(5, true), driveWorkshop(1, true), driveWorkshop(4, true), driveWorkshop(2, true), driveWorkshop(3, true),
			},
			want: map[int32]int32{1: 11, 2: 11, 3: 12, 4: 12},
		},
		{
			name: "mixed: the present brain's workshops have the lowest owners",
			roster: []RosterEntry{
				driveWorkshop(1, false), driveWorkshop(2, false), driveWorkshop(3, true), driveWorkshop(4, true),
				driveWorkshop(5, true), driveWorkshop(6, false), driveWorkshop(7, true),
			},
			want: map[int32]int32{3: 11, 4: 11, 5: 12, 7: 12},
		},
		{
			name: "mixed: fewer askers than asked",
			roster: []RosterEntry{
				driveWorkshop(1, false), driveWorkshop(2, true), driveWorkshop(3, false), driveWorkshop(4, true),
			},
			want: map[int32]int32{2: 11, 4: 11},
		},
		{
			name: "mixed: an asker that knows the recipe is skipped, a present-brain one that lacks it is not an asker",
			roster: []RosterEntry{
				driveWorkshop(1, false), driveWorkshop(2, true, 1), driveWorkshop(3, true),
			},
			want: map[int32]int32{2: 12, 3: 11},
		},
		{
			name:   "all on the present brain",
			roster: []RosterEntry{driveWorkshop(1, false), driveWorkshop(2, false), driveWorkshop(3, false)},
			want:   map[int32]int32{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := b.Assign(tt.roster)
			if len(got) != len(tt.want) {
				t.Fatalf("assignment = %v, want %v", got, tt.want)
			}
			for o, s := range tt.want {
				if got[o] != s {
					t.Errorf("owner %d asks %d, want %d (%v)", o, got[o], s, got)
				}
			}
		})
	}
}

// TestRosterReadsDriveRepublishes: the flag is part of the entry's head, so an entry that differs only
// in it replaces the stored one (a workshop that reads the board after it did not is seen to).
func TestRosterReadsDriveRepublishes(t *testing.T) {
	r := NewStoreRegistry([]Point{{}}, nil, 5, 150)
	old := driveWorkshop(3, false)
	r.SetRoster(3, &old)
	asking := driveWorkshop(3, true)
	r.SetRoster(3, &asking)
	v, _ := r.Snapshot(0, t0)
	if got := v.Roster(); len(got) != 1 || !got[0].ReadsDrive() {
		t.Fatalf("roster %+v, want the entry that reads the drive's board", got)
	}
	if !slices.Equal(asking.Book(), old.Book()) || old.same(&asking) {
		t.Fatalf("entries %+v and %+v, want the same but for the flag, and not the same entry", old, asking)
	}
}
