package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// The drive's scrolls: A and B recipes of the drive, C one of no drive.
const (
	driveA int32 = 5001
	driveB int32 = 5002
	driveC int32 = 5003
)

// driveRig is a workshop (selfID, owner 1) on a board of three more workshops, owners above it, each
// holding the book given, that hunts the scrolls A, B and C as its targets with the drive's board
// published as given; nil publishes none.
func driveRig(t *testing.T, books map[int32][]int32, board *botclient.DriveBoard, carried ...botclient.Item) *rig {
	t.Helper()
	r := newRig(t, nil, append([]botclient.Item{adena(2_000_000)}, carried...)...)
	r.m.d.Now = func() time.Time { return t0 }
	reg := botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
	r.cfg.Market = reg
	for owner, book := range books {
		var e botclient.RosterEntry
		e.SetOwner(owner)
		e.SetTown(0)
		e.SetCreateItem(4)
		e.SetReadsDrive(true)
		e.SetBook(book)
		reg.SetRoster(owner, &e)
	}
	r.m.d.Hooks.HuntScrolls = func() []craftplan.Target {
		return []craftplan.Target{{Scroll: driveA, Value: 300_000}, {Scroll: driveB, Value: 300_000}, {Scroll: driveC, Value: 300_000}}
	}
	reg.SetDrive(board)
	return r
}

func wanted(r *rig) []int32 {
	var out []int32
	for _, w := range r.m.wantPieces() {
		out = append(out, w.Item())
	}
	return out
}

// TestDriveWantsAssigned: with the drive's board published a workshop asks only for the recipe of the
// drive it is assigned (the workshops that lack it, by owner, each one recipe), so the workshops ask
// for different ones; a scroll the drive does not manage is asked for as before, and a recipe the
// workshop is assigned that its own targets do not name is added at the board's worth, capped; with no
// board nothing is held back.
func TestDriveWantsAssigned(t *testing.T) {
	asks := func(a, b int) *botclient.DriveBoard {
		return &botclient.DriveBoard{Asks: []botclient.DriveAsk{
			{Scroll: driveA, Recipe: 1, Level: 4, Workshops: a, Worth: 150_000},
			{Scroll: driveB, Recipe: 2, Level: 4, Workshops: b, Worth: 150_000},
		}}
	}
	// The workshops, by owner: self first, then three more.
	books := func(selfBook ...int32) map[int32][]int32 {
		return map[int32][]int32{selfID: selfBook, selfID + 1: nil, selfID + 2: nil, selfID + 3: nil}
	}
	tests := []struct {
		name  string
		books map[int32][]int32
		board *botclient.DriveBoard
		items []botclient.Item
		want  []int32
	}{
		{name: "no board: every scroll", books: books(), want: []int32{driveA, driveB, driveC}},
		{name: "assigned the first recipe", books: books(), board: asks(1, 1), want: []int32{driveA, driveC}},
		{name: "the first recipe's workshops are taken: the second", books: books(), board: asks(0, 1), want: []int32{driveB, driveC}},
		{name: "a workshop that knows the first is asked the second", books: books(1), board: asks(1, 1), want: []int32{driveB, driveC}},
		{name: "not on the board's roster: none of the drive's", books: map[int32][]int32{selfID + 1: nil}, board: asks(1, 1), want: []int32{driveC}},
		{name: "a recipe the board has no target for", books: books(), board: &botclient.DriveBoard{Asks: []botclient.DriveAsk{{Scroll: 5009, Recipe: 9, Level: 4, Workshops: 1, Worth: 4_000_000}}}, want: []int32{driveA, driveB, driveC, 5009}},
		{
			name: "already carrying the scroll it is assigned", books: books(), items: []botclient.Item{{ObjectID: 301, TemplateID: 5009, Count: 1}},
			board: &botclient.DriveBoard{Asks: []botclient.DriveAsk{{Scroll: 5009, Recipe: 9, Level: 4, Workshops: 1, Worth: 1}}}, want: []int32{driveA, driveB, driveC},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := driveRig(t, tt.books, tt.board, tt.items...)
			if got := wanted(r); !slices.Equal(got, tt.want) {
				t.Fatalf("wants = %v, want %v", got, tt.want)
			}
		})
	}
	// The added scroll's price is the board's worth under the persona's cap.
	r := driveRig(t, books(), &botclient.DriveBoard{Asks: []botclient.DriveAsk{{Scroll: 5009, Recipe: 9, Level: 4, Workshops: 1, Worth: 4_000_000}}})
	for _, w := range r.m.wantPieces() {
		if w.Item() == 5009 && w.Price() != r.p.Spots.RecipeValueMax {
			t.Errorf("price of the assigned scroll = %d, want the cap %d", w.Price(), r.p.Spots.RecipeValueMax)
		}
	}
}

