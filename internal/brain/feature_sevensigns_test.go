package brain

import (
	"bytes"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/sevensigns"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSevenSignsEntry holds the entry to its form: the feature SevenSigns at the
// place sevensigns with the tag sevensigns; on, the row "signs", the four handlers
// of the priestess's page, the list pages, the inventory changes and the system
// messages, and the sent hook are supplied, named as the kernel's list has them;
// off, none of them is. It holds no errand of the kernel's list.
func TestSevenSignsEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "sevensigns" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureSevenSigns || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"sevensigns"}) {
		t.Fatalf("the table holds %+v for sevensigns, want the SevenSigns feature, no always part, a wire and the tag sevensigns", entry)
	}
	places := []string{"errand", "orders", "spots", "trip", "sevensigns"}
	on := placesRig(t, places, botclient.FeatureSevenSigns, botclient.FeatureGatekeeperTrip, botclient.FeatureSpots)
	if peek[*sevensigns.SevenSigns](on.b, "sevensigns") == nil {
		t.Fatal("the persona names sevensigns and the brain holds none")
	}
	if _, ok := on.b.rules.play["signs"]; !ok {
		t.Error("no row signs is supplied")
	}
	for _, name := range []string{"signsPage", "signsList", "signsMessage", "signsInventory"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("the handler %s is not registered", name)
		}
	}
	if _, ok := on.b.sends.hooks["signsSent"]; !ok {
		t.Error("the sent hook signsSent is not supplied")
	}
	if !slices.ContainsFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == sevensigns.ErrandName }) {
		t.Error("the errand list does not hold the visit (#1519: it declines invitations and trades and holds a party member in town)")
	}
	if h := peek[*trip.Trip](on.b, "trip").Hooks(); h.SignsEnters == nil || h.SignsRefused == nil {
		t.Errorf("the trip's dungeon hooks are not set: %+v", h)
	}
	if h := peek[*spots.Spots](on.b, "spots").Hooks(); h.SignsFarms == nil {
		t.Error("the spots' SignsFarms hook is not set")
	}

	off := placesRig(t, places, botclient.FeatureGatekeeperTrip, botclient.FeatureSpots)
	if peek[*sevensigns.SevenSigns](off.b, "sevensigns") != nil {
		t.Error("a brain whose set lacks sevensigns holds one")
	}
	if _, ok := off.b.rules.play["signs"]; ok {
		t.Error("a row signs is supplied with the feature off")
	}
	if _, ok := off.b.sends.hooks["signsSent"]; ok {
		t.Error("a hook signsSent is supplied with the feature off")
	}
	if h := peek[*trip.Trip](off.b, "trip").Hooks(); h.SignsEnters != nil || h.SignsRefused != nil {
		t.Errorf("the trip's dungeon hooks are set with the feature off: %+v", h)
	}
	if h := peek[*spots.Spots](off.b, "spots").Hooks(); h.SignsFarms != nil {
		t.Error("the spots' SignsFarms hook is set with the feature off")
	}
}

// TestSevenSignsHooksAnswerFromTheVisit holds the hooks to the value the entry
// builds: what the errand has read answers through the hooks the packages below
// call.
func TestSevenSignsHooksAnswerFromTheVisit(t *testing.T) {
	r := placesRig(t, []string{"errand", "orders", "spots", "trip", "sevensigns"}, botclient.FeatureSevenSigns, botclient.FeatureGatekeeperTrip, botclient.FeatureSpots)
	r.b.cfg.Persona.SevenSigns = botclient.SevenSignsPolicy{Members: []string{"Bot"}, MaxMembers: 1}
	th, sh := peek[*trip.Trip](r.b, "trip").Hooks(), peek[*spots.Spots](r.b, "spots").Hooks()
	if th.SignsEnters(botclient.SealAvarice, t0) || sh.SignsFarms("ssq_event", t0) {
		t.Fatal("a bot that has read no priestess enters or farms")
	}
	th.SignsRefused(botclient.SealGnosis, t0)
	if th.SignsEnters(botclient.SealGnosis, t0) {
		t.Error("a refused seal is entered")
	}
}

const (
	signsPriestNPC = int32(31085)
	signsPriestObj = int32(0x20000040)
	signsLeader    = int32(0x10000002)
)

