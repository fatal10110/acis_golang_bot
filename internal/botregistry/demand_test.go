package botregistry

import (
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDemandOrdersNone: with no store registry, no spot registry, demand
// parties off or no ledger built yet, the organizer reads no hunt order,
// so no demand party forms and the plans stay as they were (DH5).
func TestDemandOrdersNone(t *testing.T) {
	stores := botclient.NewStoreRegistry(nil, nil, 5, 150)
	spots := botclient.NewSpotRegistry([]datapack.Spot{{Maker: "a"}}, 1)
	on := botparty.DefaultDemand()
	off := on
	off.Parties = 0
	for _, tt := range []struct {
		name string
		src  DemandSource
		p    botparty.Demand
	}{
		{"nil registries", DemandSource{}, on},
		{"no store registry", DemandSource{Spots: spots}, on},
		{"no spot registry", DemandSource{Stores: stores}, on},
		{"demand parties off", DemandSource{Stores: stores, Spots: spots}, off},
		{"no ledger built", DemandSource{Stores: stores, Spots: spots}, on},
	} {
		var d demandOrders
		if got := d.read(tt.src, tt.p); got != nil {
			t.Errorf("%s: orders %+v, want none", tt.name, got)
		}
	}
}

// TestPartyPassNoDemandRegistry: the supervisor's party pass with no
// registry (Config.Demand zero) forms its party as before and hands no
// bot a hunt, though its bots could field a demand party.
func TestPartyPassNoDemandRegistry(t *testing.T) {
	h, _, f := partyRig(t, farmerBot("Farm"), supportBot("Heal"))
	demand := func(s *botclient.Status) {
		s.Town, s.Attacks, s.EarnHour = &botclient.Point{}, true, 10
		s.OrderKills, s.Sells = []botclient.OrderKill{{NPC: 20001, Seconds: 30}}, []int32{1804}
	}
	f["hz1"].set(demand)
	f["hz2"].set(func(s *botclient.Status) { demand(s); s.ClassID, s.Heals, s.Attacks = 10, true, false })
	h.partyPass(t)
	f["hz2"].answer(nil, "join Farm")
	h.partyPass(t)
	f["hz1"].answer(nil, "lead Heal")
	h.partyPass(t)
	var handed int
	for _, b := range f {
		b.mu.Lock()
		for _, c := range b.cmds {
			handed++
			if c.Hunt != nil {
				t.Errorf("%s handed a hunt: %+v", b.st.Character, c)
			}
		}
		b.mu.Unlock()
	}
	if handed < 2 {
		t.Fatalf("%d commands handed, want the party's join and lead", handed)
	}
}

// TestPartyOrderCarriesHunt: a demand party's lead hands its hunt to the
// bot's command; a status's demand fields reach its candidate.
func TestPartyOrderCarriesHunt(t *testing.T) {
	h := &botparty.Hunt{NPC: 20001, Level: 24, Spot: "necro", Items: []int32{1804}, NonHitters: []string{"Heal"}, Receiver: "Farm"}
	f := newFakeBot("Farm")
	var l partyLink
	l.order(f, botparty.Order{Account: "a", Kind: botparty.OrderLead, Names: []string{"Heal"}, Keepers: true, Hunt: h}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	want := &botclient.PartyHunt{NPC: 20001, Level: 24, Spot: "necro", Items: []int32{1804}, NonHitters: []string{"Heal"}, Receiver: "Farm"}
	if len(f.cmds) != 1 || !reflect.DeepEqual(f.cmds[0].Hunt, want) || !f.cmds[0].Keepers {
		t.Fatalf("commands %+v, want a keepers lead with the hunt", f.cmds)
	}
	st := botclient.Status{
		Spoils: true, Attacks: true, SignsEvents: []string{"ssq_event"}, EarnHour: 5,
		OrderKills: []botclient.OrderKill{{NPC: 20001, Seconds: 30, Spots: []string{"a"}}}, Sells: []int32{1804}, Found: []int32{1805},
	}
	c := partyCandidate("a", botparty.PresetFarmer, st, &l)
	if !c.Spoils || !c.Attacks || !reflect.DeepEqual(c.SignsEvents, st.SignsEvents) || c.EarnHour != 5 ||
		!reflect.DeepEqual(c.OrderKills, []botparty.OrderKill{{NPC: 20001, Seconds: 30, Spots: []string{"a"}}}) ||
		!reflect.DeepEqual(c.Sells, st.Sells) || !reflect.DeepEqual(c.Found, st.Found) {
		t.Fatalf("candidate %+v, want the status's demand fields", c)
	}
}

// TestPartyPolicyDemand: demand_parties, demand_margin and DH1's
// demand_hold and demand_cooldown set the policy's Demand.
func TestPartyPolicyDemand(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	got := Settings{DemandParties: n(1), DemandMargin: n(50), DemandHold: n(30), DemandCooldown: n(0)}.partyPolicy(botparty.DefaultPolicy()).Demand
	if want := (botparty.Demand{Parties: 1, Margin: 50, Hold: 30 * time.Minute}); got != want {
		t.Fatalf("Demand %+v, want %+v", got, want)
	}
	if got := (Settings{}).partyPolicy(botparty.DefaultPolicy()).Demand; got != botparty.DefaultDemand() {
		t.Fatalf("Demand %+v with none set, want the default", got)
	}
}
