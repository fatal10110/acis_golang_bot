package e2e

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Summon Kat the Cat (datapack skills/1100-1199.xml): level 5 calls npc
// 14115 for 5 Crystal: Grade D (1458) and 70 MP, with a 15 s cast and a
// 20 s reuse (levels 1 to 4 reuse in 6 h, too long for a run character
// that summons again on the next run).
const (
	skillSummonKat     int32 = 1111
	summonKatLevel           = 5
	summonKatNPC       int32 = 14115
	summonerLevel            = 40
	actionUnsummonServ int32 = 52 // network/summon.go: servitor unsummon
	// msgPetRefusingOrder refuses an order to a servitor out of control
	// (summon/command.go, serverpackets/systemmessage.go).
	msgPetRefusingOrder int32 = 1864
)

// summonCast bounds the cast (15 s) and the PetInfo after it.
const summonCast = 40 * time.Second

// TestLiveServitorSummon records a real summon for the servitor world
// model's replay (#757): a run character given Summon Kat the Cat and
// crystals by the GM summons on open ground, the GM spawns an orc next to
// it, and the character walks ownerWalk off: the servitor follows it
// (a DeleteObject of the servitor instead was fatal10110/acis_golang#5589,
// fixed in v0.2.11). The character then orders the servitor onto the orc
// (RequestActionUse 22): it walks to the orc, kills it, walks back to its owner (ai/summon.go
// FinishedAttack), and is unsummoned (RequestActionUse 52) (#766). The
// attack order is the brain's own encoding (botwire.ActionServitorAttack,
// #758): a 1864 refusal fails the step at once, and the servitor's swing
// at the orc serves it. Every frame about the servitor or the orc, after
// the character's first UserInfo, goes in order into the servitor
// directory of BOT_E2E_RECORD when set, else a temporary one, as
// NNN-OP.bin: those are botclient's testdata/servitor_summon fixtures.
// The orders are the scenario's own, sent as a player's client sends them,
// paced like the brain's; the brain's choice of when to send them is unit
// tested (botclient servitor_orders_test.go): a brain-run bot has no
// servitor before its summon rule (#759).
func TestLiveServitorSummon(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM)
	ctx := scenarioCtx(t, 6*time.Minute)
	gm := enterGM(t, ctx, tg)
	acc, _ := tg.Account("sv", 1)
	tap := &summonTap{}
	c := enter(t, ctx, tg, acc, character(t, acc, &botclient.HumanMystic), tap)
	self := c.Self.ObjectID
	gmToOpenGround(t, ctx, gm)
	recallClient(t, ctx, gm, c)
	onBot(t, ctx, gm, self,
		"set level "+strconv.Itoa(summonerLevel),
		fmt.Sprintf("skill set %d %d", skillSummonKat, summonKatLevel),
		fmt.Sprintf("give %d 20", crystalD),
		"heal",
	)

	var (
		summon, mob int32
		ordered     bool // the attack order went out
		struck      bool // the servitor swung at the orc after it
		refused     bool // the server answered an order with 1864
		mobDied     bool
		walked      bool // the owner set off
		followed    bool // the servitor walked after its owner, before the order
		chased      bool // the servitor walked onto the orc after the order
		back        bool // the servitor walked back to its owner after the kill
		lost        bool // the server deleted the servitor from its owner's view
		deleted     bool
	)
	track := func(ev botclient.Event) {
		switch e := ev.(type) {
		case botclient.PetInfo:
			if e.SummonType == botclient.SummonServitor && summon == 0 {
				summon = e.ObjectID
				if e.TemplateID != summonKatNPC {
					t.Errorf("summoned npc %d, want Kat the Cat %d", e.TemplateID, summonKatNPC)
				}
			}
		case botclient.Attack:
			struck = struck || (ordered && summon != 0 && e.AttackerID == summon && len(e.Hits) > 0 && e.Hits[0].TargetID == mob)
		case botclient.SystemMessage:
			refused = refused || (ordered && e.ID == msgPetRefusingOrder)
		case botclient.Die:
			mobDied = mobDied || (mob != 0 && e.ObjectID == mob)
		case botclient.MoveToLocation:
			// A summon follows and chases with plain moves, as an npc does
			// (move/controller.go MaybeStartFriendlyFollow: only a player
			// follows by pawn).
			if summon == 0 || e.ObjectID != summon {
				break
			}
			closer := dist(e.Dest, c.Pos()) < dist(e.Origin, c.Pos())
			switch {
			case mobDied:
				back = back || closer
			case ordered:
				chased = chased || !struck
			case walked:
				followed = followed || closer
			}
		case botclient.MoveToPawn:
			if summon == 0 || e.ObjectID != summon {
				break
			}
			switch {
			case e.TargetID == self && mobDied:
				back = true
			case e.TargetID == self && walked && !ordered:
				followed = true
			case e.TargetID == mob && ordered && !struck:
				chased = true
			}
		case botclient.DeleteObject:
			lost = lost || (summon != 0 && e.ObjectID == summon)
		case botclient.PetDelete:
			deleted = deleted || (summon != 0 && e.ObjectID == summon)
		}
	}
	// What was recorded is written however the scenario ends: a failed run
	// leaves its frames to look at.
	defer func() {
		dir := filepath.Join(cmp.Or(os.Getenv("BOT_E2E_RECORD"), t.TempDir()), "servitor")
		n, err := tap.write(dir, self, summon, mob)
		if err != nil {
			t.Error(err)
		}
		t.Logf("servitor %d, orc %d: %d frames recorded in %s", summon, mob, n, dir)
	}()
	if err := c.Send(ctx, botwire.EncodeRequestMagicSkillUse(skillSummonKat, false)); err != nil {
		t.Fatal(err)
	}
	watchUntilBy(t, ctx, c, "the servitor summoned", time.Now().Add(summonCast),
		func() bool { return summon != 0 }, track)

	spawned, err := gm.Spawn(ctx, vukuOrc)
	if err != nil {
		t.Fatal(err)
	}
	mob = spawned

	// The owner walks off the orc and the servitor follows it: the walk
	// that brought the servitor's DeleteObject before the server's fix.
	walked = true
	walkOffBy(t, ctx, c, c.Pos(), ownerWalk, track)
	watchUntil(t, ctx, c, "the servitor following its owner", func() bool { return followed || lost }, track)
	if err := c.Watch(ctx, servitorSettle, track); err != nil {
		t.Fatal(err)
	}
	if lost {
		t.Fatal("the server deleted the servitor from its owner's view after the owner walked off (fatal10110/acis_golang#5589)")
	}

	if err := c.Send(ctx, botwire.EncodeAction(mob, c.Pos())); err != nil {
		t.Fatal(err)
	}
	watchUntil(t, ctx, c, "the orc selected", func() bool { return c.Target() == mob }, track)
	if err := c.Send(ctx, botwire.EncodeRequestActionUse(botwire.ActionServitorAttack)); err != nil {
		t.Fatal(err)
	}
	ordered = true
	watchUntil(t, ctx, c, "the servitor swinging at the orc", func() bool { return struck || refused || lost }, track)
	switch {
	case refused:
		t.Fatal("the server refused the attack order: SystemMessage 1864")
	case lost:
		t.Fatal("the server deleted the servitor from its owner's view on its way to the orc")
	case !chased:
		t.Errorf("the servitor swung at the orc %.0f off its owner with no walk onto it", ownerWalk)
	}
	watchUntilBy(t, ctx, c, "the servitor killing the orc", time.Now().Add(2*time.Minute), func() bool { return mobDied }, track)
	gm.Forget(mob)
	watchUntil(t, ctx, c, "the servitor walking back to its owner", func() bool { return back || lost }, track)
	if lost {
		t.Fatal("the server deleted the servitor from its owner's view on its way back")
	}
	// The server refuses an unsummon while the servitor is in combat
	// (summon/command.go resolveUnsummonServitor): its stance outlasts the
	// fight by about 15 s. The order goes out again every unsummonEvery,
	// one frame each, until the PetDelete.
	next := time.Now()
	watchUntilBy(t, ctx, c, "the servitor unsummoned", time.Now().Add(unsummonBound), func() bool {
		if !deleted && time.Now().After(next) {
			if err := c.Send(ctx, botwire.EncodeRequestActionUse(actionUnsummonServ)); err != nil {
				t.Fatal(err)
			}
			next = time.Now().Add(unsummonEvery)
		}
		return deleted
	}, track)
}

