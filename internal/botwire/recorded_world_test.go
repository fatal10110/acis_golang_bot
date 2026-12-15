package botwire

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestRecordedWorld: the recorded character, world, movement and combat
// frames decode to the values the server sent in them.
func TestRecordedWorld(t *testing.T) {
	const bot = 268512473
	for file, want := range map[string]Event{
		"01.bin": MoveToLocation{ObjectID: 268445660, Dest: Point{X: 24670, Y: 13681, Z: -3632}, Origin: Point{X: 24708, Y: 13698, Z: -3640}},
		"04.bin": UserInfo{
			ObjectID: bot, Name: "NaegemaeBot", Pos: Point{X: 28377, Y: 10916, Z: -4224},
			Race: 2, BaseClass: 38, ClassID: 38, Level: 1,
			HP: 95, MaxHP: 95, MP: 58, MaxMP: 87, MaxCP: 47, Load: 4610, MaxLoad: 62100, InvLimit: 80,
			RunSpeed: 125, WalkSpeed: 87, SwimSpeed: 51, Running: true,
			PAtkSpd: 390, PAtk: 2, PDef: 52, Evasion: 29, Accuracy: 33,
			STR: 23, DEX: 23, CON: 24, INT: 44, WIT: 19, MEN: 37,
			Critical: 41, MAtk: 9, CastSpd: 316, MDef: 53,
			CollisionRadius: 7.5, CollisionHeight: 24,
		},
		"0e.bin": StatusUpdate{ObjectID: bot, Set: StatusLoad, Load: 4610},
		"12.bin": DeleteObject{ObjectID: 268445625},
		"16.bin": NPCInfo{
			ObjectID: 268445619, NPCID: 20529, Attackable: true, Pos: Point{X: 25186, Y: 9698, Z: -3680}, Heading: 40273,
			RunSpeed: 118, WalkSpeed: 24, Running: true, CollisionRadius: 13,
		},
		"2f.bin": ChangeWaitType{ObjectID: 268512478, Type: WaitSitting, Pos: Point{X: -56693, Y: -113610, Z: -690}},
		"58.bin": SkillList{Skills: []KnownSkill{
			{ID: 118, Level: 1, Passive: true},
			{ID: 163, Level: 1, Passive: true},
			{ID: 194, Level: 1, Passive: true},
			{ID: 214, Level: 1, Passive: true},
			{ID: 1177, Level: 1},
			{ID: 1216, Level: 1},
			{ID: 1320, Level: 1, Passive: true},
			{ID: 1322, Level: 1},
		}},
		"64.bin": SystemMessage{ID: 34},
		"c1.bin": SkillCoolTime{Timers: []SkillTimer{}},
		"f3.bin": EtcStatusUpdate{},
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
