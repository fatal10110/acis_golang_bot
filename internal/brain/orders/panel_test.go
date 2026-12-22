package orders

import (
	"errors"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPanelOrders holds the panel's commands to the present panelOrder: the
// answer of each, the orders it leaves in force and the standing order of the
// link.
func TestPanelOrders(t *testing.T) {
	cmd := func(k botclient.CommandKind, arg string) botclient.Command {
		return botclient.Command{Kind: k, Arg: arg}
	}
	tests := []struct {
		name     string
		features botclient.FeatureSet
		inParty  bool
		slotHeld bool
		// full fills the spot "far" and puts the bot under a stay first.
		full   bool
		c      botclient.Command
		queued bool
		want   error
		check  func(t *testing.T, r *rig, o *Orders)
	}{
		{name: "stay", features: orderFeatures, c: cmd(botclient.CommandStay, ""), check: func(t *testing.T, r *rig, o *Orders) {
			if !o.Staying() || o.Standing().Kind != botclient.CommandStay || r.c.slotCleared != 1 || r.c.plans != 1 {
				t.Errorf("staying %t, standing %v, slot cleared %d", o.Staying(), o.Standing().Kind, r.c.slotCleared)
			}
		}},
		{name: "go to a spot", features: orderFeatures, c: cmd(botclient.CommandGo, "far"), check: func(t *testing.T, r *rig, o *Orders) {
			if r.reg.Held(1) != 1 || o.Followed() != 0 || o.Standing().Arg != "far" || r.c.spotMoves != 1 {
				t.Errorf("far held %d, standing %+v", r.reg.Held(1), o.Standing())
			}
		}},
		{name: "go to a full spot", features: orderFeatures, c: cmd(botclient.CommandGo, "far"), full: true, want: botclient.ErrSpotFull, check: func(t *testing.T, r *rig, o *Orders) {
			if r.c.slotCleared != 0 || r.c.spotMoves != 0 || o.Standing().Kind != botclient.CommandStay || !o.Staying() {
				t.Errorf("slot cleared %d, spot moves %d, standing %v: the refused go changed the orders", r.c.slotCleared, r.c.spotMoves, o.Standing().Kind)
			}
		}},
		{name: "go to an unknown spot", features: orderFeatures, c: cmd(botclient.CommandGo, "nowhere"), want: botclient.ErrUnknownSpot, check: func(t *testing.T, r *rig, o *Orders) {
			if o.Standing().Kind != 0 || r.c.slotCleared != 0 {
				t.Errorf("a refused go changed the standing order to %+v or cleared the slot", o.Standing())
			}
		}},
		{name: "follow a player in sight", features: orderFeatures, c: cmd(botclient.CommandFollow, "player"), check: func(t *testing.T, r *rig, o *Orders) {
			if o.Following() != pcID || o.Standing().Arg != pcName || o.Whispered() {
				t.Errorf("following %d, standing %+v", o.Following(), o.Standing())
			}
		}},
		{name: "assist a player in sight", features: orderFeatures, c: cmd(botclient.CommandAssist, pcName), check: func(t *testing.T, r *rig, o *Orders) {
			if o.Assisting() != pcID || o.Following() != 0 {
				t.Errorf("assisting %d", o.Assisting())
			}
		}},
		{name: "follow a player not in sight", features: orderFeatures, c: cmd(botclient.CommandFollow, "Nobody"), want: botclient.ErrNotInSight},
		{name: "follow a player not in sight, queued", features: orderFeatures, c: cmd(botclient.CommandFollow, "Nobody"), queued: true, check: func(t *testing.T, r *rig, o *Orders) {
			if o.Following() != 0 || o.Standing().Arg != "Nobody" {
				t.Errorf("following %d, standing %+v", o.Following(), o.Standing())
			}
		}},
		{name: "follow without a party feature", features: 1 << botclient.FeaturePanelOrders, c: cmd(botclient.CommandFollow, pcName), want: botclient.ErrNoPartyFeature},
		{name: "assist without a party feature", features: 1 << botclient.FeaturePanelOrders, c: cmd(botclient.CommandAssist, pcName), want: botclient.ErrNoPartyFeature},
		{name: "lead without a party feature", features: 1 << botclient.FeaturePanelOrders, c: cmd(botclient.CommandLead, pcName), want: botclient.ErrNoPartyFeature},
		{name: "join without a party feature", features: 1 << botclient.FeaturePanelOrders, c: cmd(botclient.CommandJoin, pcName), want: botclient.ErrNoPartyFeature},
		{name: "leave from no party", features: orderFeatures, c: cmd(botclient.CommandLeave, ""), want: botclient.ErrNoParty},
		{name: "leave with a slot held clears it", features: orderFeatures, slotHeld: true, c: cmd(botclient.CommandLeave, ""), check: func(t *testing.T, r *rig, o *Orders) {
			if o.Withdrawing() || r.c.slotCleared != 1 {
				t.Errorf("withdrawing %t, slot cleared %d", o.Withdrawing(), r.c.slotCleared)
			}
		}},
		{name: "leave from a party", features: orderFeatures, inParty: true, c: cmd(botclient.CommandLeave, ""), check: func(t *testing.T, r *rig, o *Orders) {
			if !o.Withdrawing() {
				t.Error("no withdrawal asked")
			}
		}},
		{name: "logout", features: orderFeatures, c: cmd(botclient.CommandLogout, ""), check: func(t *testing.T, r *rig, o *Orders) {
			if r.c.logouts != 1 {
				t.Errorf("logouts = %d", r.c.logouts)
			}
		}},
		{name: "lead", features: orderFeatures, c: cmd(botclient.CommandLead, "Mate"), check: func(t *testing.T, r *rig, o *Orders) {
			if len(r.c.slotSet) != 1 {
				t.Errorf("slots set %v", r.c.slotSet)
			}
		}},
		{name: "unparty", features: orderFeatures, c: cmd(botclient.CommandUnparty, ""), check: func(t *testing.T, r *rig, o *Orders) {
			if r.c.unparty != 1 {
				t.Errorf("unparty = %d", r.c.unparty)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.features)
			r.c.slotHeld = tt.slotHeld
			if tt.inParty {
				r.inParty(gmID)
			}
			if tt.full {
				for {
					if _, ok := r.reg.Claim([]int{1}); !ok {
						break
					}
				}
				if err := r.panel(cmd(botclient.CommandStay, ""), false, t0); err != nil {
					t.Fatal(err)
				}
				r.c.slotCleared, r.c.reacts = 0, 0
			}
			err := r.panel(tt.c, tt.queued, t0)
			if !errors.Is(err, tt.want) {
				t.Fatalf("answer = %v, want %v", err, tt.want)
			}
			// Only an order carried out brings the decision forward.
			wantReact := 0
			if tt.want == nil {
				wantReact = 1
			}
			if r.c.reacts != wantReact {
				t.Errorf("reactions = %d, want %d", r.c.reacts, wantReact)
			}
			if tt.check != nil {
				tt.check(t, r, r.o)
			}
		})
	}
}

// TestPanelOrderKeepsTheReply holds a panel order to replace the orders in
// force but keep the reply and the withdrawal waiting.
func TestPanelOrderKeepsTheReply(t *testing.T) {
	r := newRig(t, orderFeatures)
	o := r.orders()
	o.Reply(botclient.TellAction(gmName, "x"))
	o.Withdraw()
	r.obeyed("follow", t0)
	if err := r.panel(botclient.Command{Kind: botclient.CommandStay}, false, t0); err != nil {
		t.Fatal(err)
	}
	if !o.Replying() || !o.Withdrawing() || o.Following() != 0 || o.Whispered() {
		t.Errorf("replying %t, withdrawing %t, following %d, whispered %t", o.Replying(), o.Withdrawing(), o.Following(), o.Whispered())
	}
}

// TestStandingResolves holds a queued follow to wait for its player and take
// him once he comes in sight, found by name, and keep his id in the standing
// order.
func TestStandingResolves(t *testing.T) {
	r := newRig(t, orderFeatures)
	o := r.orders()
	if err := r.panel(botclient.Command{Kind: botclient.CommandFollow, Arg: "Late"}, true, t0); err != nil {
		t.Fatal(err)
	}
	o.Resolve(at(time.Second))
	if o.Following() != 0 {
		t.Fatal("followed a player not in sight")
	}
	const lateID = int32(0x10000009)
	r.w.Apply(botclient.CharInfo{ObjectID: lateID, Name: "late", Pos: botclient.Point{X: 100}, RunSpeed: 100, WalkSpeed: 50}, at(2*time.Second))
	o.Resolve(at(2 * time.Second))
	if st := o.Standing(); o.Following() != lateID || st.Arg != "late" {
		t.Errorf("following %d, standing %+v", o.Following(), st)
	}
	if id := r.cfg.Link().Order().ID(); id != lateID {
		t.Errorf("standing id = %d, want %d", id, lateID)
	}
	o.Resolve(at(3 * time.Second))
	if o.Following() != lateID {
		t.Error("resolve changed a resolved order")
	}
}

// TestStartAppliesTheStandingOrder holds a new session to take its Bot's
// standing order: a stay holds, a go claims its spot again, and a follow or an
// assist waits for its player.
func TestStartAppliesTheStandingOrder(t *testing.T) {
	tests := []struct {
		name  string
		stand botclient.Command
		id    int32
		check func(t *testing.T, r *rig, o *Orders)
	}{
		{"none", botclient.Command{}, 0, func(t *testing.T, r *rig, o *Orders) {
			if o.Staying() {
				t.Error("staying with no order")
			}
		}},
		{"stay", botclient.Command{Kind: botclient.CommandStay}, 0, func(t *testing.T, r *rig, o *Orders) {
			if !o.Staying() || r.c.plans != 1 {
				t.Errorf("staying %t", o.Staying())
			}
		}},
		{"go", botclient.Command{Kind: botclient.CommandGo, Arg: "far"}, 0, func(t *testing.T, r *rig, o *Orders) {
			if r.reg.Held(1) != 1 || o.Followed() != 0 {
				t.Errorf("far held %d", r.reg.Held(1))
			}
		}},
		{"a go to a full spot leaves the bot to pick", botclient.Command{Kind: botclient.CommandGo, Arg: "far"}, 0, func(t *testing.T, r *rig, o *Orders) {
			if r.reg.Held(1) != 1 {
				t.Errorf("far held %d, want the one claim that filled it", r.reg.Held(1))
			}
		}},
		{"follow", botclient.Command{Kind: botclient.CommandFollow, Arg: pcName}, pcID, func(t *testing.T, r *rig, o *Orders) {
			if o.Following() != 0 {
				t.Fatal("followed before it resolved")
			}
			o.Resolve(t0)
			if o.Following() != pcID {
				t.Errorf("following %d, want %d", o.Following(), pcID)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, orderFeatures)
			if tt.name == "a go to a full spot leaves the bot to pick" {
				for {
					if _, ok := r.reg.Claim([]int{1}); !ok {
						break
					}
				}
			}
			r.cfg.Link().Stand(tt.stand, tt.id)
			o := r.orders()
			o.Start(t0)
			tt.check(t, r, o)
		})
	}
	// A brain with no link has no standing order.
	r := newRig(t, orderFeatures)
	r.cfg.AttachLink()
	New(Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: &botclient.BrainConfig{}}).Start(t0)
}

