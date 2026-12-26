package botregistry

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// wantPartUnits posts the want of units of the part by owner.
func wantPartUnits(r *botclient.StoreRegistry, owner, units int32) {
	var w botclient.WantPiece
	w.SetItem(partItem)
	w.SetUnits(units)
	w.SetPrice(500)
	r.SetWants(owner, []botclient.WantPiece{w})
}

// TestDriveReadPartUnits: the part is wanted in the units the readers' wants sum to and covered by the
// parts the bots carry (NoteHeldParts) and the finds on their way, the two of one bot counted once;
// a workshop's own report is none of the cover (its want is net of its stock), a report past HeldTTL
// counts no more, and a want of units under what is covered is none to hunt.
func TestDriveReadPartUnits(t *testing.T) {
	on := botparty.Drive{Bots: 3}
	readers := func(r *botclient.StoreRegistry) {
		driveRoster(r, 1, driveRecipe)
		driveRoster(r, 2, driveRecipe)
	}
	tests := []struct {
		name    string
		setup   func(r *botclient.StoreRegistry)
		later   time.Duration
		units   int
		covered int
	}{
		{name: "nothing held", setup: func(r *botclient.StoreRegistry) { readers(r); wantPartUnits(r, 1, 24) }, units: 24},
		{name: "two workshops want, the units add", setup: func(r *botclient.StoreRegistry) {
			readers(r)
			wantPartUnits(r, 1, 24)
			wantPartUnits(r, 2, 8)
		}, units: 32},
		{name: "a finder carries five", setup: func(r *botclient.StoreRegistry) {
			readers(r)
			wantPartUnits(r, 1, 24)
			r.NoteHeldParts(77, map[int32]int32{partItem: 5}, t0)
		}, units: 24, covered: 5},
		{name: "two finders carry parts", setup: func(r *botclient.StoreRegistry) {
			readers(r)
			wantPartUnits(r, 1, 24)
			r.NoteHeldParts(77, map[int32]int32{partItem: 5}, t0)
			r.NoteHeldParts(78, map[int32]int32{partItem: 8, 9999: 4}, t0)
		}, units: 24, covered: 13},
		{name: "a finder with a claim and a report counts once", setup: func(r *botclient.StoreRegistry) {
			readers(r)
			wantPartUnits(r, 1, 24)
			r.NoteHeldParts(77, map[int32]int32{partItem: 5}, t0)
			r.ClaimWant(77, partItem, true, time.Hour, t0)
		}, units: 24, covered: 5},
		{name: "a find with no report yet is one", setup: func(r *botclient.StoreRegistry) {
			readers(r)
			wantPartUnits(r, 1, 24)
			r.NoteHeldParts(77, map[int32]int32{partItem: 5}, t0)
			r.ClaimWant(78, partItem, true, time.Hour, t0)
		}, units: 24, covered: 6},
		{name: "a workshop's own report is none", setup: func(r *botclient.StoreRegistry) {
			readers(r)
			wantPartUnits(r, 1, 24)
			r.NoteHeldParts(1, map[int32]int32{partItem: 8}, t0)
		}, units: 24},
		{name: "a report past the TTL is none", setup: func(r *botclient.StoreRegistry) {
			readers(r)
			wantPartUnits(r, 1, 24)
			r.NoteHeldParts(77, map[int32]int32{partItem: 5}, t0)
		}, later: botclient.HeldTTL, units: 24},
		{name: "a stopped bot's report is none", setup: func(r *botclient.StoreRegistry) {
			readers(r)
			wantPartUnits(r, 1, 24)
			r.NoteHeldParts(77, map[int32]int32{partItem: 5}, t0)
			r.NoteHeldParts(77, nil, t0)
		}, units: 24},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, stores := partSource(t)
			tt.setup(stores)
			var d driveState
			d.read(src, on, t0)
			got := d.read(src, on, t0.Add(partSettle+tt.later))
			if len(got) == 0 || !got[0].Part {
				t.Fatalf("entries = %+v, want the part first", got)
			}
			if p := got[0]; p.Units != tt.units || p.Covered != tt.covered || p.Need() != tt.units-tt.covered {
				t.Fatalf("part = units %d covered %d need %d, want units %d covered %d", p.Units, p.Covered, p.Need(), tt.units, tt.covered)
			}
		})
	}
}
