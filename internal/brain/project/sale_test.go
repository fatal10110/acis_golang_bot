package project

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The workshops of the sale: owners of the board, the bot's own town is town 0.
const (
	shopA = int32(0x7001)
	shopB = int32(0x7002)
)

// board makes sure the bot has a market board with two towns, 20000 apart.
func (r *rig) board() *botclient.StoreRegistry {
	r.t.Helper()
	if r.cfg.Market == nil {
		r.cfg.Market = botclient.NewStoreRegistry([]Point{{}, {X: 20000}}, nil, 5, 150)
	}
	return r.cfg.Market
}

// rosterOf puts a roster entry (a workshop with no store open) on the board.
func (r *rig) rosterOf(owner int32, town int, createItem int32, book, skip []int32) {
	var e botclient.RosterEntry
	e.SetTown(town)
	e.SetCreateItem(createItem)
	e.SetBook(book)
	e.SetSkip(skip)
	r.board().SetRoster(owner, &e)
}

// shotsOn gives the project the shots feature (the shot table), as the entry's peek does.
func (r *rig) shotsOn() {
	r.pj.d.Shots = shots.New(shots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
}

// armPost is a visit to town with its post armed (the trade's Arrived).
func (r *rig) armPost() { r.tr.Arrived() }

// TestSaleScrolls are the carried scrolls the sale takes: those of a graded product with a price, a shot
// recipe's first, then the lowest template; not the open project's own.
func TestSaleScrolls(t *testing.T) {
	items := []botclient.Item{adena(5000), scrollOf(10, scMid), scrollOf(11, scShot), scrollOf(12, scProd), scrollOf(13, scShirt)}
	t.Run("a shot recipe first, then the lowest", func(t *testing.T) {
		r := newRig(t, nil, nil, items...)
		r.shotsOn()
		if got, want := r.pj.saleScrolls(), []int32{scShot, scShirt, scProd, scMid}; !slices.Equal(got, want) {
			t.Fatalf("saleScrolls %v, want %v", got, want)
		}
	})
	t.Run("no shot table", func(t *testing.T) {
		r := newRig(t, nil, nil, items...)
		if got, want := r.pj.saleScrolls(), []int32{scShirt, scProd, scMid, scShot}; !slices.Equal(got, want) {
			t.Fatalf("saleScrolls %v, want %v: with no shot table every scroll is the lowest first", got, want)
		}
	})
	t.Run("the project's scroll stays", func(t *testing.T) {
		r := open(t, rProd, prod, nil, items...)
		if got := r.pj.saleScrolls(); slices.Contains(got, scProd) {
			t.Fatalf("saleScrolls %v hold the open project's scroll", got)
		}
	})
	t.Run("a scroll with a count of none or a repeat", func(t *testing.T) {
		r := newRig(t, nil, nil, adena(5000), stack(10, scMid, 0), scrollOf(11, scProd), scrollOf(12, scProd))
		if got, want := r.pj.saleScrolls(), []int32{scProd}; !slices.Equal(got, want) {
			t.Fatalf("saleScrolls %v, want %v", got, want)
		}
	})
	t.Run("the grade under SellGrade", func(t *testing.T) {
		r := newRig(t, nil, func(p *botclient.Persona) { p.Project.SellGrade = 2 }, items...)
		if got := r.pj.saleScrolls(); len(got) != 0 {
			t.Fatalf("saleScrolls %v, want none: every product is D grade", got)
		}
	})
}

// TestBoolCmp orders false before true.
func TestBoolCmp(t *testing.T) {
	if boolCmp(false, true) != -1 || boolCmp(true, false) != 1 || boolCmp(true, true) != 0 || boolCmp(false, false) != 0 {
		t.Fatal("boolCmp does not order false before true")
	}
}

// TestPostScrollSale is the sale's post: the workshops named, the price, the wait.
func TestPostScrollSale(t *testing.T) {
	scroll := []botclient.Item{adena(5000), scrollOf(10, scMid)}
	tests := []struct {
		name   string
		items  []botclient.Item
		mod    func(*botclient.Persona)
		setup  func(r *rig)
		unarm  bool
		posted bool
		price  int32
		away   bool
	}{
		{name: "a workshop of the town", items: scroll, setup: func(r *rig) { r.workshop(shopA, 100, 1, rShirt) }, posted: true, price: 40000},
		{name: "a workshop of no level", items: scroll, setup: func(r *rig) { r.workshop(shopA, 100, 0, rShirt) }},
		{name: "a workshop that holds the recipe", items: scroll, setup: func(r *rig) { r.workshop(shopA, 100, 1, rMid) }},
		{name: "a workshop of the bot", items: scroll, setup: func(r *rig) { r.workshop(selfID, 100, 1, rShirt) }},
		{name: "a workshop of another town", items: scroll, setup: func(r *rig) { r.workshop(shopA, 20100, 1, rShirt) }},
		{name: "a roster workshop with no store", items: scroll, setup: func(r *rig) { r.rosterOf(shopA, 0, 1, nil, nil) }, posted: true, price: 40000, away: true},
		{name: "a roster workshop holding the recipe", items: scroll, setup: func(r *rig) { r.rosterOf(shopA, 0, 1, []int32{rMid}, nil) }},
		{name: "a roster workshop skipping the scroll", items: scroll, setup: func(r *rig) { r.rosterOf(shopA, 0, 1, nil, []int32{scMid}) }},
		{name: "a listed workshop skipping the scroll", items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.rosterOf(shopA, 0, 1, nil, []int32{scMid})
		}},
		{name: "a roster workshop of another town", items: scroll, setup: func(r *rig) { r.rosterOf(shopA, 1, 1, nil, nil) }},
		{name: "a level two recipe, a workshop two levels short", items: []botclient.Item{adena(5000), scrollOf(10, scProd)}, setup: func(r *rig) { r.workshop(shopA, 100, 0, rShirt) }},
		{name: "a workshop that wants the scroll", items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		}, posted: true, price: 55000},
		{name: "the higher want's workshop only", items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.workshop(shopB, 1500, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
			r.board().SetWants(shopB, []botclient.WantPiece{want(scMid, 60000)})
		}, posted: true, price: 60000},
		{name: "a want of a roster workshop", items: scroll, setup: func(r *rig) {
			r.rosterOf(shopA, 0, 1, nil, nil)
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		}, posted: true, price: 55000, away: true},
		{name: "the want of a workshop the post does not name", items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.board().SetWants(shopB, []botclient.WantPiece{want(scMid, 99000)})
		}, posted: true, price: 40000},
		{name: "a roster workshop whose listing is in another town", items: scroll, setup: func(r *rig) {
			r.rosterOf(shopA, 0, 1, nil, nil)
			r.workshop(shopA, 20100, 1, rMid)
		}, posted: true, price: 40000, away: true},
		{name: "the want of a roster workshop whose listing is in another town", items: scroll, setup: func(r *rig) {
			r.rosterOf(shopA, 0, 1, nil, nil)
			r.workshop(shopA, 20100, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		}, posted: true, price: 55000, away: true},
		{name: "outside every board town", items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: -200000}, Fast: true}, t0)
		}},
		{name: "the post not armed", items: scroll, unarm: true, setup: func(r *rig) { r.workshop(shopA, 100, 1, rShirt) }},
		{name: "no scroll carried", items: []botclient.Item{adena(5000)}, setup: func(r *rig) { r.workshop(shopA, 100, 1, rShirt) }},
		{name: "the sale off", items: scroll, mod: func(p *botclient.Persona) { p.Project.SellScrolls = false }, setup: func(r *rig) { r.workshop(shopA, 100, 1, rShirt) }},
		{name: "no board", items: scroll, setup: func(r *rig) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, tt.mod, tt.items...)
			tt.setup(r)
			if !tt.unarm {
				r.armPost()
			}
			now := at(time.Minute)
			if got := r.pj.PostScrollSale(now); got != tt.posted {
				t.Fatalf("PostScrollSale = %v, want %v", got, tt.posted)
			}
			if !tt.posted {
				return
			}
			h := r.tr.Hand()
			if h.Post || h.Sale != scMid || h.Price != tt.price || h.ID == 0 {
				t.Fatalf("hand-over run post %v sale %d price %d id %d, want a spent post of %d at %d", h.Post, h.Sale, h.Price, h.ID, scMid, tt.price)
			}
			got := r.mk.Board(now).Handovers()
			if len(got) != 1 || got[0].Recipe() != rMid || got[0].Price() != tt.price {
				t.Fatalf("board hand-overs %v, want one of recipe %d at %d", got, rMid, tt.price)
			}
			if !r.logged("recipe scroll sale posted", `"away":`+map[bool]string{true: "true", false: "false"}[tt.away]) {
				t.Errorf("the post's log does not say away %v", tt.away)
			}
			// The wait: a workshop out of its store waits the longer roster window.
			wait := botclient.HandoverPostTTL
			if tt.away {
				wait = botclient.SaleRosterTTL
			}
			if r.mk.Board(now.Add(wait-time.Second)).Handovers() == nil {
				t.Errorf("the post is gone before its %v window", wait)
			}
			if wait != botclient.HandoverPostTTL && len(r.mk.Board(now.Add(botclient.HandoverPostTTL+time.Second)).Handovers()) == 0 {
				t.Error("a post naming a workshop with no store waits only the ordinary window")
			}
		})
	}
}