// signsWiringRig is a brain of the places, its persona naming fs and the member
// Bot of the Seven Signs, a first-profession class with 40 CP Potions to stock, on
// a travel map with a Dusk Priestess's spawn 1000 away.
func signsWiringRig(t *testing.T, places []string, fs ...botclient.Feature) (*rig, *botmetrics.Registry) {
	t.Helper()
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: errand.GiveUpNames()})
	var cfg botclient.BrainConfig
	cfg.Metrics = reg.NewBot()
	cfg.Persona = personaOf(fs...)
	cfg.AttachLink()
	cfg.Persona.SevenSigns = botclient.SevenSignsPolicy{Members: []string{"Bot"}, MaxMembers: 1}
	cfg.Persona.PvP.CPStock, cfg.Persona.Supply.Refill = 40, 50
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{
			{NPCID: signsPriestNPC, Positions: []datapack.Position{{X: 1000}}},
		}}}},
	}, botclient.DefaultSupplyConfig())
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains(places, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: self, Name: "Bot", Level: 40, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.ClassID = 100, 100, 100, 100, 1
	w.Apply(botclient.TeleportToLocation{ObjectID: self, Fast: true}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r, reg
}

// TestSevenSignsFollowingKeepsTheVisitAtHome holds the entry's Following to the
// orders' answer: a bot told to follow a commander starts no visit to a priestess
// out of sight, and one that is not told does. The brain has no navigation, so a
// visit that starts ends at once, given up as unreachable.
func TestSevenSignsFollowingKeepsTheVisitAtHome(t *testing.T) {
	places := []string{"errand", "orders", "sevensigns"}
	fs := []botclient.Feature{botclient.FeatureSevenSigns, botclient.FeaturePanelOrders, botclient.FeatureParty}
	const unreachable = "signs/talk/unreachable"
	giveUp := func(reg *botmetrics.Registry, now time.Time) uint64 {
		return reg.Collect(now).ErrandGiveUps[unreachable]
	}

	free, freeReg := signsWiringRig(t, places, fs...)
	free.b.rules.play["signs"].run(at(time.Second))
	if n := giveUp(freeReg, at(time.Second)); n != 1 {
		t.Fatalf("a free bot: %d visits to the priestess's spawn began, want 1", n)
	}

	led, ledReg := signsWiringRig(t, places, fs...)
	if err := led.b.queueArm([]botclient.Event{botclient.CharInfo{ObjectID: signsLeader, Name: "Lead", Pos: botclient.Point{X: 30}}}, t0); err != nil {
		t.Fatal(err)
	}
	m := botclient.CommandMail(botclient.Command{Kind: botclient.CommandFollow, Arg: "Lead"}, false)
	led.b.cfg.Link().Mail() <- m
	if !led.b.MailArm(at(time.Second)) {
		t.Fatal("no mail was taken")
	}
	if err := <-m.Answer(); err != nil {
		t.Fatalf("follow = %v", err)
	}
	led.b.rules.play["signs"].run(at(2 * time.Second))
	if n := giveUp(ledReg, at(2*time.Second)); n != 0 {
		t.Errorf("a bot told to follow began %d visits to a priestess out of sight, want none", n)
	}
}

// TestSevenSignsStopKeepsTheShopReserve holds the entry's Shop to the shop's
// reserve: with the shop wired, the priest stop's purchase leaves the adena of
// Shop.KeepAdena unspent (the tax ingredient of the rows); with the shop off it
// spends it all. 1149 adena at 50 of tax a Greater CP Potion, 1000 kept, buys 2;
// the 10 the stock lacks are bought when nothing is kept.
func TestSevenSignsStopKeepsTheShopReserve(t *testing.T) {
	const (
		ancientAdena = int32(5575)
		greaterCP    = int32(5592)
		greaterRow   = int32(34)
	)
	html := func(cmds ...string) string {
		s := `<html><body>The seal validation period is underway. The Revolutionaries of Dusk have vanquished the Lords of Dawn.<br>`
		for _, c := range cmds {
			s += `<a action="bypass -h npc_` + strconv.Itoa(int(signsPriestObj)) + `_` + c + `">x</a><br>`
		}
		return s + `</body></html>`
	}
	list := botclient.MultiSellList{ListID: botwire.MultiSellListID("500"), Page: 1, Finished: true, PageSize: 40, Entries: []botclient.MultiSellEntry{{
		ID: greaterRow, Stackable: true,
		Products:    []botclient.MultiSellItem{{ItemID: greaterCP, Count: 1}},
		Ingredients: []botclient.MultiSellItem{{ItemID: ancientAdena, Count: 600}, {ItemID: 57, Count: 50}},
	}}}
	places := []string{"errand", "orders", "usemeter", "pvp", "shop", "sevensigns"}
	tests := []struct {
		name string
		fs   []botclient.Feature
		want int32
	}{
		{"the shop on", []botclient.Feature{botclient.FeatureSevenSigns, botclient.FeaturePvPGuards, botclient.FeatureShop}, 2},
		{"the shop off", []botclient.Feature{botclient.FeatureSevenSigns, botclient.FeaturePvPGuards}, 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := signsWiringRig(t, places, tt.fs...)
			b := r.b
			b.cfg.Persona.Shop.KeepAdena = 1000
			feed := func(now time.Time, evs ...botclient.Event) {
				t.Helper()
				if err := b.queueArm(evs, now); err != nil {
					t.Fatal(err)
				}
			}
			now := at(time.Second)
			feed(now, botclient.NPCInfo{ObjectID: signsPriestObj, NPCID: signsPriestNPC, Pos: botclient.Point{X: 10}},
				botclient.ItemList{Items: []botclient.Item{
					{ObjectID: 1, TemplateID: ancientAdena, Count: 100000}, {ObjectID: 2, TemplateID: 57, Count: 1149},
				}})
			step := func(want botclient.ActionKind) botclient.Action {
				t.Helper()
				now = now.Add(time.Second)
				a, ok := b.rules.play["signs"].run(now)
				if !ok || a.Kind() != want {
					t.Fatalf("rule signs = %v %v, want %v", a.Kind(), ok, want)
				}
				b.sends.hooks["signsSent"].run(a, now)
				return a
			}
			step(botclient.ActSelect)
			feed(now, botclient.MyTargetSelected{ObjectID: signsPriestObj})
			step(botclient.ActTalk)
			feed(now, botclient.NpcHtmlMessage{ObjectID: signsPriestObj, HTML: html("multisell 500", "SevenSigns 16", "SevenSigns 19 1 2")})
			step(botclient.ActBypass)
			feed(now, list)
			a := step(botclient.ActMultiSellChoose)
			if want := botwire.EncodeMultiSellChoose(list.ListID, greaterRow, tt.want); !bytes.Equal(a.Payload(), want) {
				t.Fatalf("the choice = % x, want the Greater CP row for %d: % x", a.Payload(), tt.want, want)
			}
		})
	}
}