// ownerWalk is how far the owner walks off its servitor and the orc: well
// past the servitor's follow offset (70, ai/summon.go summonFollowOffset)
// and the walk of the gap's report (fatal10110/acis_golang#5589).
// servitorSettle lets the servitor's follow walk end before the order.
const (
	ownerWalk      float64 = 250
	servitorSettle         = 3 * time.Second
)

// unsummonEvery spaces the unsummon orders; unsummonBound bounds them
// (the combat stance and a margin).
const (
	unsummonEvery = 5 * time.Second
	unsummonBound = 90 * time.Second
)

// summonTap keeps, in arrival order, every server frame the servitor's
// world model reads (botclient World.applyServitor and its hooks), for
// write to sort out once the ids are known. The connection's reader feeds
// it; write runs after the scenario's last read.
type summonTap struct {
	mu     sync.Mutex
	frames [][]byte // guarded by mu
}

// summonOps are the opcodes the servitor's world model reads, the
// character's UserInfo, which the replay builds its world from, and the
// moves of the character, the servitor and the orc, the walks the replay
// checks.
var summonOps = map[byte]bool{
	opcode.GameServerUserInfo: true, opcode.GameServerMoveToLocation: true, opcode.GameServerAttack: true, opcode.GameServerDie: true,
	opcode.GameServerRevive: true, opcode.GameServerMoveToPawn: true, opcode.GameServerDeleteObject: true,
	opcode.GameServerAutoAttackStart: true, opcode.GameServerAutoAttackStop: true,
	opcode.GameServerPetStatusShow: true, opcode.GameServerPetInfo: true, opcode.GameServerPetStatusUpdate: true,
	opcode.GameServerPetDelete: true, opcode.GameServerSetSummonRemainTime: true,
}

