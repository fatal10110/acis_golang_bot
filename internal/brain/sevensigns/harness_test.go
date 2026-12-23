package sevensigns

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

type Point = botclient.Point

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

const (
	selfID    = int32(0x10000001)
	priestObj = int32(0x20000040)
	priestNPC = int32(31085)
)

// fakeClock is a botclient.Clock that never fires: the errand sets no timer.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("sevensigns: the errand sets no timer")
}

// rig is a SevenSigns on a bot named bot7, a first-profession class, at the
// world's origin with no navigation: every straight line is open.
type rig struct {
	t       testing.TB
	world   *botclient.World
	persona *botclient.Persona
	s       *SevenSigns
	reg     *botmetrics.Registry
}

// newRig is a member of the Seven Signs stocking 40 CP Potions, with the Dusk
// Priestess priestObj in sight at (100, 0).
func newRig(t testing.TB) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 40, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.ClassID = 100, 100, 100, 100, 1
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: priestObj, NPCID: priestNPC, Pos: Point{X: 100}}, t0)
	w.Inventory.Items = make(map[int32]botclient.Item)
	persona := &botclient.Persona{}
	persona.SevenSigns = botclient.SevenSignsPolicy{Members: []string{"bot7"}, MaxMembers: 1}
	persona.PvP.CPStock, persona.Supply.Refill = 40, 50
	cfg := &botclient.BrainConfig{}
	reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: errand.GiveUpNames()})
	metrics := reg.NewBot()
	wk := walk.New(w, &fakeClock{now: t0}, nil, metrics, nil, walk.Hooks{})
	meter := usemeter.New(usemeter.Deps{World: w, Persona: persona})
	s := New(Deps{
		World: w, Persona: persona, Cfg: cfg,
		Visitor:  errand.NewVisitor(errand.Config{World: w, Walker: wk, Cfg: cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: errand.NewRecorder(w, nil, metrics), Walker: wk,
		Pvp: pvp.New(pvp.Deps{World: w, Persona: persona, Cfg: cfg, Meter: meter}),
	})
	return &rig{t: t, world: w, persona: persona, s: s, reg: reg}
}

// carry puts count of template id in the bag, as stack obj.
func (r *rig) carry(obj, id, count int32) {
	r.world.Inventory.Items[obj] = botclient.Item{ObjectID: obj, TemplateID: id, Count: count}
}

// page hands the errand the priestess's page html, as the kernel does: the world
// keeps it first, then the handler.
func (r *rig) page(html string, now time.Time) {
	r.t.Helper()
	ev := botclient.NpcHtmlMessage{ObjectID: priestObj, HTML: html}
	r.world.Apply(ev, now)
	r.s.Page(ev, now)
}

// list hands the errand a page of a multisell list.
func (r *rig) list(ev botclient.MultiSellList, now time.Time) {
	r.world.Apply(ev, now)
	r.s.List(ev)
}

// rule is one decision at now, the frame it wrote told to the errand as the
// kernel's send does.
func (r *rig) rule(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.s.Rule(now)
	if ok && a.Kind() != botclient.ActHold {
		r.s.Sent(a, now)
	}
	return a, ok
}

// open starts the visit at the priestess in sight and puts it on an open page, as
// the walk and the talk leave it.
func (r *rig) open() {
	r.t.Helper()
	if !r.s.start(t0) {
		r.t.Fatal("no visit starts for a member with the priestess in sight")
	}
	r.s.v.Reopen(true)
}

// giveUps are the give-ups of the Seven Signs errand so far, by step and reason.
func (r *rig) giveUps(now time.Time) map[string]uint64 {
	out := map[string]uint64{}
	for k, n := range r.reg.Collect(now).ErrandGiveUps {
		if len(k) > 6 && k[:6] == "signs/" && n > 0 {
			out[k] = n
		}
	}
	return out
}

// link is a link of the priestess's page.
func link(cmd string) string {
	return `<a action="bypass -h npc_` + strconv.Itoa(int(priestObj)) + `_` + cmd + `">x</a><br>`
}

// bypassOf is the frame that sends link cmd of the priestess's page.
func bypassOf(cmd string) Action { return errand.BypassTo(priestObj, errand.NPCBypass(priestObj, cmd)) }
