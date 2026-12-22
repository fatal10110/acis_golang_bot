package brain

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
)

// ordersRig is a brain with the combat and orders entries, a panel link and an
// authority that obeys the GM, for a persona that names fs.
func ordersRig(t *testing.T, fs ...botclient.Feature) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(fs...)
	cfg.AttachLink()
	cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{0x20000001}})
	var table []featureEntry
	for _, e := range features() {
		if e.place == "combat" || e.place == "orders" {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	r.b.Start(t0)
	return r
}

// TestOrdersEntry holds the entry to its form: the feature PanelOrders at the
// place orders with the tag orders, an always part for the rows, and a wire.
// On, the mail, the verdict, the start, the wake's resolveOrder, the send hook,
// the heard handler and combat's Assist are supplied and the value is read by
// the layers above through peek; off, only the rows are, the mail is refused and
// no layer above finds a value.
func TestOrdersEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "orders" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeaturePanelOrders || entry.wire == nil || entry.always == nil || !slices.Equal(entry.tags, []string{"orders"}) {
		t.Fatalf("the table holds %+v for orders, want the PanelOrders feature with an always part, a wire and the tag orders", entry)
	}

	on := ordersRig(t, botclient.FeatureCombat, botclient.FeaturePanelOrders)
	if peek[*orders.Orders](on.b, "orders") == nil {
		t.Fatal("the persona names panel orders and the brain holds none")
	}
	if on.b.command == nil || on.b.verdict == nil || len(on.b.starts) != 1 || on.b.rules.calls["resolveOrder"] == nil {
		t.Error("the arms and calls of the orders are not wired")
	}
	if _, ok := on.b.sends.hooks["orderReplySent"]; !ok {
		t.Error("the send hook of the reply is not supplied")
	}
	if h := peek[*combat.Combat](on.b, "combat").Hooks(); h.Assist == nil {
		t.Error("combat's Assist is not set")
	}

	off := ordersRig(t, botclient.FeatureCombat)
	if peek[*orders.Orders](off.b, "orders") != nil || off.b.command != nil || off.b.verdict != nil || len(off.b.starts) != 0 {
		t.Error("the orders are wired for a persona that does not name them")
	}
	if h := peek[*combat.Combat](off.b, "combat").Hooks(); h.Assist != nil {
		t.Error("combat's Assist is set with the orders off")
	}
	for name, table := range map[string]map[string]rule{"play": off.b.rules.play, "store": off.b.rules.store} {
		if _, ok := table["command"]; !ok {
			t.Errorf("the always row command is missing from the %s table of a persona with the orders off", name)
		}
	}
	if _, ok := off.b.rules.play["stay"]; !ok {
		t.Error("the always row stay is missing")
	}
}

// TestOrdersMailArm holds the mail arm to the panel's commands: a logout asks
// the kernel to log out as a command (Commanded), a stay holds the bot and a
// refused one is answered; with the feature off the panel is refused at once.
func TestOrdersMailArm(t *testing.T) {
	ask := func(r *rig, c botclient.Command) error {
		t.Helper()
		m := botclient.CommandMail(c, false)
		r.b.cfg.Link().Mail() <- m
		if !r.b.MailArm(at(time.Second)) {
			t.Fatal("no mail was taken")
		}
		select {
		case err := <-m.Answer():
			return err
		default:
			t.Fatal("the command was not answered")
			return nil
		}
	}
	on := ordersRig(t, botclient.FeatureCombat, botclient.FeaturePanelOrders)
	if err := ask(on, botclient.Command{Kind: botclient.CommandLogout}); err != nil {
		t.Fatalf("logout = %v", err)
	}
	if !on.b.logout.Requested || !on.b.logout.Commanded {
		t.Errorf("logout state = %+v, want requested and commanded", on.b.logout)
	}
	if err := ask(on, botclient.Command{Kind: botclient.CommandFollow, Arg: "Nobody"}); !errors.Is(err, botclient.ErrNoPartyFeature) {
		t.Errorf("follow without the party = %v, want %v", err, botclient.ErrNoPartyFeature)
	}
	if err := ask(on, botclient.Command{Kind: botclient.CommandStay}); err != nil {
		t.Fatalf("stay = %v", err)
	}
	if a, ok := on.b.rules.play["stay"].run(at(2 * time.Second)); !ok || a.Kind() != 0 {
		t.Errorf("rule stay = %v %v, want a hold with no frame", a.Kind(), ok)
	}

	off := ordersRig(t, botclient.FeatureCombat)
	if err := ask(off, botclient.Command{Kind: botclient.CommandStay}); !errors.Is(err, ErrNoCommands) {
		t.Errorf("a command to a brain with the orders off = %v, want %v", err, ErrNoCommands)
	}
}