// want is a want of units of item at price.
func want(item int32, price int64) botclient.WantPiece {
	var w botclient.WantPiece
	w.SetItem(item)
	w.SetPrice(price)
	return w
}

// TestPostScrollSaleSkipsTheRefused is that a scroll no workshop takes never keeps another from its sale:
// the shot recipe's scroll goes first but a workshop that holds its recipe passes to the next.
func TestPostScrollSaleSkipsTheRefused(t *testing.T) {
	r := newRig(t, nil, nil, adena(5000), scrollOf(10, scShot), scrollOf(11, scMid))
	r.shotsOn()
	r.workshop(shopA, 100, 1, rShot)
	r.armPost()
	if !r.pj.PostScrollSale(at(time.Minute)) || r.tr.Hand().Sale != scMid {
		t.Fatalf("sale %d, want the scroll a workshop takes after the shot recipe's no one does", r.tr.Hand().Sale)
	}
	r2 := newRig(t, nil, nil, adena(5000), scrollOf(10, scShot), scrollOf(11, scMid))
	r2.shotsOn()
	r2.workshop(shopA, 100, 1, rShirt)
	r2.armPost()
	if !r2.pj.PostScrollSale(at(time.Minute)) || r2.tr.Hand().Sale != scShot {
		t.Fatalf("sale %d, want the shot recipe's first", r2.tr.Hand().Sale)
	}
}

