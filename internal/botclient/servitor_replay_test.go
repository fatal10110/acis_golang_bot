package botclient

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestServitorRecordedReplay replays a real summon recorded on the live
// server (e2e TestLiveServitorSummon, testdata/servitor_summon): a run
// character's first UserInfo, then its own moves and every frame about its
// Kat the Cat (npc 14115) and the orc it was ordered onto, in arrival
// order, until it was unsummoned. Each frame decodes whole into the world
// built from the UserInfo; the servitor appears with the PetInfo, holds
// the orc as its target while it fights, drops it when the orc dies, and
// is gone after the PetDelete. The servitor's walks are required (#766,
// since fatal10110/acis_golang#5589 was fixed): after its owner walking
// off, onto the orc, and back to its owner after the kill. A summon walks
// with plain moves, never a MoveToPawn (move/controller.go
// MaybeStartFriendlyFollow), so a walk is told by where it ends: by its
// owner's walk end, or where the servitor swung first. The world reads
// them so (#959): the follow walks drop the target, the walk onto the orc
// the bot selected takes it as the attack order's answer, and the walks
// carry the servitor to where the next PetInfo shows it. The recording
// holds neither the orc's NPCInfo nor the bot's selection of it: both are
// seeded from the orc's first walk.
func TestServitorRecordedReplay(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "servitor_summon", "*.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) < 2 {
		t.Fatalf("%d recorded frames: the fixture is missing", len(paths))
	}
	frames := make([]Event, len(paths))
	for i, path := range paths { // Glob sorts: NNN-OP.bin in arrival order
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		ev, ok, err := botwire.DecodeEvent(raw)
		if err != nil || !ok {
			t.Fatalf("%s: DecodeEvent = %v, %v", filepath.Base(path), ok, err)
		}
		frames[i] = ev
	}
	ui, ok := frames[0].(UserInfo)
	if !ok {
		t.Fatalf("first frame is %T, want the character's UserInfo", frames[0])
	}
	w, _ := NewWorld(Self{ObjectID: ui.ObjectID, Name: ui.Name}, t0)
	w.Apply(ui, t0)

	// followNear is how close to its owner's walk end a follow walk ends:
	// the follow offset (70, ai/summon.go summonFollowOffset) and both
	// footprints, with a margin. chaseNear is how close to its first swing
	// the walk onto the orc ends: the servitor's reach and both footprints.
	const followNear, chaseNear = 150, 100
	var (
		summon, mob     int32
		fought, mobDied bool
		owner           *Point // the owner's last walk end
		// out and back are the follow walks after the owner before the
		// fight and after the kill; ends the other walks before the first
		// swing, which one of ends onto the orc.
		out, back bool
		ends      []Point
	)
	for i, ev := range frames[1:] {
		now := at(time.Duration(i+1) * 100 * time.Millisecond)
		if e, ok := ev.(MoveToLocation); ok && summon != 0 && e.ObjectID != ui.ObjectID && e.ObjectID != summon && w.Target == 0 {
			w.Apply(NPCInfo{ObjectID: e.ObjectID, NPCID: 20001, Attackable: true, Pos: e.Origin}, now)
			w.Target = e.ObjectID
		}
		if p, ok := ev.(PetInfo); ok && w.Servitor != nil {
			if got := w.Servitor.Position(now.Add(time.Minute)); got != p.Pos {
				t.Errorf("frame %d PetInfo at %v: the servitor's walks put it at %v", i+1, p.Pos, got)
			}
		}
		w.Apply(ev, now)
		s := w.Servitor
		switch e := ev.(type) {
		case PetInfo:
			if s == nil || s.ObjectID != e.ObjectID || s.TemplateID != 14115 || s.MaxHP <= 0 || s.PAtk <= 0 || s.Level <= 0 || s.Speed <= 0 {
				t.Fatalf("frame %d PetInfo: servitor %+v", i+1, s)
			}
			summon = s.ObjectID
		case SetSummonRemainTime:
			if s == nil || s.Lifetime != 20*time.Minute || s.Remaining <= 0 || s.Remaining > s.Lifetime {
				t.Errorf("frame %d SetSummonRemainTime: servitor %+v", i+1, s)
			}
		case Attack:
			if e.AttackerID != summon || len(e.Hits) == 0 {
				break
			}
			if hit := e.Hits[0].TargetID; s.Target != hit {
				t.Errorf("frame %d: the servitor swung at %d, target %d", i+1, hit, s.Target)
			}
			if !fought {
				mob, fought = e.Hits[0].TargetID, true
				if !slices.ContainsFunc(ends, func(p Point) bool { return dist2D(p, e.Pos) <= chaseNear }) {
					t.Errorf("frame %d: the servitor swung at %v, no walk onto the orc before (walks ending at %v)", i+1, e.Pos, ends)
				}
			}
		case Die:
			if mob != 0 && e.ObjectID == mob {
				mobDied = true
				if s.Target != 0 {
					t.Errorf("frame %d: the orc died, servitor target %d", i+1, s.Target)
				}
			}
		case MoveToLocation:
			switch {
			case e.ObjectID == ui.ObjectID:
				owner = &e.Dest
			case summon == 0 || e.ObjectID != summon:
			case owner != nil && dist2D(e.Dest, *owner) <= followNear:
				out, back = out || !fought, back || mobDied
				if s.Target != 0 {
					t.Errorf("frame %d: the servitor walks after its owner, target %d", i+1, s.Target)
				}
			case !fought:
				ends = append(ends, e.Dest)
				if s.Target != w.Target {
					t.Errorf("frame %d: the servitor walks onto the orc, target %d, want %d", i+1, s.Target, w.Target)
				}
			}
		case PetDelete:
			if s != nil {
				t.Errorf("frame %d PetDelete: servitor %+v kept", i+1, s)
			}
		}
	}
	if summon == 0 || !fought || !mobDied {
		t.Errorf("recording: summon %d, fought %v, orc died %v", summon, fought, mobDied)
	}
	if !out || !back {
		t.Errorf("recording: follow walk after the owner %v, back to it after the kill %v", out, back)
	}
	if w.Servitor != nil {
		t.Errorf("after the recording: servitor %+v, want none (unsummoned)", w.Servitor)
	}
}
