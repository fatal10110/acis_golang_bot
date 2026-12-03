package botpanel

import (
	"fmt"
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// workshopView is a workshop bot's market state in an inspect answer: the
// products it aims at, the materials it lacks, its recipe book, its
// private store and the session's totals.
type workshopView struct {
	Targets []targetView   `json:"targets"`
	Lacks   []materialView `json:"lacks"`
	Book    bookView       `json:"book"`
	// Farms is set while the workshop levels like a farmer: no target's
	// recipe in its book and no scroll it can register within reach
	// (#901).
	Farms bool `json:"farms,omitempty"`
	// Store is the kind of the opening or open store: sell, products, buy
	// or manufacture; empty for none, and Gain the adena it has brought in
	// since its list went out.
	Store string `json:"store,omitempty"`
	Gain  int64  `json:"gain,omitempty"`
	// Session is what the bot's stores did since it logged in, counted as
	// each store closes (orders as they come).
	Session sessionView `json:"session"`
	// HuntWants are the items the workshop hunts with their worth a unit,
	// rounded (DH2); HuntTargets its published hunt targets (#1019) and
	// HuntSpoils whether it spoils the monsters it fights.
	HuntWants   []huntWantView `json:"hunt_wants,omitempty"`
	HuntTargets []itemRefView  `json:"hunt_targets,omitempty"`
	HuntSpoils  bool           `json:"hunt_spoils,omitempty"`
}

// huntWantView is an item a workshop hunts and its worth a unit in adena
// times its hunt weight.
type huntWantView struct {
	ID    int32  `json:"id"`
	Name  string `json:"name"`
	Worth int64  `json:"worth"`
}

// itemRefView names a template.
type itemRefView struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

// targetView is one product the workshop aims at; for one not learned,
// its missing scroll and the monsters that scroll comes from. RecipeWorth
// is the planner's worth of its scroll: Value up to the persona's
// RecipeValueMax, left out at 0 (a RecipeValueMax of 0 hunts no scroll).
type targetView struct {
	Product     int32        `json:"product"`
	Name        string       `json:"name"`
	Recipe      int32        `json:"recipe"`
	Learned     bool         `json:"learned"`
	Value       int64        `json:"value"`
	RecipeWorth int64        `json:"recipe_worth,omitempty"`
	Scroll      int32        `json:"scroll,omitempty"`
	ScrollName  string       `json:"scroll_name,omitempty"`
	Sources     []sourceView `json:"sources,omitempty"`
}

// sourceView is a monster a missing scroll comes from: its name and level
// and the scroll's chance in percent a kill, of a spoiled kill for a spoil.
type sourceView struct {
	NPC    int32   `json:"npc"`
	Name   string  `json:"name"`
	Level  int     `json:"level"`
	Chance float64 `json:"chance"`
	Spoil  bool    `json:"spoil,omitempty"`
}

// materialView is a count of a template.
type materialView struct {
	ID    int32  `json:"id"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// bookView is the recipe book: the recipes on each page and its places.
type bookView struct {
	Dwarven     int   `json:"dwarven"`
	Common      int   `json:"common"`
	DwarvenRoom int32 `json:"dwarven_room"`
	CommonRoom  int32 `json:"common_room"`
}

// sessionView is the session's market totals: the adena its sell stores
// brought in, the units its buy stores took in and what they cost, the
// orders its workshops took and the fees those brought in.
type sessionView struct {
	Sales  int64 `json:"sales"`
	Bought int64 `json:"bought"`
	Spent  int64 `json:"spent"`
	Orders int   `json:"orders"`
	Fees   int64 `json:"fees"`
}

// projectView is a bot's open recipe project: what it makes, its age
// against the age it is abandoned at, and what its chain needs against the
// stock.
type projectView struct {
	Recipe    int32       `json:"recipe"`
	Product   int32       `json:"product"`
	Name      string      `json:"name"`
	AgeS      int64       `json:"age_s"`
	MaxAgeS   int64       `json:"max_age_s,omitempty"`
	Complete  bool        `json:"complete"`
	Materials []stockView `json:"materials"`
	Scroll    int32       `json:"scroll,omitempty"`
}

// stockView is one item of a project's chain: the units the chain uses and
// the units carried and stored.
type stockView struct {
	ID    int32  `json:"id"`
	Name  string `json:"name"`
	Need  int64  `json:"need"`
	Stock int64  `json:"stock"`
}

// workshopViewOf is the view of w, named by cat.
func workshopViewOf(w *botclient.WorkshopInspection, cat *Catalog) *workshopView {
	v := &workshopView{
		Targets: make([]targetView, 0, len(w.Targets)),
		Lacks:   make([]materialView, 0, len(w.Lacks)),
		Book:    bookView{Dwarven: w.Dwarven, Common: w.Common, DwarvenRoom: w.DwarvenRoom, CommonRoom: w.CommonRoom},
		Farms:   w.Farms, Store: w.Store, Gain: w.Gain,
		Session: sessionView{Sales: w.Sales, Bought: w.Bought, Spent: w.Spent, Orders: w.Orders, Fees: w.Fees},
	}
	for _, t := range w.Targets {
		tv := targetView{Product: t.Product, Name: cat.itemName(t.Product), Recipe: t.Recipe, Learned: t.Learned, Value: t.Value, RecipeWorth: t.RecipeWorth}
		if !t.Learned && t.Scroll != 0 {
			tv.Scroll, tv.ScrollName = t.Scroll, cat.itemName(t.Scroll)
			for _, s := range t.Sources {
				name := s.Name
				if name == "" {
					name = fmt.Sprintf("npc #%d", s.NPC)
				}
				tv.Sources = append(tv.Sources, sourceView{NPC: s.NPC, Name: name, Level: s.Level, Chance: s.Chance, Spoil: s.Spoil})
			}
		}
		v.Targets = append(v.Targets, tv)
	}
	for _, m := range w.Lacks {
		v.Lacks = append(v.Lacks, materialView{ID: m.TemplateID, Name: cat.itemName(m.TemplateID), Count: m.Count})
	}
	for _, h := range w.HuntWants {
		v.HuntWants = append(v.HuntWants, huntWantView{ID: h.Item, Name: cat.itemName(h.Item), Worth: int64(math.Round(h.Worth))})
	}
	for _, id := range w.HuntTargets {
		v.HuntTargets = append(v.HuntTargets, itemRefView{ID: id, Name: cat.itemName(id)})
	}
	v.HuntSpoils = w.HuntSpoils
	return v
}

// projectViewOf is the view of p, named by cat.
func projectViewOf(p *botclient.ProjectInspection, cat *Catalog) *projectView {
	v := &projectView{
		Recipe: p.Recipe, Product: p.Product, Name: cat.itemName(p.Product), Scroll: p.Scroll,
		AgeS: int64(p.Age / time.Second), MaxAgeS: int64(p.MaxAge / time.Second), Complete: p.Complete,
		Materials: make([]stockView, 0, len(p.Materials)),
	}
	for _, m := range p.Materials {
		v.Materials = append(v.Materials, stockView{ID: m.TemplateID, Name: cat.itemName(m.TemplateID), Need: m.Need, Stock: m.Stock})
	}
	return v
}
