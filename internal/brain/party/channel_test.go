package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/zone"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	mateLeader  = int32(0x20000101)
	thirdLeader = int32(0x20000201)
	playerID    = int32(0x30000007)
)

// arenaPvp is a pvp over a travel map with one arena around the origin, which the
// bot stands in.
func arenaPvp(t testing.TB, r *rig) *pvp.Pvp {
	t.Helper()
	f, err := zone.NewCuboid(-1000, 1000, -1000, 1000, -1000, 1000)
	if err != nil {
		t.Fatal(err)
	}
	z, err := datapack.NewZone(f)
	if err != nil {
		t.Fatal(err)
	}
	r.cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{}, Zones: datapack.Zones{Arenas: []datapack.Zone{z}},
	}, botclient.SupplyConfig{})
	return pvp.New(pvp.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
}

// TestChannelRule: the channel asks and their pacing: the overview on opening,
// retried after ChannelRetry, then each other party's members, one per
// ChannelAskGap, and in an arena all again after ChannelRefresh.
func TestChannelRule(t *testing.T) {
	overview := botwire.EncodeRequestUserCommand(botclient.UserCommandChannelList)
	members := botwire.EncodeRequestExMPCCShowPartyMembersInfo
	type step struct {
		at   time.Duration
		ev   botclient.Event
		want []byte // nil: no ask
	}
	rows := func(leaders ...int32) botclient.ExMultiPartyCommandChannelInfo {
		e := botclient.ExMultiPartyCommandChannelInfo{}
		for _, id := range leaders {
			e.Parties = append(e.Parties, botclient.ChannelPartyRow{LeaderID: id, Count: 2})
		}
		return e
	}
	retry, refresh, ms := botclient.ChannelRetry, botclient.ChannelRefresh, time.Millisecond
	tests := []struct {
		name  string
		arena bool
		steps []step
	}{
		{"out of an arena", false, []step{
			{at: 0},
			{at: time.Second, ev: botclient.ExOpenMPCC{}, want: overview},
			{at: 1500 * ms},
			{at: 10 * time.Second},
			{at: time.Second + retry, want: overview},
			{at: 20 * time.Second, ev: rows(selfID, thirdLeader, mateLeader), want: members(mateLeader)},
			{at: 20*time.Second + 500*ms},
			{at: 21 * time.Second, want: members(thirdLeader)},
			{at: 22 * time.Second, ev: botclient.ExMPCCShowPartyMemberInfo{Members: []botclient.ChannelMember{{ObjectID: thirdLeader}}}},
			{at: 23 * time.Second, ev: botclient.ExMPCCPartyInfoUpdate{LeaderID: 600, Count: 1, Added: true}, want: members(600)},
			// mateLeader never answered: asked again after ChannelRetry.
			{at: 20*time.Second + retry, want: members(mateLeader)},
			{at: 36 * time.Second, ev: botclient.ExMPCCShowPartyMemberInfo{Members: []botclient.ChannelMember{{ObjectID: mateLeader}, {ObjectID: playerID}}}},
			// 600's list never came either: asked again, then answered.
			{at: 23*time.Second + retry, want: members(600)},
			{at: 39 * time.Second, ev: botclient.ExMPCCShowPartyMemberInfo{Members: []botclient.ChannelMember{{ObjectID: 600}}}},
			// Out of an arena a list is not refreshed.
			{at: 5 * time.Minute},
		}},
		{"in an arena", true, []step{
			{at: 0, ev: botclient.ExOpenMPCC{}, want: overview},
			{at: time.Second, ev: rows(selfID, mateLeader), want: members(mateLeader)},
			{at: 2 * time.Second, ev: botclient.ExMPCCShowPartyMemberInfo{Members: []botclient.ChannelMember{{ObjectID: mateLeader}, {ObjectID: playerID}}}},
			{at: time.Second + refresh - ms},
			{at: time.Second + refresh, want: overview},
			{at: time.Second + refresh + 100*ms, ev: rows(selfID, mateLeader)},
			{at: 2*time.Second + refresh, want: members(mateLeader)},
			{at: 3*time.Second + refresh},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if tt.arena {
				r.p = New(Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Pvp: arenaPvp(t, r), Allow: func(botclient.Action, time.Time) bool { return true }})
			}
			r.w.Apply(window(selfID, mateID), t0)
			for _, s := range tt.steps {
				now := at(s.at)
				if s.ev != nil {
					r.w.Apply(s.ev, now)
				}
				a, ok := r.p.ChannelRule(now)
				switch {
				case s.want == nil && ok:
					t.Fatalf("%v: ask % x, want none", s.at, a.Payload())
				case s.want != nil && (!ok || !isFrame(a, botclient.ActChannelAsk, s.want)):
					t.Fatalf("%v: ask %v % x, want % x", s.at, ok, a.Payload(), s.want)
				}
			}
		})
	}
}

// TestChannelRuleOwnParty: the bot's own party, whoever leads it, is never asked for.
func TestChannelRuleOwnParty(t *testing.T) {
	r := newRig(t)
	r.w.Apply(window(mateLeader, mateLeader), t0)
	r.w.Apply(botclient.ExOpenMPCC{}, t0)
	r.w.Apply(botclient.ExMultiPartyCommandChannelInfo{Parties: []botclient.ChannelPartyRow{
		{LeaderID: selfID, Count: 2}, {LeaderID: mateLeader, Count: 2},
	}}, t0)
	if a, ok := r.p.ChannelRule(at(time.Second)); ok {
		t.Errorf("asked % x, want no ask: both parties are the bot's own", a.Payload())
	}
}

// TestChannelRulePaced: an ask the pacer holds back changes no state, and goes out the
// moment the pacer lets it.
func TestChannelRulePaced(t *testing.T) {
	r := newRig(t)
	r.w.Apply(botclient.ExOpenMPCC{}, t0)
	r.allow = false
	if _, ok := r.p.ChannelRule(at(time.Second)); ok {
		t.Fatal("an ask went out through a closed pacer")
	}
	r.allow = true
	if a, ok := r.p.ChannelRule(at(1100 * time.Millisecond)); !ok || a.Kind() != botclient.ActChannelAsk {
		t.Errorf("after the pacer opened: %v %v, want the overview at once", ok, a.Kind())
	}
}