func (s *summonTap) Record(payload []byte) {
	if len(payload) == 0 || !summonOps[payload[0]] {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frames = append(s.frames, slices.Clone(payload))
}

func (*summonTap) RecordSent([]byte) {}

// write writes the character's first UserInfo and then every frame about
// the servitor or the orc, and the character's moves, into dir as NNN-OP.bin, and returns how many.
func (s *summonTap) write(dir string, self, summon, mob int32) (int, error) {
	s.mu.Lock()
	frames := slices.Clone(s.frames)
	s.mu.Unlock()
	about := func(ids ...int32) bool {
		return slices.ContainsFunc(ids, func(id int32) bool { return id != 0 && (id == summon || id == mob) })
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, err
	}
	n := 0
	for _, raw := range frames {
		ev, ok, err := botwire.DecodeEvent(raw)
		if err != nil || !ok {
			return n, fmt.Errorf("frame %#02x: decoded %v: %w", raw[0], ok, err)
		}
		keep := false
		switch e := ev.(type) {
		case botclient.UserInfo:
			keep = n == 0 && e.ObjectID == self
		case botclient.PetStatusShow, botclient.SetSummonRemainTime:
			keep = n > 0
		case botclient.PetInfo:
			keep = n > 0 && about(e.ObjectID)
		case botclient.PetStatusUpdate:
			keep = n > 0 && about(e.ObjectID)
		case botclient.PetDelete:
			keep = n > 0 && about(e.ObjectID)
		case botclient.Attack:
			ids := []int32{e.AttackerID}
			for _, h := range e.Hits {
				ids = append(ids, h.TargetID)
			}
			keep = n > 0 && about(ids...)
		case botclient.MoveToLocation:
			keep = n > 0 && (e.ObjectID == self || about(e.ObjectID))
		case botclient.MoveToPawn:
			keep = n > 0 && about(e.ObjectID, e.TargetID)
		case botclient.Die:
			keep = n > 0 && about(e.ObjectID)
		case botclient.Revive:
			keep = n > 0 && about(e.ObjectID)
		case botclient.DeleteObject:
			keep = n > 0 && about(e.ObjectID)
		case botclient.AutoAttackStart:
			keep = n > 0 && about(e.ObjectID)
		case botclient.AutoAttackStop:
			keep = n > 0 && about(e.ObjectID)
		}
		if !keep {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%03d-%02x.bin", n, raw[0])), raw, 0o600); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