// TestHandoverOrder puts a shot recipe's sale before the board's others while the book holds no shot
// recipe; the board's order otherwise.
func TestHandoverOrder(t *testing.T) {
	post := func(r *rig, customer, recipe, price int32) {
		r.board().PostHandover(customer, recipe, 0, []int32{shopA}, price, t0)
	}
	posted := func(r *rig) []Handover { return r.mk.Board(t0).Handovers() }
	recipes := func(hs []Handover) []int32 {
		var out []int32
		for _, h := range hs {
			out = append(out, h.Recipe())
		}
		return out
	}
	build := func(t *testing.T) *rig {
		r := newRig(t, nil, nil, adena(5000))
		r.shotsOn()
		post(r, 0x100, rShirt, 9000)
		post(r, 0x101, rShot, 60000)
		post(r, 0x102, rMid, 40000)
		return r
	}
	t.Run("the book holds no shot recipe", func(t *testing.T) {
		r := build(t)
		hs := posted(r)
		if got := recipes(r.pj.HandoverOrder(hs)); got[0] != rShot || len(got) != 3 {
			t.Fatalf("order %v, want the shot recipe's sale first", got)
		}
	})
	t.Run("the rest keep the board's order", func(t *testing.T) {
		r := build(t)
		hs := posted(r)
		var rest []int32
		for _, id := range recipes(hs) {
			if id != rShot {
				rest = append(rest, id)
			}
		}
		if got := recipes(r.pj.HandoverOrder(hs))[1:]; !slices.Equal(got, rest) {
			t.Fatalf("rest %v, want the board's %v", got, rest)
		}
	})
	t.Run("the board's slice stays", func(t *testing.T) {
		r := build(t)
		hs := posted(r)
		before := recipes(hs)
		r.pj.HandoverOrder(hs)
		if !slices.Equal(recipes(hs), before) {
			t.Fatal("HandoverOrder reordered the board's own slice")
		}
	})
	t.Run("the book holds a shot recipe", func(t *testing.T) {
		r := build(t)
		r.w.Recipes.Dwarven = []int32{rShot}
		hs := posted(r)
		if got := recipes(r.pj.HandoverOrder(hs)); !slices.Equal(got, recipes(hs)) {
			t.Fatalf("order %v, want the board's %v", got, recipes(hs))
		}
	})
	t.Run("the common book holds one", func(t *testing.T) {
		r := build(t)
		r.w.Recipes.Common = []int32{rShot}
		hs := posted(r)
		if got := recipes(r.pj.HandoverOrder(hs)); !slices.Equal(got, recipes(hs)) {
			t.Fatalf("order %v, want the board's %v", got, recipes(hs))
		}
	})
}

