package view

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestFeatureSwitches checks the switches that read the persona, the
// configuration and the travel map: each needs all of its parts.
func TestFeatureSwitches(t *testing.T) {
	board := botclient.NewCraftBoard()
	board.Publish(5, botclient.CrafterEntry{Bot: 9, Name: "smith", ShotGrades: []int{1, 2}})
	board.Publish(5, botclient.CrafterEntry{Bot: 10, Name: "smith2", ShotGrades: []int{2, 3}})
	m := travelMap()
	full := func() (*botclient.World, botclient.Persona, *botclient.BrainConfig) {
		w := newWorld(t)
		w.Clan.ID = 5
		p := botclient.DefaultPersona()
		p.Workshop.TownMax = 0
		p.Crafter.CheckEvery = 1
		p.ClanMember, p.Project.SellScrolls, p.Project.Enabled = true, true, true
		p.Town.StayMax, p.Town.HopMax = 1, 1
		return w, p, &botclient.BrainConfig{Travel: m, CraftBoard: board, Market: &botclient.StoreRegistry{}, Spots: &botclient.SpotRegistry{}}
	}
	type setup func(w *botclient.World, p *botclient.Persona, cfg *botclient.BrainConfig)
	tests := []struct {
		name                                              string
		set                                               setup
		workshops, crafting, member, itemSale, scrollSale bool
		rotates                                           bool
	}{
		{
			name: "everything but a workshop", set: func(*botclient.World, *botclient.Persona, *botclient.BrainConfig) {},
			crafting: true, member: true, rotates: true,
		},
		{
			name: "a workshop persona", set: func(_ *botclient.World, p *botclient.Persona, _ *botclient.BrainConfig) { p.Workshop.TownMax = 3 },
			workshops: true, crafting: true, member: true,
		},
		{
			name: "no travel map", set: func(_ *botclient.World, _ *botclient.Persona, cfg *botclient.BrainConfig) { cfg.Travel = nil },
			rotates: true,
		},
		{
			name: "no clan", set: func(w *botclient.World, _ *botclient.Persona, _ *botclient.BrainConfig) { w.Clan.ID = 0 },
			crafting: true, rotates: true, itemSale: true, scrollSale: true,
		},
		{
			name: "no crafter in the clan", set: func(w *botclient.World, _ *botclient.Persona, _ *botclient.BrainConfig) { w.Clan.ID = 6 },
			crafting: true, rotates: true, itemSale: true, scrollSale: true,
		},
		{
			name: "clan member option off", set: func(_ *botclient.World, p *botclient.Persona, _ *botclient.BrainConfig) { p.ClanMember = false },
			crafting: true, rotates: true, itemSale: true, scrollSale: true,
		},
		{
			name: "no craft board", set: func(_ *botclient.World, _ *botclient.Persona, cfg *botclient.BrainConfig) { cfg.CraftBoard = nil },
			rotates: true, itemSale: true, scrollSale: true,
		},
		{
			name: "no cycle", set: func(_ *botclient.World, p *botclient.Persona, _ *botclient.BrainConfig) { p.Crafter.CheckEvery = 0 },
			member: true, rotates: true,
		},
		{
			name: "no spot registry", set: func(_ *botclient.World, _ *botclient.Persona, cfg *botclient.BrainConfig) { cfg.Spots = nil },
			crafting: true, member: true,
		},
		{
			name: "no town spells", set: func(_ *botclient.World, p *botclient.Persona, _ *botclient.BrainConfig) { p.Town.StayMax = 0 },
			crafting: true, member: true,
		},
		{
			name: "no scroll sale option", set: func(_ *botclient.World, p *botclient.Persona, _ *botclient.BrainConfig) {
				p.Project.SellScrolls = false
			},
			crafting: true, member: true, rotates: true,
		},
		{
			name: "no market board", set: func(_ *botclient.World, _ *botclient.Persona, cfg *botclient.BrainConfig) { cfg.Market = nil },
			crafting: true, member: true, rotates: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, p, cfg := full()
			tt.set(w, &p, cfg)
			// A clan member whose clan has a crafter, and a workshop, sell
			// neither loot nor scrolls: their rows have those two false.
			got := map[string]bool{
				"Workshops":    Workshops(&p, cfg.Travel),
				"Crafting":     Crafting(&p, cfg),
				"MemberActive": MemberActive(w, &p, cfg),
				"ItemSaleOn":   ItemSaleOn(w, &p, cfg),
				"ScrollSaleOn": ScrollSaleOn(w, &p, cfg),
				"Rotates":      Rotates(&p, cfg),
			}
			want := map[string]bool{
				"Workshops": tt.workshops, "Crafting": tt.crafting, "MemberActive": tt.member,
				"ItemSaleOn": tt.itemSale, "ScrollSaleOn": tt.scrollSale, "Rotates": tt.rotates,
			}
			for name, w := range want {
				if got[name] != w {
					t.Errorf("%s = %v, want %v", name, got[name], w)
				}
			}
			for name, nohop := range map[string]func(*botclient.Persona){
				"no hop span":      func(p *botclient.Persona) { p.Town.HopMax = 0 },
				"hops feature off": func(p *botclient.Persona) { p.Features = botclient.FeatureSet(1) << botclient.FeatureDuels },
			} {
				q := p
				nohop(&q)
				if Rotates(&q, cfg) {
					t.Errorf("Rotates for a persona with %s", name)
				}
			}
		})
	}
}

