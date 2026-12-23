package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// clock is the spots' clock for a walker that sets no timer.
type clock struct{}

func (clock) Now() time.Time                         { return t0 }
func (clock) NewTimer(time.Duration) botclient.Timer { panic("party: no timer") }

// TestPacingHandoverAsk: a handover ask the pacer holds back is not counted: the
// next decision asks the same player, not one HandoverWait later.
func TestPacingHandoverAsk(t *testing.T) {
	r := newRig(t)
	r.slot(joinSlot("Leader Mate"))
	r.feed(window(selfID, mateID, talbotID), t0)
	r.allow = false
	if a, ok := r.rule(2 * time.Second); ok {
		t.Fatalf("an ask went out through a closed pacer: %v", a.Kind())
	}
	r.allow = true
	a, ok := r.rule(3 * time.Second)
	if !ok || !isFrame(a, botclient.ActChangeLeader, botwire.EncodeRequestChangePartyLeader("Talbot")) {
		t.Errorf("after the pacer opened: %v %v, want the ask to Talbot at once", ok, a.Kind())
	}
}

// TestPacingChannelMembers: the member-list ask of the channel rule goes through
// the pacer too, and a held one is asked as soon as the pacer lets it.
func TestPacingChannelMembers(t *testing.T) {
	r := newRig(t)
	r.w.Apply(botclient.ExOpenMPCC{}, t0)
	if a, ok := r.p.ChannelRule(at(time.Second)); !ok || a.Kind() != botclient.ActChannelAsk {
		t.Fatalf("the overview: %v %v", ok, a.Kind())
	}
	r.w.Apply(botclient.ExMultiPartyCommandChannelInfo{Parties: []botclient.ChannelPartyRow{{LeaderID: mateLeader, Count: 2}}}, at(2*time.Second))
	r.allow = false
	if _, ok := r.p.ChannelRule(at(20 * time.Second)); ok {
		t.Fatal("a member-list ask went out through a closed pacer")
	}
	r.allow = true
	a, ok := r.p.ChannelRule(at(20*time.Second + botclient.ChannelAskGap))
	if !ok || !isFrame(a, botclient.ActChannelAsk, botwire.EncodeRequestExMPCCShowPartyMembersInfo(mateLeader)) {
		t.Errorf("after the pacer opened: %v %v, want the ask for the mate's party", ok, a.Kind())
	}
}

// TestOustedClearedOnDispersal: a party that disperses and forms again, its dropped
// member back in it, expels the member again: the ousted are not carried over.
func TestOustedClearedOnDispersal(t *testing.T) {
	r := newRig(t)
	r.slot(leadSlot("Abel Beth"))
	r.feed(window(selfID, abelID, bethID), t0)
	r.slot(leadSlot("Abel"))
	oust := botwire.EncodeRequestOustPartyMember("Beth")
	if a, ok := r.rule(time.Second); !ok || !isFrame(a, botclient.ActOustParty, oust) {
		t.Fatalf("first: %v %v, want the oust of Beth", ok, a.Kind())
	}
	r.feed(botclient.PartySmallWindowDeleteAll{}, at(2*time.Second))
	r.feed(window(selfID, abelID, bethID), at(3*time.Second))
	if a, ok := r.rule(4 * time.Second); !ok || !isFrame(a, botclient.ActOustParty, oust) {
		t.Errorf("after the party formed again: %v %v, want the oust of Beth again", ok, a.Kind())
	}
}

// TestInviteWaitsAfterAccept: a member who answered yes is not invited again before
// its window add; its place stays its own for InviteWait, then a lost add frees it.
func TestInviteWaitsAfterAccept(t *testing.T) {
	r := newRig(t)
	r.slot(leadSlot("Abel"))
	r.wantInvited("first", []string{"Abel"}, 0)
	r.feed(botclient.JoinParty{Response: 1}, at(time.Second))
	r.wantInvited("before the add", nil, 2*time.Second, 10*time.Second)
	wait := r.cfg.Persona.Lead.WithDefaults().InviteWait
	r.wantInvited("a lost add", []string{"Abel"}, time.Second+wait)
}

// TestSpotJoinBeside: a bot farming beside a full spot gives it back on joining a
// party it does not lead, as one holding the spot does.
func TestSpotJoinBeside(t *testing.T) {
	r := newRig(t)
	n := openNav(t)
	r.w.SetGround(n.Engine)
	r.w.Self.Level, r.w.Self.RunSpeed = 20, 120
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 1000, Y: 2000}}, t0)
	r.cfg.Persona.Spots.Overflow, r.cfg.Persona.Spots.Beside = false, true
	r.spots.SetWalker(walk.New(r.w, clock{}, nil, botmetrics.NewRegistry().NewBot(), n, walk.Hooks{}))
	// The spot of its level is full of other bots: this one farms beside it.
	reg := botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "near", Center: datapack.Point{X: 2500, Y: 2000}, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 9},
	}, 1)
	r.cfg.Spots = reg
	reg.ClaimN([]int{0}, 3)
	r.spots.Rule(at(time.Second))
	if f := r.spots.Farm(); !f.Beside || f.Held {
		t.Fatalf("farm %+v why %q, want a spot farmed beside", f, r.spots.Why())
	}
	r.feed(window(talbotID, talbotID), at(2*time.Second))
	if f := r.spots.Farm(); f.Beside || f.Held {
		t.Errorf("farm %+v after joining a player's party, want the spot given back", f)
	}
}