// TestDriveWantsDiffer: every workshop of the board, reading the same board, takes a different recipe
// of the drive: the assignment is the board's, not the workshop's.
func TestDriveWantsDiffer(t *testing.T) {
	b := &botclient.DriveBoard{Asks: []botclient.DriveAsk{
		{Scroll: driveA, Recipe: 1, Level: 4, Workshops: 1}, {Scroll: driveB, Recipe: 2, Level: 4, Workshops: 2},
	}}
	var roster []botclient.RosterEntry
	for _, o := range []int32{9, 3, 7, 5, 1} {
		var e botclient.RosterEntry
		e.SetOwner(o)
		e.SetReadsDrive(true)
		// Owner 1 is first in line but its Create Item (3) crafts no level 4 recipe.
		e.SetCreateItem(4)
		if o == 1 {
			e.SetCreateItem(3)
		}
		roster = append(roster, e)
	}
	got := b.Assign(roster)
	want := map[int32]int32{3: driveA, 5: driveB, 7: driveB}
	if len(got) != len(want) {
		t.Fatalf("assignment = %v, want %v", got, want)
	}
	for o, s := range want {
		if got[o] != s {
			t.Errorf("owner %d asks %d, want %d (%v)", o, got[o], s, got)
		}
	}
}

// TestDriveNoteHeld: a bot reports the recipe scrolls it holds to the board when they change and
// every heldGap otherwise, the registry counts them for HeldTTL, and a stopped bot takes them back.
func TestDriveNoteHeld(t *testing.T) {
	r := driveRig(t, map[int32][]int32{selfID: nil}, nil)
	reg := r.cfg.Market
	r.m.NoteHeld(map[int32]bool{driveA: true}, t0)
	if got := reg.HeldScrolls(t0); got[driveA] != 1 {
		t.Fatalf("held = %v, want the scroll A", got)
	}
	// Unchanged inside heldGap: no report, so the registry's record keeps its time.
	r.m.NoteHeld(map[int32]bool{driveA: true}, t0.Add(time.Minute))
	if got := reg.HeldScrolls(t0.Add(botclient.HeldTTL - time.Second)); got[driveA] != 1 {
		t.Fatalf("held = %v, want it kept until the TTL", got)
	}
	if got := reg.HeldScrolls(t0.Add(botclient.HeldTTL)); len(got) != 0 {
		t.Fatalf("held = %v past the TTL, want none", got)
	}
	r.m.NoteHeld(map[int32]bool{driveA: true}, t0.Add(botclient.HeldTTL))
	r.m.NoteHeld(map[int32]bool{driveA: true, driveB: true}, t0.Add(botclient.HeldTTL+time.Second))
	if got := reg.HeldScrolls(t0.Add(botclient.HeldTTL + time.Second)); got[driveA] != 1 || got[driveB] != 1 {
		t.Fatalf("held = %v, want both after a change", got)
	}
	r.m.NoteHeld(nil, t0.Add(botclient.HeldTTL+2*time.Second))
	if got := reg.HeldScrolls(t0.Add(botclient.HeldTTL + 2*time.Second)); len(got) != 0 {
		t.Fatalf("held = %v after the bot holds none, want none", got)
	}
	r.m.NoteHeld(map[int32]bool{driveA: true}, t0.Add(time.Hour))
	r.m.Stop()
	if got := reg.HeldScrolls(t0.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("held = %v after the bot stopped, want none", got)
	}
}

// TestDriveHuntPredicate: a hunt is the drive's when an item of it is a recipe of the board, whatever
// the watch list holds (it moves on while a party hunts): the claim of its spot is then judged by the
// reading of the neighbors too; with no board, or a demand party's other hunt, it is not.
func TestDriveHuntPredicate(t *testing.T) {
	board := &botclient.DriveBoard{Asks: []botclient.DriveAsk{{Scroll: driveA, Workshops: 1}}, Watch: []int32{partyNPC}}
	tests := []struct {
		name  string
		board *botclient.DriveBoard
		hunt  botclient.PartyHunt
		want  bool
	}{
		{name: "the drive's", board: board, hunt: botclient.PartyHunt{NPC: partyNPC, Items: []int32{driveA}}, want: true},
		{name: "no board", hunt: botclient.PartyHunt{NPC: partyNPC, Items: []int32{driveA}}},
		{name: "a monster the watch list lacks", board: board, hunt: botclient.PartyHunt{NPC: partyNPC + 1, Items: []int32{driveA}}, want: true},
		{name: "another item", board: board, hunt: botclient.PartyHunt{NPC: partyNPC, Items: []int32{driveC}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := driveRig(t, nil, tt.board)
			if got := r.m.driveHunt(&tt.hunt); got != tt.want {
				t.Fatalf("driveHunt = %v, want %v", got, tt.want)
			}
		})
	}
}