func TestMemberShotGrades(t *testing.T) {
	board := botclient.NewCraftBoard()
	board.Publish(5, botclient.CrafterEntry{Bot: 9, Name: "smith", ShotGrades: []int{1, 2}})
	board.Publish(5, botclient.CrafterEntry{Bot: 10, Name: "smith2", ShotGrades: []int{2, 3}})
	p := botclient.DefaultPersona()
	p.ClanMember = true
	cfg := &botclient.BrainConfig{Travel: travelMap(), CraftBoard: board}
	w := newWorld(t)
	if got := MemberShotGrades(w, &p, cfg); got != nil {
		t.Errorf("MemberShotGrades with no clan = %v, want none", got)
	}
	w.Clan.ID = 5
	got := MemberShotGrades(w, &p, cfg)
	slices.Sort(got)
	if !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("MemberShotGrades = %v, want [1 2 3]", got)
	}
}

func TestProjectsOnAndHuntLeads(t *testing.T) {
	p := botclient.DefaultPersona()
	p.Project.Enabled = true
	// A project book is the process's (BrainConfig.SetProjects) and botclient
	// has no way to make one outside the package: only the answer without
	// one is covered here.
	if ProjectsOn(&p, &botclient.BrainConfig{Travel: travelMap()}) {
		t.Error("ProjectsOn without a project book")
	}
	p.Workshop.TownMax = 2
	m := travelMap()
	for _, tt := range []struct {
		name string
		m    *botclient.TravelMap
		hunt map[int]float64
		want bool
	}{
		{"a workshop with hunt values", m, map[int]float64{1: 5}, true},
		{"no hunt values", m, nil, false},
		{"no travel map", nil, map[int]float64{1: 5}, false},
	} {
		if got := HuntLeads(&p, tt.m, tt.hunt); got != tt.want {
			t.Errorf("HuntLeads %s = %v, want %v", tt.name, got, tt.want)
		}
	}
	p.Workshop.TownMax = 0
	if HuntLeads(&p, m, map[int]float64{1: 5}) {
		t.Error("HuntLeads for a persona that is no workshop")
	}
}

// TestWithdrawRows checks the stored rows taken for a want, within the
// half-speed band and the row limit.
func TestWithdrawRows(t *testing.T) {
	m := travelMap() // weights: a bow 10, an arrow 1
	stored := []botclient.WarehouseRow{
		{TemplateID: arrowItem, Count: 100, Object: 1},
		{TemplateID: bowItem, Count: 5, Object: 2},
		{TemplateID: arrowItem, Count: 50, Object: 3},
	}
	tests := []struct {
		name     string
		load     int32
		maxLoad  int32
		want     map[int32]int64
		prefix   bool
		rows     []botclient.WarehouseRow
		complete bool
	}{
		{
			name: "a part of the first stack", maxLoad: 10000, want: map[int32]int64{arrowItem: 30},
			rows: []botclient.WarehouseRow{{TemplateID: arrowItem, Count: 30, Object: 1}}, complete: true,
		},
		{
			name: "rows in object order across stacks", maxLoad: 10000, want: map[int32]int64{arrowItem: 120, bowItem: 5},
			rows: []botclient.WarehouseRow{{TemplateID: arrowItem, Count: 100, Object: 1}, {TemplateID: bowItem, Count: 5, Object: 2}, {TemplateID: arrowItem, Count: 20, Object: 3}}, complete: true,
		},
		{name: "nothing wanted", maxLoad: 10000, complete: true},
		{
			name: "weight limit unknown", want: map[int32]int64{arrowItem: 100},
			rows: []botclient.WarehouseRow{{TemplateID: arrowItem, Count: 100, Object: 1}}, complete: true,
		},
		{name: "a row past the slow band gives none", load: 600, maxLoad: 1000, want: map[int32]int64{arrowItem: 100, bowItem: 5}},
		{
			name: "a row past the slow band, prefix", load: 600, maxLoad: 1000, want: map[int32]int64{arrowItem: 50, bowItem: 5}, prefix: true,
			rows: []botclient.WarehouseRow{{TemplateID: arrowItem, Count: 50, Object: 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.Self.Load, w.Self.MaxLoad = tt.load, tt.maxLoad
			rows, complete := WithdrawRows(w, m, stored, tt.want, tt.prefix)
			if !slices.Equal(rows, tt.rows) || complete != tt.complete {
				t.Errorf("WithdrawRows = %v, %v, want %v, %v", rows, complete, tt.rows, tt.complete)
			}
		})
	}
	// The row limit cuts a long list.
	many := make([]botclient.WarehouseRow, 0, warehouseMaxRows+1)
	want := map[int32]int64{}
	for i := range warehouseMaxRows + 1 {
		many = append(many, botclient.WarehouseRow{TemplateID: arrowItem, Count: 1, Object: int32(i + 1)})
	}
	want[arrowItem] = int64(len(many))
	if rows, ok := WithdrawRows(newWorld(t), m, many, want, true); ok || len(rows) != warehouseMaxRows {
		t.Errorf("WithdrawRows past the row limit = %d rows, %v, want %d rows, false", len(rows), ok, warehouseMaxRows)
	}
}
