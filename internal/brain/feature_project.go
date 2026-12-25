package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/project"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// The recipe project's entry (docs/new-brain.md sections 1 and 5, docs/new-brain/project.md): no rule
// row and no errand, so it asks nothing of the play table. It is the call "projectTick" before the
// first rule (the project's play time, its end and its start from the carried scrolls), the handlers
// of a town arrival ("projectArrival") and of the warehouse's way back ("projectUnlinked"), and the
// provider "project" of the kernel's list of needs (the project tier's wants and the project's keeps).
//
// It sets every hook of the packages around it that the project owns: the market's ProjectOpen, ProjectOn,
// ProjectWorkshopOrder, ProjectKeepSet, ProjectLacks, ProjectShare, Unsaved, ProjectMore, EndProject
// and ProjectUnits; the shop's Unsaved; the trade's ProjectsOn, ProjectRecipe, ProjectScroll,
// ProjectComplete, ProjectOrderable, HandoverOrder and PostScrollSale; the clan's ProjectRows,
// ProjectOpen and ProjectTo; the trip's SaleTown; the warehouse's QueueProject; the orders'
// AbandonProject; the status's and the inspect's Project; the spots' ProjectHunt; and the valuables'
// ProjectKeeps and SaleWanted. The trade's BuysScroll is the workshop's (docs/new-brain/workshop.md): it
// reads the workshop's own state. Nothing here sends: every frame is the warehouse errand's or the
// trade's.
func init() {
	register(featureEntry{place: "project", feature: botclient.FeatureRecipeProject, tags: []string{"project"}, wire: wireProject})
}

func wireProject(b *Brain) {
	book := b.cfg.Projects()
	if book == nil {
		book = botclient.NewProjectBook(nil)
		b.cfg.SetProjects(book)
	}
	mk, tr, cl := peek[*market.Market](b, "market"), peek[*trade.Trade](b, "trade"), peek[*clan.Clan](b, "clan")
	sh, wh := peek[*shop.Shop](b, "shop"), peek[*warehouse.Warehouse](b, "warehouse")
	pj := valueOf(b, "project", func() *project.Project {
		return project.New(project.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Book: book, Log: b.log,
			Warehouse: wh, Gear: peek[*gear.Gear](b, "gear"), Market: mk, Trade: tr, Clan: cl,
			Trip: peek[*trip.Trip](b, "trip"), Shop: sh, SupplyTrip: peek[*supplytrip.SupplyTrip](b, "supplytrip"),
			Spots: peek[*spots.Spots](b, "spots"), Valuables: peek[*valuables.Valuables](b, "valuables"),
			Party: peek[*party.Party](b, "party"), Shots: peek[*shots.Shots](b, "shots"),
		})
	})
	b.supplyCall("projectTick", pj.Tick)
	handleKind(b, "projectArrival", func(facts.TownArrived, time.Time) { pj.Arrived() })
	handleKind(b, "projectUnlinked", func(_ facts.ProjectUnlinked, now time.Time) { pj.Unlinked(now) })
	b.needsAdd("project", needs.Provider{Wants: pj.Wants, Keeps: pj.Keeps})

	if h := mk.Hooks(); h != nil {
		h.ProjectOpen, h.ProjectWorkshopOrder, h.ProjectKeepSet = pj.Open, pj.WorkshopOrder, pj.KeepSet
		h.ProjectLacks, h.ProjectShare, h.Unsaved = pj.Lacks, pj.Share, pj.Unsaved
		h.ProjectMore, h.EndProject, h.ProjectUnits = pj.More, pj.End, pj.Units
		h.ProjectOn = pj.On
	}
	if h := sh.Hooks(); h != nil {
		h.Unsaved = pj.Unsaved
	}
	if h := tr.Hooks(); h != nil {
		h.ProjectsOn, h.ProjectRecipe, h.ProjectScroll = pj.On, pj.Recipe, pj.Scroll
		h.ProjectComplete, h.ProjectOrderable = pj.Complete, pj.Orderable
		h.HandoverOrder, h.PostScrollSale = pj.HandoverOrder, pj.PostScrollSale
	}
	if h := cl.Hooks(); h != nil {
		h.ProjectRows, h.ProjectTo = pj.ClanRows, pj.ClanTo
		h.ProjectOpen = func() int32 { recipe, _ := pj.Open(); return recipe }
	}
	if h := peek[*trip.Trip](b, "trip").Hooks(); h != nil {
		h.SaleTown = pj.SaleTown
	}
	if h := wh.Hooks(); h != nil {
		h.QueueProject = pj.Queue
	}
	if h := peek[*orders.Orders](b, "orders").Hooks(); h != nil {
		h.AbandonProject = pj.Abandon
	}
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.Project = pj.Status
	}
	if h := peek[*spots.Spots](b, "spots").Hooks(); h != nil {
		h.ProjectHunt = pj.Hunt
	}
	if h := peek[*loot.Loot](b, "loot").Hooks(); h != nil {
		h.ProjectWants = pj.LootWants
	}
	if h := peek[*valuables.Valuables](b, "valuables").Hooks(); h != nil {
		h.ProjectKeeps, h.SaleWanted = pj.Keeps, pj.Wanted
	}
	if h := peek[*inspect.Inspect](b, "inspect").Hooks(); h != nil {
		h.Project = pj.Inspection
	}
}
