package orders

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/chat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	gmID   = int32(0x10000002)
	pcID   = int32(0x10000003)
	gmName = "Gm"
	pcName = "Player"
)

// calls records what the hooks of an Orders were asked: the tests set a hook
// only when they read its call.
type calls struct {
	slotCleared             int
	slotHeld                bool
	slotSet                 []botclient.Command
	unparty, plans, watch   int
	mates, spotMoves        int
	joins, inviteMes, duels []string
	crafts, abandoned       []string
	clan, whispers          []string
	whisperTaken            bool
	logouts, reacts         int
	assistTarget            int32
	allow                   bool
}

// rig is an Orders as the kernel builds it: a world with the bot and a GM
// beside it, a persona, the panel's link and an authority that obeys the GM
// alone.
type rig struct {
	t     *testing.T
	w     *botclient.World
	cfg   *botclient.BrainConfig
	spots *spots.Spots
	// chat is the whisper reply of the persona's chat, nil for none.
	chat *chat.Chat
	reg  *botclient.SpotRegistry
	c    *calls
	o    *Orders
	// verdicts is the channel of the authority's late answers.
	verdicts chan botclient.Verdict
}

// newRig is a persona with the features set names (zero: panel orders and
// party) and every hook recording into the rig's calls.
func newRig(t *testing.T, features botclient.FeatureSet) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "Bot"}, t0)
	w.Apply(botclient.CharInfo{ObjectID: gmID, Name: gmName, Pos: botclient.Point{X: 2000}, RunSpeed: 100, WalkSpeed: 50, Running: true}, t0)
	w.Apply(botclient.CharInfo{ObjectID: pcID, Name: pcName, Pos: botclient.Point{X: 900}, RunSpeed: 100, WalkSpeed: 50, Running: true}, t0)
	cfg := &botclient.BrainConfig{Persona: botclient.DefaultPersona()}
	cfg.Persona.Features = features
	cfg.AttachLink()
	cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{gmID}})
	r := &rig{t: t, w: w, cfg: cfg, c: &calls{allow: true, slotHeld: false}, verdicts: make(chan botclient.Verdict, 4)}
	r.reg = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "near", Center: datapack.Point{X: 2500, Y: 2000}, MinLevel: 1, MaxLevel: 80, MaximumNPCs: 3},
		{Maker: "far", Center: datapack.Point{X: 5000, Y: 2000}, MinLevel: 1, MaxLevel: 80, MaximumNPCs: 3},
	}, 1)
	cfg.Spots = r.reg
	r.spots = spots.New(spots.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
	return r
}

// orders builds the value on first use, so a test sets the persona and the
// spot registry first.
func (r *rig) orders(hooks ...func(*Hooks)) *Orders {
	if r.o != nil {
		return r.o
	}
	c := r.c
	h := Hooks{
		ClearSlot:           func() bool { c.slotCleared++; return c.slotHeld },
		SetSlot:             func(cmd botclient.Command) { c.slotSet = append(c.slotSet, cmd) },
		Unparty:             func() { c.unparty++ },
		HeardJoin:           func(t botclient.Tell, _ time.Time) { c.joins = append(c.joins, t.Name()) },
		InviteMe:            func(t botclient.Tell, _ time.Time) { c.inviteMes = append(c.inviteMes, t.Name()) },
		DropWatch:           func() { c.watch++ },
		DropPlans:           func() { c.plans++ },
		AssistTarget:        func() int32 { return c.assistTarget },
		StayLeavesMateDrops: func(time.Time) { c.mates++ },
		ToSpot:              func(time.Time) { c.spotMoves++ },
		CraftOrder:          func(t botclient.Tell, _ time.Time) { c.crafts = append(c.crafts, t.Name()) },
		HeardCraft:          func(t botclient.Tell, _ time.Time) { c.crafts = append(c.crafts, "heard "+t.Name()) },
		HeardClan:           func(e botclient.CreatureSay, _ time.Time) { c.clan = append(c.clan, e.Name) },
		AbandonProject:      func() { c.abandoned = append(c.abandoned, "abandon") },
		HeardDuel:           func(t botclient.Tell, _ time.Time) { c.duels = append(c.duels, t.Name()) },
		WhisperHeard: func(e botclient.CreatureSay, _ time.Time) bool {
			c.whispers = append(c.whispers, e.Name)
			return c.whisperTaken
		},
	}
	for _, f := range hooks {
		f(&h)
	}
	r.o = New(Deps{
		World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg, Spots: r.spots, Chat: r.chat, Verdicts: r.verdicts,
		React:  func(time.Time) { c.reacts++ },
		Logout: func(time.Time) { c.logouts++ },
		Allow:  func(botclient.Action, time.Time) bool { return c.allow },
		Hooks:  h,
	})
	return r.o
}

// whisper is a player's whisper line.
func whisper(from int32, name, text string) botclient.CreatureSay {
	return botclient.CreatureSay{ObjectID: from, Type: botclient.ChatTell, Name: name, Text: text}
}

// panel hands c to the orders as the mail arm does and returns the answer.
func (r *rig) panel(c botclient.Command, queued bool, now time.Time) error {
	r.t.Helper()
	m := botclient.CommandMail(c, queued)
	r.orders().Command(m, now)
	select {
	case err := <-m.Answer():
		return err
	default:
		r.t.Fatalf("the order %s was not answered", c)
		return nil
	}
}

// inParty puts the bot in a party led by leader.
func (r *rig) inParty(leader int32) {
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: leader, Members: []botclient.PartyMember{{ObjectID: leader, Name: gmName}, {ObjectID: selfID, Name: "Bot"}}}, t0)
}