// The two towns of the trip tests, 20000 apart, each with its gatekeeper.
const (
	gateHome = int32(30001)
	gateFar  = int32(30002)
	farX     = int32(20000)
)

// townsDP is the cast with a gatekeeper in each of two towns, the home one's fare to the far one fare.
func townsDP(fare int) *datapack.Datapack {
	dp := datapackOf()
	dp.InstantTeleports = travel.InstantTable{}
	dp.Teleports = travel.TeleportTable{}
	maker := dp.Spawnlist.Makers[0]
	for _, g := range []struct {
		npc  int32
		at   int32
		dest int32
		fare int
	}{{gateHome, 0, farX, fare}, {gateFar, farX, 0, fare}} {
		dp.NPCs[g.npc] = datapack.NPC{ID: g.npc, Type: "Gatekeeper"}
		maker.Spawns = append(maker.Spawns, datapack.Spawn{NPCID: g.npc, Positions: []datapack.Position{{X: g.at}}})
		dp.Teleports[int(g.npc)] = []travel.Teleport{{Kind: travel.KindStandard, PriceID: 57, PriceCount: g.fare, Location: location.Location{X: int(g.dest)}}}
	}
	return dp
}

// tripRig is a rig on the two towns with the real trip: the bot stands in the home town.
func tripRig(t *testing.T, fare int, mod func(*botclient.Persona), items ...botclient.Item) *rig {
	t.Helper()
	r := newRigDP(t, townsDP(fare), nil, mod, items...)
	r.withTrip()
	r.cfg.Market = botclient.NewStoreRegistry(r.tm.Towns(), nil, 5, 150)
	return r
}

// withTrip gives the rig the real trip, the project's and its market's (the market answers the
// customer sale's town through it).
func (r *rig) withTrip() {
	st := status.New(status.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	tp := trip.New(trip.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Status: st})
	r.pj.d.Trip = tp
	r.mk = r.newMarket(tp)
	r.pj.d.Market = r.mk
	r.wire()
}

