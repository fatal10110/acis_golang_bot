package botwire

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestRecordedSocial: the recorded clan frames of TestLiveClanInvite and the
// recorded HennaInfo decode to the values the server sent in them. The clan
// of the recording is "e2e60dpieok", led by "StistimoBot".
func TestRecordedSocial(t *testing.T) {
	for file, want := range map[string]Event{
		"32.bin": AskJoinPledge{RequesterID: 268501872, Clan: "e2e60dpieok"},
		"33.bin": JoinPledge{ClanID: 268508228},
		"53.bin": PledgeShowMemberListAll{ClanID: 268508228, Name: "e2e60dpieok", Leader: "StistimoBot"},
		"82.bin": PledgeShowMemberListDeleteAll{},
		"e4.bin": HennaInfo{Worn: []WornSymbol{}},
	} {
		t.Run(file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "recorded", file))
			if err != nil {
				t.Fatal(err)
			}
			got, ok, err := DecodeEvent(raw)
			if err != nil || !ok {
				t.Fatalf("DecodeEvent = %v, %v", ok, err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("DecodeEvent = %#v, want %#v", got, want)
			}
		})
	}
}

// TestRecordedPvPFields: the recorded UserInfo (04.bin) and NPCInfo (16.bin)
// captures keep a plausible collision radius, and the bot's kill counts
// are not negative. A field read from the wrong offset lands far outside.
func TestRecordedPvPFields(t *testing.T) {
	decode := func(name string) Event {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("testdata", "recorded", name))
		if err != nil {
			t.Fatal(err)
		}
		ev, ok, err := DecodeEvent(raw)
		if err != nil || !ok {
			t.Fatalf("%s: ok = %v, err = %v", name, ok, err)
		}
		return ev
	}
	u, ok := decode("04.bin").(UserInfo)
	if !ok {
		t.Fatal("04.bin is not a UserInfo")
	}
	if u.CollisionRadius != 7.5 {
		t.Errorf("UserInfo CollisionRadius = %v, want 7.5", u.CollisionRadius)
	}
	if u.PKKills != 0 || u.PvPKills != 0 || u.AllyID != 0 {
		t.Errorf("UserInfo PKKills, PvPKills, AllyID = %d, %d, %d, want 0, 0, 0", u.PKKills, u.PvPKills, u.AllyID)
	}
	n, ok := decode("16.bin").(NPCInfo)
	if !ok {
		t.Fatal("16.bin is not an NPCInfo")
	}
	if n.CollisionRadius != 13 {
		t.Errorf("NPCInfo CollisionRadius = %v, want 13", n.CollisionRadius)
	}
}
