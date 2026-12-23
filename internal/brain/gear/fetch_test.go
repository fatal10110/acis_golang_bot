package gear

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	keeper    = int32(30050)
	keeperObj = int32(0x20000099)
)

// fetchRig is setRig (the STR and evasion sets, a deadly and a harmless spot) with the sets'
// weights, a warehouse keeper in sight, a warehouse of the gear's own and the bot wearing the
// evasion set, the STR set stored (stored: its two pieces, known), 50000 of 100000 loaded.
func fetchRig(t *testing.T, known bool) *rig {
	t.Helper()
	dp := datapackOf()
	dp.BuyLists[0].Products = nil
	for _, id := range []int32{strChest, strLegs, evaChest, evaLegs} {
		dp.BuyLists[0].Products = append(dp.BuyLists[0].Products, datapack.Product{ItemID: id, Price: 2000})
	}
	dp.BuyLists[0].Products = append(dp.BuyLists[0].Products, datapack.Product{ItemID: scrollOfEscape, Price: 100})
	for id, weight := range map[int32]int32{strChest: 8000, strLegs: 4000, evaChest: 7000, evaLegs: 3500} {
		it := dp.Items[id]
		it.Weight = weight
		dp.Items[id] = it
	}
	dp.NPCs[keeper] = datapack.NPC{ID: keeper, Type: "WarehouseKeeper"}
	dp.Spawnlist.Makers[0].Spawns = append(dp.Spawnlist.Makers[0].Spawns, datapack.Spawn{NPCID: keeper, Positions: []datapack.Position{{X: 300}}})
	r := newRigDP(t, dp, fighter, fighterClass, wear(511, evaChest), wear(512, evaLegs), adena(5000))
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		spotHarmless: {Maker: "harmless", Monsters: []datapack.Mob{spotMob(90001, 0, 6)}},
		spotDeadly:   {Maker: "deadly", Monsters: []datapack.Mob{spotMob(90002, 400, 4), spotMob(90003, 300, 2)}},
	}, 1)
	r.p.Warehouse.Reach = 8000
	r.w.Self.Load, r.w.Self.MaxLoad = 50000, 100000
	r.w.Apply(botclient.NPCInfo{ObjectID: keeperObj, NPCID: keeper, Pos: Point{X: 300}}, t0)
	r.wh = warehouse.New(warehouse.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	r.hook.Warehouse = func() botclient.WarehouseStatus {
		if !known {
			return botclient.WarehouseStatus{}
		}
		return botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{
			{ObjectID: 901, TemplateID: strChest, Count: 1}, {ObjectID: 902, TemplateID: strLegs, Count: 1},
		}}
	}
	r.rebuild()
	return r
}

// TestSetFetchRows holds the withdrawal's rows: the stored pieces of the set the bot's spot
// would have it wear, none for a spot the worn set suits, with no spot, or past the
// half-speed band.
func TestSetFetchRows(t *testing.T) {
	fetch := []botclient.WarehouseRow{{TemplateID: strChest, Count: 1, Object: 901}, {TemplateID: strLegs, Count: 1, Object: 902}}
	tests := []struct {
		name string
		spot int // the index of the spot farmed, -1 for none
		edit func(r *rig)
		want []botclient.WarehouseRow
	}{
		{name: "harmless spot", spot: spotHarmless, want: fetch},
		{name: "deadly spot", spot: spotDeadly},
		{name: "no spot farmed yet", spot: -1},
		{name: "too heavy", spot: spotHarmless, edit: func(r *rig) { r.w.Self.Load = 60000 }},
		{name: "the persona does not equip", spot: spotHarmless, edit: func(r *rig) { r.p.Gear.Equip = false }},
		{name: "the weight limit unknown", spot: spotHarmless, edit: func(r *rig) { r.w.Self.MaxLoad = 0 }, want: fetch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fetchRig(t, true)
			r.g.spot = tt.spot + 1
			if tt.edit != nil {
				tt.edit(r)
			}
			got := r.g.setFetchRows()
			slices.SortFunc(got, func(x, y botclient.WarehouseRow) int { return int(x.Object - y.Object) })
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("rows %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestQueueSetFetch holds the queue: the withdrawal starts as the set source once an arrival
// made it due, a look comes first while the warehouse is unknown, and whatever the answer the
// arrival's due flag is spent.
func TestQueueSetFetch(t *testing.T) {
	now := t0.Add(time.Hour)
	tests := []struct {
		name       string
		spot       int
		known      bool
		due        bool
		looked     bool
		running    bool
		dueLeft    bool
		lookedLeft bool
	}{
		{name: "harmless spot", spot: spotHarmless, known: true, due: true, running: true},
		{name: "deadly spot", spot: spotDeadly, known: true, due: true},
		{name: "no spot farmed yet", spot: -1, known: true, due: true},
		{name: "not due", spot: spotHarmless, known: true},
		{name: "warehouse unknown: a look first", spot: spotHarmless, due: true, running: true, dueLeft: true, lookedLeft: true},
		{name: "warehouse unknown, looked", spot: spotHarmless, due: true, looked: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fetchRig(t, tt.known)
			r.g.spot = tt.spot + 1
			if tt.due {
				r.g.Arrival()
			}
			r.g.run.fetchLooked = tt.looked
			r.g.QueueSetFetch(now)
			if r.wh.Running() != tt.running || tt.running && r.wh.From() != warehouse.SourceSet {
				t.Errorf("running %v from %v, want running %v from the set source", r.wh.Running(), r.wh.From(), tt.running)
			}
			if r.g.run.fetchDue != tt.dueLeft || r.g.run.fetchLooked != tt.lookedLeft {
				t.Errorf("due %v looked %v, want %v and %v", r.g.run.fetchDue, r.g.run.fetchLooked, tt.dueLeft, tt.lookedLeft)
			}
		})
	}
}

// TestQueueSetFetchHolds holds the gates of the queue: nothing starts while a request runs and
// the arrival's due flag waits for it, and an unlinked keeper's answer arms the withdrawal and
// queues it again.
func TestQueueSetFetchHolds(t *testing.T) {
	now := t0.Add(time.Hour)
	r := fetchRig(t, true)
	r.g.spot = spotHarmless + 1
	r.g.Arrival()
	r.g.QueueSetFetch(now)
	if !r.wh.Running() || r.wh.From() != warehouse.SourceSet {
		t.Fatal("the withdrawal did not start")
	}
	r.g.Arrival()
	r.g.QueueSetFetch(now)
	if !r.g.run.fetchDue {
		t.Error("the due flag was spent while a request ran")
	}

	u := fetchRig(t, true)
	u.g.spot = spotHarmless + 1
	u.g.run.fetchLooked = true
	u.g.Unlinked(now)
	if !u.wh.Running() || u.wh.From() != warehouse.SourceSet || u.g.run.fetchLooked {
		t.Errorf("after an unlinked keeper: running %v from %v looked %v, want the withdrawal queued again", u.wh.Running(), u.wh.From(), u.g.run.fetchLooked)
	}
}