// TestSaleTown is the town a supply trip takes the carried sale scrolls to: another board town only
// when no workshop of the own town may buy one and a workshop there pays more than the fare.
func TestSaleTown(t *testing.T) {
	scroll := []botclient.Item{adena(5000), scrollOf(10, scMid)}
	far := Point{X: farX}
	tests := []struct {
		name  string
		fare  int
		items []botclient.Item
		mod   func(*botclient.Persona)
		setup func(r *rig)
		want  Point
	}{
		{name: "a workshop of the far town only", fare: 1000, items: scroll, setup: func(r *rig) { r.workshop(shopA, farX+100, 1, rShirt) }, want: far},
		{name: "a workshop of the own town takes it", fare: 1000, items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.workshop(shopB, farX+100, 1, rShirt)
		}},
		{name: "a fare over the price", fare: 41000, items: []botclient.Item{adena(500000), scrollOf(10, scMid)}, mod: func(p *botclient.Persona) { p.Travel.MaxPrice = 100000 }, setup: func(r *rig) { r.workshop(shopA, farX+100, 1, rShirt) }},
		{name: "a fare the adena past the floor does not pay", fare: 5000, items: []botclient.Item{adena(2000), scrollOf(10, scMid)}, setup: func(r *rig) {
			r.workshop(shopA, farX+100, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 900000)})
		}},
		{name: "a fare the adena below the gear floor does not pay", fare: 1000, items: []botclient.Item{adena(1500), scrollOf(10, scMid)}, setup: func(r *rig) { r.workshop(shopA, farX+100, 1, rShirt) }},
		{name: "a fare the adena above the gear floor pays", fare: 1000, items: []botclient.Item{adena(2500), scrollOf(10, scMid)}, setup: func(r *rig) { r.workshop(shopA, farX+100, 1, rShirt) }, want: far},
		{name: "a fare over the persona's cap", fare: 1000, items: scroll, mod: func(p *botclient.Persona) { p.Travel.MaxPrice = 500 }, setup: func(r *rig) { r.workshop(shopA, farX+100, 1, rShirt) }},
		{name: "no workshop anywhere", fare: 1000, items: scroll, setup: func(r *rig) {}},
		{name: "no scroll", fare: 1000, items: []botclient.Item{adena(5000)}, setup: func(r *rig) { r.workshop(shopA, farX+100, 1, rShirt) }},
		{name: "the sale off", fare: 1000, items: scroll, mod: func(p *botclient.Persona) { p.Project.SellScrolls = false }, setup: func(r *rig) { r.workshop(shopA, farX+100, 1, rShirt) }},
		{name: "an item a far workshop wants", fare: 100, items: []botclient.Item{adena(5000), stack(10, gem, 1)}, setup: func(r *rig) {
			r.workshop(shopA, farX+100, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(gem, 1000)})
		}, want: far},
		{name: "an item a far workshop wants at no more than the fare", fare: 1000, items: []botclient.Item{adena(5000), stack(10, gem, 1)}, setup: func(r *rig) {
			r.workshop(shopA, farX+100, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(gem, 1000)})
		}},
		{name: "an item a merchant pays as much for", fare: 100, items: []botclient.Item{adena(5000), stack(10, gem, 1)}, setup: func(r *rig) {
			r.workshop(shopA, farX+100, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(gem, 150)})
		}},
		{name: "an item the own town's workshop wants", fare: 100, items: []botclient.Item{adena(5000), stack(10, gem, 1)}, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.workshop(shopB, farX+100, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(gem, 1000)})
			r.board().SetWants(shopB, []botclient.WantPiece{want(gem, 1000)})
		}},
		{name: "a bot with karma", fare: 1000, items: scroll, setup: func(r *rig) {
			r.workshop(shopA, farX+100, 1, rShirt)
			r.w.Self.Karma = 5
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := tripRig(t, tt.fare, tt.mod, tt.items...)
			r.board()
			tt.setup(r)
			if got := r.pj.SaleTown(at(time.Minute)); got != tt.want {
				t.Fatalf("SaleTown = %v, want %v", got, tt.want)
			}
		})
	}
}
