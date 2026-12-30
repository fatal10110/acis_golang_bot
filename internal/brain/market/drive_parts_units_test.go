package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// partWant is the units the workshop wants of wsPart, 0 for no want.
func partWant(r *rig) int32 {
	for _, w := range r.m.wantPieces() {
		if w.Item() == wsPart {
			return w.Units()
		}
	}
	return 0
}

// storedPart makes the private warehouse known, holding n of the part.
func storedPart(n int32) func(r *rig) {
	return func(r *rig) {
		r.wh = nil
		r.useWarehouse()
		r.know(botclient.WarehouseItem{ObjectID: 701, TemplateID: wsPart, Count: n})
	}
}

// realPartHook has the market's hunt shortfall be the brain's: Spots.HuntShortfall, a plan of one
// craft over the stock carried and in the private warehouse, so a stock that holds a piece's parts no
// longer lists the part (a stub that always lists it hides that).
func (r *rig) realPartHook() {
	r.wantPartHook()
	sp := spots.New(spots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Hooks: spots.Hooks{
		WorkshopGear: r.m.d.Hooks.WorkshopGear,
		Stored: func() []botclient.WarehouseRow {
			var rows []botclient.WarehouseRow
			for _, it := range r.m.d.Warehouse.Private().Contents {
				rows = append(rows, botclient.WarehouseRow{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
			}
			return rows
		},
	}})
	r.m.d.Hooks.HuntShortfall = sp.HuntShortfall
}

// TestSpecWantPiecesPartUnits: the want of a part the drive hunts is in units (#1587): the parts of
// three pieces the stock (carried and private warehouse) does not hold, so a workshop that holds a
// piece's parts or more still wants the rest, none once it holds the three, at most what the adena
// past the workshop floor pays at the part's price, and one unit with no board.
func TestSpecWantPiecesPartUnits(t *testing.T) {
	sold := []datapack.Ingredient{{ItemID: chainX, Count: 3}}
	unsold := []datapack.Ingredient{{ItemID: wsOre, Count: 5}}
	// A second target of the same part: the pieces are the same three, not six.
	twice := func(dp *datapack.Datapack) {
		rcp := dp.Recipes[wsDearRcpA]
		rcp.Materials = []datapack.Ingredient{{ItemID: wsPart, Count: 8}, {ItemID: chainX, Count: 3}}
		dp.Recipes[wsDearRcpA] = rcp
	}
	// withAdena has the workshop carry floor + extra adena.
	withAdena := func(extra int64) func(r *rig) {
		return func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(int32(r.m.floor(needs.TierWorkshop) + extra))}}, t0)
		}
	}
	tests := []struct {
		name  string
		mats  []datapack.Ingredient
		drive bool
		edits []func(*datapack.Datapack)
		post  func(r *rig)
		want  int32
	}{
		{name: "none held: the parts of three pieces", mats: sold, drive: true, want: 24},
		{name: "part of a piece held", mats: sold, drive: true, post: storedPart(5), want: 19},
		{name: "a piece's parts held: the next two pieces' still wanted", mats: sold, drive: true, post: storedPart(8), want: 16},
		{name: "more than a piece's held", mats: sold, drive: true, post: storedPart(10), want: 14},
		{name: "all but a unit of the three pieces' parts held", mats: sold, drive: true, post: storedPart(23), want: 1},
		{name: "carried parts count as stock", mats: sold, drive: true, post: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000000), {ObjectID: 702, TemplateID: wsPart, Count: 6}}}, t0)
		}, want: 18},
		{name: "three pieces' parts held: no want", mats: sold, drive: true, post: storedPart(24)},
		{name: "the rest of the chain no merchant sells, held for a piece", mats: unsold, drive: true, post: func(r *rig) {
			r.wh = nil
			r.useWarehouse()
			r.know(ore(5))
		}, want: 24},
		{name: "the rest of the chain no merchant sells, lacking", mats: unsold, drive: true},
		{name: "two targets of the part: the pieces are three", mats: sold, drive: true, edits: []func(*datapack.Datapack){twice}, want: 24},
		{name: "adena past the floor pays five", mats: sold, drive: true, post: withAdena(5 * 500), want: 5},
		{name: "adena past the floor pays three and a half", mats: sold, drive: true, post: withAdena(1750), want: 3},
		{name: "adena past the floor pays a unit with a part", mats: sold, drive: true, post: withAdena(499), want: 1},
		{name: "no adena past the floor", mats: sold, drive: true, post: withAdena(0)},
		{name: "no drive: a material, in the units one craft lacks", mats: unsold, want: 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := partRig(t, tt.mats, tt.drive, tt.edits...)
			if tt.post != nil {
				tt.post(r)
			}
			r.realPartHook()
			if got := partWant(r); got != tt.want {
				t.Fatalf("units of the part = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestSpecNoteHeldParts: a bot that sells to workshops reports the units it carries of the drive's
// parts to the board when they change and every heldGap otherwise, the registry counts them for
// HeldTTL, a workshop reports none (its want is net of its stock) and a stopped bot takes them back.
func TestSpecNoteHeldParts(t *testing.T) {
	reg := botclient.NewStoreRegistry([]Point{{}, farTown}, nil, 5, 150)
	reg.SetDrive(&botclient.DriveBoard{Parts: []int32{wsPart}})
	carry := func(n int32) botclient.Item { return botclient.Item{ObjectID: 702, TemplateID: wsPart, Count: n} }
	r := newTradeRig(t, reg, selfID, adena(20000), carry(5), botclient.Item{ObjectID: 703, TemplateID: wsPart, Count: 3})
	held := func(at time.Time) int32 { return reg.HeldParts(at)[selfID][wsPart] }
	r.m.noteHeldParts(t0)
	if got := held(t0); got != 8 {
		t.Fatalf("held = %d, want the 8 carried over two stacks", got)
	}
	// Unchanged inside heldGap: no report, so the registry's record keeps its time.
	r.m.noteHeldParts(t0.Add(time.Minute))
	if got := held(t0.Add(botclient.HeldTTL - time.Second)); got != 8 {
		t.Fatalf("held = %d, want it kept until the TTL", got)
	}
	if got := held(t0.Add(botclient.HeldTTL)); got != 0 {
		t.Fatalf("held = %d past the TTL, want none", got)
	}
	// Renewed every heldGap while held, at once on a change.
	r.m.noteHeldParts(t0.Add(heldGap))
	if got := held(t0.Add(heldGap + botclient.HeldTTL - time.Second)); got != 8 {
		t.Fatalf("held = %d, want the report renewed after heldGap", got)
	}
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(20000), carry(5), {ObjectID: 703, TemplateID: wsPart, Count: 6}}}, t0)
	r.m.noteHeldParts(t0.Add(heldGap + time.Second))
	if got := held(t0.Add(heldGap + time.Second)); got != 11 {
		t.Fatalf("held = %d, want the changed count at once", got)
	}
	// The drive withdrawn, the report is taken back.
	reg.SetDrive(nil)
	r.m.noteHeldParts(t0.Add(heldGap + 2*time.Second))
	if got := held(t0.Add(heldGap + 2*time.Second)); got != 0 {
		t.Fatalf("held = %d with no board, want none", got)
	}
	reg.SetDrive(&botclient.DriveBoard{Parts: []int32{wsPart}})
	r.m.noteHeldParts(t0.Add(time.Hour))
	if held(t0.Add(time.Hour)) == 0 {
		t.Fatal("held none with the board back")
	}
	r.m.Stop()
	if got := held(t0.Add(time.Hour)); got != 0 {
		t.Fatalf("held = %d after the stop, want none", got)
	}
}