// TestPanelSlotReplacesTheStandingOrder holds a panel lead or join to drop the
// orders in force as the present setPartySlot does, keeping the reply and the
// withdrawal waiting, and a queued follow to wait for no one after it.
func TestPanelSlotReplacesTheStandingOrder(t *testing.T) {
	for _, kind := range []botclient.CommandKind{botclient.CommandLead, botclient.CommandJoin} {
		t.Run("stay then "+kind.String(), func(t *testing.T) {
			r := newRig(t, orderFeatures)
			o := r.orders()
			o.Reply(botclient.TellAction(gmName, "x"))
			o.Withdraw()
			if err := r.panel(botclient.Command{Kind: botclient.CommandStay}, false, t0); err != nil {
				t.Fatal(err)
			}
			if !o.Staying() {
				t.Fatal("not staying after a stay")
			}
			if err := r.panel(botclient.Command{Kind: kind, Arg: pcName}, false, t0); err != nil {
				t.Fatal(err)
			}
			if o.Staying() || o.Standing().Kind != 0 || !o.Replying() || !o.Withdrawing() {
				t.Errorf("staying %t, standing %v, replying %t, withdrawing %t", o.Staying(), o.Standing().Kind, o.Replying(), o.Withdrawing())
			}
			if len(r.c.slotSet) != 1 || r.c.slotSet[0].Kind != kind {
				t.Errorf("slots set %v", r.c.slotSet)
			}
		})
		t.Run("queued follow then "+kind.String(), func(t *testing.T) {
			const lateID = int32(0x10000009)
			r := newRig(t, orderFeatures)
			o := r.orders()
			if err := r.panel(botclient.Command{Kind: botclient.CommandFollow, Arg: "Late"}, true, t0); err != nil {
				t.Fatal(err)
			}
			if err := r.panel(botclient.Command{Kind: kind, Arg: pcName}, false, t0); err != nil {
				t.Fatal(err)
			}
			r.w.Apply(botclient.CharInfo{ObjectID: lateID, Name: "Late", Pos: botclient.Point{X: 900}, RunSpeed: 100, WalkSpeed: 50, Running: true}, at(time.Second))
			o.Resolve(at(2 * time.Second))
			if o.Following() != 0 || r.cfg.Link().Order().ID() != 0 {
				t.Errorf("following %d, standing id %d: the old follow came back", o.Following(), r.cfg.Link().Order().ID())
			}
		})
	}
}
