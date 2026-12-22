package orders

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const orderFeatures = 1<<botclient.FeaturePanelOrders | 1<<botclient.FeatureParty

// obeyed is a GM's whispered command at now.
func (r *rig) obeyed(text string, now time.Time) {
	r.t.Helper()
	r.orders().Heard(whisper(gmID, gmName, text), now)
}

// TestWhisperedOrders holds what each of a GM's whispered commands does: the
// orders it sets, the replies it asks, the hooks it calls and the session's
// hold of the order.
func TestWhisperedOrders(t *testing.T) {
	tests := []struct {
		name     string
		features botclient.FeatureSet
		inParty  bool
		slotHeld bool
		text     string
		check    func(t *testing.T, r *rig, o *Orders)
	}{
		{name: "follow", features: orderFeatures, text: "follow", check: func(t *testing.T, r *rig, o *Orders) {
			if o.Followed() != gmID || o.Following() != gmID || !o.Whispered() || r.c.slotCleared != 1 {
				t.Errorf("followed %d, whispered %t, slot cleared %d", o.Followed(), o.Whispered(), r.c.slotCleared)
			}
		}},
		{name: "assist", features: orderFeatures, text: "assist", check: func(t *testing.T, r *rig, o *Orders) {
			if o.Assisted() != gmID || o.Assisting() != gmID || !o.Whispered() {
				t.Errorf("assisted %d, whispered %t", o.Assisted(), o.Whispered())
			}
		}},
		{name: "follow without a party feature is told so", features: 1 << botclient.FeaturePanelOrders, text: "follow", check: func(t *testing.T, r *rig, o *Orders) {
			if o.Followed() != 0 || o.Whispered() || r.c.slotCleared != 0 || !o.Replying() {
				t.Errorf("followed %d, whispered %t, replying %t", o.Followed(), o.Whispered(), o.Replying())
			}
			if a, ok := o.Rule(t0); !ok || a.Kind() != botclient.ActTell {
				t.Errorf("rule = %v %v, want the whisper of the refusal", a.Kind(), ok)
			}
		}},
		{name: "stay", features: orderFeatures, text: "stay", check: func(t *testing.T, r *rig, o *Orders) {
			if !o.Staying() || !o.Whispered() || r.c.plans != 1 || r.c.slotCleared != 1 {
				t.Errorf("staying %t, whispered %t, plans dropped %d", o.Staying(), o.Whispered(), r.c.plans)
			}
		}},
		{name: "go to a known spot", features: orderFeatures, text: "go NEAR", check: func(t *testing.T, r *rig, o *Orders) {
			if r.reg.Held(0) != 1 || r.c.spotMoves != 1 || o.Followed() != 0 || o.Replying() || !o.Whispered() {
				t.Errorf("held %d, spot moves %d, replying %t", r.reg.Held(0), r.c.spotMoves, o.Replying())
			}
		}},
		{name: "go to an unknown spot is told so", features: orderFeatures, text: "go nowhere", check: func(t *testing.T, r *rig, o *Orders) {
			if a, ok := o.Rule(t0); !ok || a.Kind() != botclient.ActTell || r.c.spotMoves != 0 {
				t.Errorf("rule = %v %v, spot moves %d", a.Kind(), ok, r.c.spotMoves)
			}
		}},
		{name: "go with spots off is told so", features: orderFeatures, text: "go near", check: func(t *testing.T, r *rig, o *Orders) {
			if !o.Replying() {
				t.Error("no reply to a go the bot cannot carry out")
			}
		}},
		{name: "invite me from a bot out of the party is answered", features: orderFeatures, text: "invite me", check: func(t *testing.T, r *rig, o *Orders) {
			if !o.Replying() || o.Whispered() {
				t.Errorf("replying %t, whispered %t", o.Replying(), o.Whispered())
			}
		}},
		{name: "invite me from the leader needs no answer", features: orderFeatures, inParty: true, text: "invite me", check: func(t *testing.T, r *rig, o *Orders) {
			if o.Replying() || o.Withdrawing() {
				t.Errorf("replying %t, withdrawing %t", o.Replying(), o.Withdrawing())
			}
		}},
		{name: "leave from a party withdraws", features: orderFeatures, inParty: true, text: "leave", check: func(t *testing.T, r *rig, o *Orders) {
			if !o.Withdrawing() || r.c.slotCleared != 1 {
				t.Errorf("withdrawing %t, slot cleared %d", o.Withdrawing(), r.c.slotCleared)
			}
		}},
		{name: "leave from no party sends nothing", features: orderFeatures, text: "leave", check: func(t *testing.T, r *rig, o *Orders) {
			if o.Withdrawing() {
				t.Error("a bot in no party withdraws")
			}
		}},
		{name: "logout", features: orderFeatures, text: "logout", check: func(t *testing.T, r *rig, o *Orders) {
			if r.c.logouts != 1 || o.Whispered() {
				t.Errorf("logouts %d, whispered %t", r.c.logouts, o.Whispered())
			}
		}},
		{name: "abandon", features: orderFeatures, text: "abandon", check: func(t *testing.T, r *rig, o *Orders) {
			if len(r.c.abandoned) != 1 {
				t.Errorf("abandoned %d", len(r.c.abandoned))
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.features)
			r.c.slotHeld = tt.slotHeld
			if tt.name == "go with spots off is told so" {
				r.spots = nil
			}
			if tt.inParty {
				r.inParty(gmID)
			}
			o := r.orders()
			r.obeyed(tt.text, t0)
			if r.c.reacts != 1 {
				t.Errorf("reactions = %d, want 1", r.c.reacts)
			}
			tt.check(t, r, o)
		})
	}
}

