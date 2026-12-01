package botclient

import (
	"testing"
	"time"
)

// TestClassChangeNobleMidVisit checks an Olympiad bot whose class changes
// during its noblesse visit still takes noblesse at once (#883): a level 76
// Human Mystic, not noble and with no profession due, clicks the master and
// the GM's //set class 97 lands mid-visit. The server takes that class
// through adminRespawn (network/admin_set_fields.go adminSetClass): the bot
// forgets every object, the master included, for adminRespawnDelay (4 s),
// so the visit finds no master and backs off; the new class in UserInfo
// ends that wait, the back-off being for the class it was taken at.
func TestClassChangeNobleMidVisit(t *testing.T) {
	master := liveMaster
	master.ObjectID, master.Pos = masterObj, Point{X: 200}
	cardinal := UserInfo{ObjectID: selfID, Name: "bot", ClassID: olyCardinal, BaseClass: olyCardinal, Level: 76}
	talk := trainerStep{name: "talk", at: time.Second, setup: masterInSight, wantRule: "classchange", wantKind: actTalk}
	noble := masterBypass(masterObj, becomeNobleCommand)
	tests := []struct {
		name  string
		steps []trainerStep
	}{
		{
			name: "class changed before the page",
			steps: []trainerStep{
				talk,
				{name: "new class: the visit starts again", at: 2 * time.Second, events: []Event{cardinal}, wantRule: "classchange", wantKind: actTalk},
				{name: "noblesse", at: 3 * time.Second, events: []Event{masterPage(masterObj)}, wantRule: "classchange", wantKind: actBypass, wantPayload: noble},
			},
		},
		{
			name: "class changed through the GM's respawn",
			steps: []trainerStep{
				talk,
				{
					name: "respawn: the world forgotten", at: 2 * time.Second,
					events:   []Event{DeleteObject{ObjectID: selfID}, TargetUnselected{ObjectID: selfID}, DeleteObject{ObjectID: masterObj}},
					wantRule: "",
				},
				{name: "still hidden", at: 5 * time.Second},
				{name: "back with the new class", at: 6 * time.Second, events: []Event{master, cardinal}, wantRule: "classchange", wantKind: actSelect},
				{name: "talk", at: 7 * time.Second, events: []Event{MyTargetSelected{ObjectID: masterObj}}, wantRule: "classchange", wantKind: actTalk},
				{name: "noblesse", at: 8 * time.Second, events: []Event{masterPage(masterObj)}, wantRule: "classchange", wantKind: actBypass, wantPayload: noble},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newClassBrain(t, classHumanMystic, 76)
			b.persona.PvP.Olympiad = true
			b.persona.ClassChange.Builds = map[int32]int32{}
			runTrainerSteps(t, b, tt.steps)
			if !b.class.nobleAsked {
				t.Fatal("no become_noble, want one")
			}
		})
	}
}
