package workshop

import (
	"log/slog"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const otherBot int32 = 0x10000c02

// board is the rig of a workshop in town over a real market and a real trade on one board of one
// town (at X 4300, where the keeper stands), with an empty book so the sword's scroll is one it
// could register, a purse, and another bot to post hand-overs. The trade's hooks are the
// workshop's own.
func board(t *testing.T) (*rig, *botclient.StoreRegistry) {
	t.Helper()
	return boardWith(t, nil)
}

// boardWith is board over a datapack the edit changes.
func boardWith(t *testing.T, edit func(dp *datapack.Datapack)) (*rig, *botclient.StoreRegistry) {
	t.Helper()
	r := hunterWith(t, time.Hour, time.Hour, edit)
	reg := botclient.NewStoreRegistry([]Point{{X: 4300}}, r.cfg.Travel, 5, 150)
	r.cfg.Market, r.cfg.Stores = reg, reg
	r.land()
	r.w.Recipes.Dwarven = nil
	r.w.Apply(botclient.ItemList{Items: []Item{{ObjectID: 100, TemplateID: adena, Count: 1_000_000}}}, t0)
	r.w.Apply(botclient.CharInfo{ObjectID: otherBot, Name: "other", Pos: Point{X: 4300}, RunSpeed: 100, Running: true}, t0)
	log := slog.New(slog.DiscardHandler)
	r.ws.d.Market = market.New(market.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
	tr := trade.New(trade.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Recorder: errand.NewRecorder(r.w, log, nil), Log: log})
	r.ws.d.Trade = tr
	h := tr.Hooks()
	h.WorkshopSessions, h.Learnable, h.ScrollRefused, h.BuysScroll = r.ws.WorkshopSessions, r.ws.Learnable, r.ws.ScrollRefused, r.ws.BuysScroll
	return r, reg
}

const adena int32 = 57

// TestSaleCalls: a posted sale cuts the hunting spell when it names the workshop, is priced, is
// posted for the town the workshop's roster entry is in, is another bot's, and the workshop would
// claim it (it buys the scroll and its purse pays); each of those alone being false it does not.
func TestSaleCalls(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig)
		post func(reg *botclient.StoreRegistry) int
		want bool
	}{
		{name: "a sale it would claim", want: true},
		{name: "no price", post: func(reg *botclient.StoreRegistry) int {
			return reg.PostHandover(otherBot, wsSwordRcp, 0, []int32{selfID}, 0, t0)
		}},
		{name: "another town", post: func(reg *botclient.StoreRegistry) int {
			return reg.PostHandover(otherBot, wsSwordRcp, 1, []int32{selfID}, 100, t0)
		}},
		{name: "its own sale", post: func(reg *botclient.StoreRegistry) int {
			return reg.PostHandover(selfID, wsSwordRcp, 0, []int32{selfID}, 100, t0)
		}},
		{name: "naming another crafter", post: func(reg *botclient.StoreRegistry) int {
			return reg.PostHandover(otherBot, wsSwordRcp, 0, []int32{otherBot + 1}, 100, t0)
		}},
		{name: "a scroll refused", edit: func(r *rig) { r.ws.refused = map[int32]bool{wsSwordScroll: true} }},
		{name: "a price its purse does not pay", edit: func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: []Item{{ObjectID: 100, TemplateID: adena, Count: 1}}}, t0)
		}},
		{name: "no roster entry", edit: func(r *rig) { r.ws.rostered = false }},
		{name: "no market board", edit: func(r *rig) { r.cfg.Market = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := board(t)
			post := tt.post
			if post == nil {
				post = func(reg *botclient.StoreRegistry) int {
					return reg.PostHandover(otherBot, wsSwordRcp, 0, []int32{selfID}, 100, t0)
				}
			}
			post(reg)
			r.ws.publishRoster(t0)
			if !r.ws.rostered {
				t.Fatal("the workshop has no roster entry")
			}
			if tt.edit != nil {
				tt.edit(r)
			}
			if got := r.ws.saleCalls(t0); got != tt.want {
				t.Fatalf("saleCalls = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestSaleCutsTheHuntingSpell: with a sale that names it, a hunting spell under way ends at once
// (the supply trip's cause, HuntOver), and a town spell is not cut.
func TestSaleCutsTheHuntingSpell(t *testing.T) {
	r, reg := board(t)
	reg.PostHandover(otherBot, wsSwordRcp, 0, []int32{selfID}, 100, t0)
	r.ws.town, r.ws.until = false, t0.Add(time.Hour)
	r.ws.Rotate(t0)
	if r.ws.town || !r.ws.until.Equal(t0) || !r.ws.HuntOver(t0) {
		t.Fatalf("town %v until %v, want the hunting spell cut now", r.ws.town, r.ws.until)
	}
	// The cut is once: the spell is over, so a later decision in town (the sale still posted)
	// starts the town spell that claims it, instead of cutting the spell again.
	if town := r.ws.Rotate(at(time.Second)); !town {
		t.Fatal("the decision after the cut did not start the town spell the sale came for")
	}
}

// TestFarmsKeepsToASale: a posted hand-over the workshop would claim keeps it off the farm path,
// as a scroll carried does; one posted by itself, not posted, naming another crafter or one it
// would not claim does not.
func TestFarmsKeepsToASale(t *testing.T) {
	tests := []struct {
		name string
		post func(reg *botclient.StoreRegistry)
		edit func(r *rig)
		farm bool
	}{
		{name: "none posted", post: func(*botclient.StoreRegistry) {}, farm: true},
		{name: "a project", post: func(reg *botclient.StoreRegistry) {
			reg.PostHandover(otherBot, wsSwordRcp, 0, []int32{selfID}, 0, t0)
		}},
		{name: "a sale", post: func(reg *botclient.StoreRegistry) {
			reg.PostHandover(otherBot, wsSwordRcp, 0, []int32{selfID}, 100, t0)
		}},
		{name: "its own", post: func(reg *botclient.StoreRegistry) {
			reg.PostHandover(selfID, wsSwordRcp, 0, []int32{selfID}, 0, t0)
		}, farm: true},
		{name: "naming another crafter", post: func(reg *botclient.StoreRegistry) {
			reg.PostHandover(otherBot, wsSwordRcp, 0, []int32{otherBot + 1}, 0, t0)
		}, farm: true},
		{name: "one it would not claim", post: func(reg *botclient.StoreRegistry) {
			reg.PostHandover(otherBot, wsSwordRcp, 0, []int32{selfID}, 0, t0)
		}, edit: func(r *rig) { delete(r.w.Skills, skillCreateItem) }, farm: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := board(t)
			tt.post(reg)
			if tt.edit != nil {
				tt.edit(r)
			}
			if got := r.ws.Farms(t0); got != tt.farm {
				t.Fatalf("Farms = %v, want %v", got, tt.farm)
			}
		})
	}
}

// claimed is a board rig whose workshop is in its town spell's sessions step and holds the claim
// of a project hand-over.
func claimed(t *testing.T) *rig {
	t.Helper()
	r, reg := board(t)
	reg.PostHandover(otherBot, wsSwordRcp, 0, []int32{selfID}, 0, t0)
	r.ws.Rotate(t0)
	r.ws.step = stepSessions
	if r.ws.d.Trade.HandoverStoreRule(t0); !r.ws.d.Trade.ClaimLive(t0) {
		t.Fatal("the workshop holds no claim")
	}
	return r
}

// TestClaimHoldsTheTownSpell: a live hand-over claim holds the town spell past its end, and the
// farm path's cut; the claim gone, the spell ends.
func TestClaimHoldsTheTownSpell(t *testing.T) {
	r := claimed(t)
	end := t0.Add(2 * time.Minute)
	r.ws.until = t0.Add(time.Minute)
	r.ws.sessions.Register(Buy, func() bool { return false })
	if !r.ws.Farms(t0.Add(30*time.Second)) || !r.ws.sessionsIdle() {
		t.Fatal("the rig is not on the farm path with idle sessions")
	}
	if !r.ws.Rotate(t0.Add(30 * time.Second)) {
		t.Fatal("the farm path cut the town spell of a workshop that holds a claim")
	}
	if !r.ws.Rotate(end) {
		t.Fatal("the town spell ended at its end with a claim held")
	}
	// The claim lapses with the board's post: the spell ends.
	if r.ws.Rotate(end.Add(24 * time.Hour)) {
		t.Fatal("the town spell outlived a claim the board dropped")
	}
}

// TestFarmCut: a workshop on the farm path with idle sessions ends its town spell at the sessions
// step, not before it, and not while a kind has work.
func TestFarmCut(t *testing.T) {
	tests := []struct {
		name string
		step step
		work bool
		cut  bool
	}{
		{name: "the sessions step, no work", step: stepSessions, cut: true},
		{name: "before the sessions step", step: stepCraft},
		{name: "a kind with work", step: stepSessions, work: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := board(t)
			r.ws.Rotate(t0)
			r.ws.step = tt.step
			r.ws.sessions.Register(Buy, func() bool { return tt.work })
			if r.ws.Rotate(t0.Add(time.Minute)) == tt.cut {
				t.Fatalf("Rotate in the town spell = %v, want it cut: %v", !tt.cut, tt.cut)
			}
		})
	}
}

// TestPickSessionHeldByAClaim: the claim holds the pick: the workshop's own session is the claim's.
func TestPickSessionHeldByAClaim(t *testing.T) {
	r := claimed(t)
	var picked int
	h := r.ws.Hooks()
	h.Ready, h.Pick = func(time.Time) bool { return true }, func(Kind, time.Time) { picked++ }
	r.ws.sessions.Register(Buy, func() bool { return true })
	r.ws.pickSession(t0)
	if picked != 0 {
		t.Fatal("a session was picked with a claim held")
	}
}