// TestRefusedVerdictDrawsNothing holds a refused command to no reaction and
// no change, as the present obey drops it.
func TestRefusedVerdictDrawsNothing(t *testing.T) {
	r := newRig(t, orderFeatures)
	o := r.orders()
	o.Heard(whisper(pcID, pcName, "follow"), t0)
	if r.c.reacts != 0 || o.Followed() != 0 {
		t.Errorf("reactions %d, followed %d", r.c.reacts, o.Followed())
	}
}

// TestObeyVerdict holds the verdict arm to the carrying out of an answer given
// at once: the authority's verdict of a commander's tell is obeyed, and a
// refused one is dropped.
func TestObeyVerdict(t *testing.T) {
	r := newRig(t, orderFeatures)
	o := r.orders()
	for _, tt := range []struct {
		sender int32
		stays  bool
	}{{pcID, false}, {gmID, true}} {
		tell, _ := botclient.ParseTell(tt.sender, gmName, "stay")
		v, done := r.cfg.Authority.Ask(tell, t0, r.verdicts)
		if !done {
			t.Fatal("the authority's check of a tell did not answer at once")
		}
		o.Obey(v, t0)
		if o.Staying() != tt.stays {
			t.Errorf("sender %d: staying = %t, want %t", tt.sender, o.Staying(), tt.stays)
		}
	}
}

// TestWhisperedHoldsThePanel holds a GM's whispered order to refuse a lead or
// a join of the panel (ErrWhispered), which a panel order of another kind
// replaces.
func TestWhisperedHoldsThePanel(t *testing.T) {
	r := newRig(t, orderFeatures)
	r.obeyed("follow", t0)
	lead := botclient.Command{Kind: botclient.CommandLead, Arg: "Mate"}
	if err := r.panel(lead, false, at(time.Second)); !errors.Is(err, botclient.ErrWhispered) {
		t.Fatalf("lead while whispered = %v, want %v", err, botclient.ErrWhispered)
	}
	if err := r.panel(botclient.Command{Kind: botclient.CommandStay}, false, at(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if r.o.Whispered() {
		t.Error("a panel order left the whispered hold")
	}
	if err := r.panel(lead, false, at(3*time.Second)); err != nil {
		t.Fatalf("lead after the panel's stay = %v", err)
	}
	if len(r.c.slotSet) != 1 || r.c.slotSet[0] != lead {
		t.Errorf("slot set %v, want the lead", r.c.slotSet)
	}
}

// TestCraftOrderAsksTheAuthority holds a craft whisper to reach the crafting
// hook alone, which asks the authority through Ask: a GM's craft order is then
// obeyed into Hooks.CraftOrder and reacts, a player's is refused.
func TestCraftOrderAsksTheAuthority(t *testing.T) {
	for _, tt := range []struct {
		sender int32
		name   string
		want   []string
	}{
		{gmID, gmName, []string{"heard " + gmName, gmName}},
		{pcID, pcName, []string{"heard " + pcName}},
	} {
		r := newRig(t, orderFeatures)
		o := r.orders(func(h *Hooks) {
			heard := h.HeardCraft
			h.HeardCraft = func(tell botclient.Tell, now time.Time) {
				heard(tell, now)
				r.o.Ask(tell, now)
			}
		})
		o.Heard(whisper(tt.sender, tt.name, "craft sword 2"), t0)
		if !slices.Equal(r.c.crafts, tt.want) {
			t.Errorf("%s: craft calls %v, want %v", tt.name, r.c.crafts, tt.want)
		}
		if got, want := r.c.reacts, len(tt.want)-1; got != want {
			t.Errorf("%s: reactions = %d, want %d", tt.name, got, want)
		}
	}
}