// TestSpecNoteHeldPartsWorkshop: a workshop reports none of the parts it carries.
func TestSpecNoteHeldPartsWorkshop(t *testing.T) {
	r := partRig(t, nil, true)
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000000), {ObjectID: 702, TemplateID: wsPart, Count: 5}}}, t0)
	r.m.noteHeldParts(t0)
	if got := r.cfg.Market.HeldParts(t0); len(got) != 0 {
		t.Fatalf("held = %v, want a workshop's stock left out", got)
	}
}

// TestSpecNoteHeldPartsKept: a bot reports only the parts it would sell: not a part its own recipe
// project keeps (the shop's keep list stands for it) nor one it demands itself, which no customer sale
// of it posts either (saleItems), so the organizer does not count them as on their way to a workshop.
func TestSpecNoteHeldPartsKept(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *tradeRig)
		want int32
	}{
		{name: "a part to sell", want: 8},
		{name: "a part the bot keeps", edit: func(r *tradeRig) { r.p.Shop.Keep = []int32{wsPart} }},
		{name: "a part the bot demands itself", edit: func(r *tradeRig) {
			var p botclient.DemandPiece
			p.SetItem(wsPart)
			r.m.pub.sent = []botclient.DemandPiece{p}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewStoreRegistry([]Point{{}, farTown}, nil, 5, 150)
			reg.SetDrive(&botclient.DriveBoard{Parts: []int32{wsPart}})
			r := newTradeRig(t, reg, selfID, adena(20000), botclient.Item{ObjectID: 702, TemplateID: wsPart, Count: 8})
			if tt.edit != nil {
				tt.edit(r)
			}
			r.m.noteHeldParts(t0)
			if got := reg.HeldParts(t0)[selfID][wsPart]; got != tt.want {
				t.Fatalf("held = %d, want %d", got, tt.want)
			}
		})
	}
}
