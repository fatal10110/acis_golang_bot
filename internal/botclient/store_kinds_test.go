package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Creatures walking up to a store in the store kind tests.
const (
	kindsMob      int32 = 9101
	kindsFlagged  int32 = 9102
	kindsCustomer int32 = 9103
	kindsPet      int32 = 9104
)

// storeSessionSteps open a seated merchant's sell store with a session
// deadline: the opening goes out at 5 s, so the deadline falls at 10 min
// 5 s, and the store shows open at 10 s.
func storeSessionSteps() []trainerStep {
	manage := PrivateStoreManageListSell{OwnerID: selfID, Adena: 10, Candidates: []StoreItem{skinCand}}
	return []trainerStep{
		{name: "stand up", at: time.Second, wantRule: "store", wantKind: actSitStand},
		{name: "stood", at: 2 * time.Second, events: []Event{ChangeWaitType{ObjectID: selfID, Type: WaitStanding}}, wantRule: "store"},
		{name: "open", at: 5 * time.Second, wantRule: "store", wantKind: actStoreManage, wantPayload: botwire.EncodeRequestPrivateStoreManageSell()},
		{name: "title", at: 6 * time.Second, events: []Event{manage}, wantRule: "store", wantKind: actStoreTitle, wantPayload: botwire.EncodeSetPrivateStoreMsgSell("Loot for sale")},
		{name: "list", at: 7 * time.Second, wantRule: "store", wantKind: actStoreList, wantPayload: botwire.EncodeSetPrivateStoreListSell(false, []storeRow{{Object: 102, Count: 10, Price: 7}})},
		{name: "wait for the store", at: 8 * time.Second, wantRule: "store"},
		{
			// The server seats a bot opening a store.
			name: "open for business", at: 10 * time.Second,
			setup:    func(b *Brain) { b.world.Self.StoreType = storeTypeSell },
			events:   []Event{ChangeWaitType{ObjectID: selfID, Type: WaitSitting}},
			wantRule: "store",
		},
	}
}

// TestStoreSessionEnds checks the store session framework on the sell
// kind: the store opens, holds, and quits at its deadline or on an attack;
// once the server shows it closed the bot stands up, the place goes back
// with the next opening Retry away, and the play rules take over.
func TestStoreSessionEnds(t *testing.T) {
	quit := botwire.EncodeRequestPrivateStoreQuitSell()
	closed := func(b *Brain) { b.world.Self.StoreType = 0 }
	stood := []Event{ChangeWaitType{ObjectID: selfID, Type: WaitStanding}}
	const deadline = 10*time.Minute + 5*time.Second
	tests := []struct {
		name string
		// tail runs after storeSessionSteps.
		tail []trainerStep
		// endAt is when the session ended: the next opening is Retry away.
		endAt time.Duration
	}{
		{
			name: "deadline",
			tail: []trainerStep{
				{name: "hold before the deadline", at: deadline - time.Second, wantRule: "store"},
				{name: "quit at the deadline", at: deadline, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "wait for the store to close", at: deadline + time.Second, wantRule: "store"},
				{name: "stand up", at: deadline + 2*time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "wait for the stand", at: deadline + 3*time.Second, wantRule: "store"},
				{name: "stood: session over", at: deadline + 4*time.Second, events: stood},
			},
			endAt: deadline + 4*time.Second,
		},
		{
			name: "hit",
			tail: []trainerStep{
				{
					name: "quit", at: time.Minute,
					events:   []Event{Attack{AttackerID: kindsMob, Hits: []AttackHit{{TargetID: selfID, Damage: 12}}}},
					wantRule: "store", wantKind: actStoreQuit, wantPayload: quit,
				},
				{name: "stand up", at: time.Minute + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: time.Minute + 2*time.Second, events: stood},
				{name: "fight back", at: time.Minute + 3*time.Second, events: []Event{AutoAttackStart{ObjectID: selfID}}, wantRule: "attacked", wantKind: actSelect},
			},
			endAt: time.Minute + 2*time.Second,
		},
		{
			name: "combat stance",
			tail: []trainerStep{
				{name: "quit", at: time.Minute, events: []Event{AutoAttackStart{ObjectID: selfID}}, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "stand up", at: time.Minute + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: time.Minute + 2*time.Second, events: stood},
				{name: "play rules", at: time.Minute + 3*time.Second, wantRule: "attacked"},
			},
			endAt: time.Minute + 2*time.Second,
		},
		{
			name: "monster walks up",
			tail: []trainerStep{
				{name: "quit", at: time.Minute, events: []Event{MoveToPawn{ObjectID: kindsMob, TargetID: selfID, Distance: 40}}, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "stand up", at: time.Minute + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: time.Minute + 2*time.Second, events: stood},
			},
			endAt: time.Minute + 2*time.Second,
		},
		{
			name: "flagged player walks up",
			tail: []trainerStep{
				{name: "quit", at: time.Minute, events: []Event{MoveToPawn{ObjectID: kindsFlagged, TargetID: selfID, Distance: 40}}, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "stand up", at: time.Minute + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: time.Minute + 2*time.Second, events: stood},
			},
			endAt: time.Minute + 2*time.Second,
		},
		{
			name: "customer and pet walk up: no attack, the deadline ends it",
			tail: []trainerStep{
				{
					name: "hold", at: time.Minute,
					events:   []Event{MoveToPawn{ObjectID: kindsCustomer, TargetID: selfID, Distance: 40}, MoveToPawn{ObjectID: kindsPet, TargetID: selfID, Distance: 40}},
					wantRule: "store",
				},
				{name: "quit at the deadline", at: deadline, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "stand up", at: deadline + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: deadline + 2*time.Second, events: stood},
			},
			endAt: deadline + 2*time.Second,
		},
		{
			// As the merchant's store always did: the bot stays seated.
			name: "sold out before the deadline",
			tail: []trainerStep{
				{
					name: "sold out: the store closed", at: time.Minute, setup: closed,
					events:   []Event{InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: adenaStack(80)}, {State: ItemRemoved, Item: skinLoot}}}},
					wantRule: "store",
				},
				{name: "no quit at the deadline", at: deadline},
			},
			endAt: time.Minute,
		},
		{
			// A follow order arriving after the quit sends no second quit:
			// the stand finishes and the session ends.
			name: "called after the deadline quit",
			tail: []trainerStep{
				{name: "quit at the deadline", at: deadline, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "called: no second quit", at: deadline + time.Second, setup: func(b *Brain) { b.orders.follow = pcID }, wantRule: "store"},
				{name: "still no second quit", at: deadline + 2*time.Second, wantRule: "store"},
				{name: "stand up", at: deadline + 3*time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: deadline + 4*time.Second, events: stood},
			},
			endAt: deadline + 4*time.Second,
		},
		{
			name: "store never closes",
			tail: []trainerStep{
				{name: "quit at the deadline", at: deadline, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "wait for the store to close", at: deadline + storeReplyTimeout - time.Second, wantRule: "store"},
				{name: "give up", at: deadline + storeReplyTimeout},
			},
			endAt: deadline + storeReplyTimeout,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newStoreBrain(t, 1000, adenaStack(10), skinLoot)
			b.persona.Store.SessionMin, b.persona.Store.SessionMax = 10*time.Minute, 10*time.Minute
			b.world.Self.Sitting = true
			b.world.Apply(NPCInfo{ObjectID: kindsMob, NPCID: 20001, Attackable: true, Pos: Point{X: 100}}, t0)
			b.world.Objects[kindsFlagged] = &Object{Kind: KindPlayer, Name: "Flagged", PvPFlag: 1}
			b.world.Objects[kindsCustomer] = &Object{Kind: KindPlayer, Name: "Customer"}
			b.world.Objects[kindsPet] = &Object{Kind: KindNPC, NPCID: 12077, Attackable: true, Summon: true}
			runTrainerSteps(t, b, storeSessionSteps())
			if st := &b.store; !st.claimed || !st.deadline.Equal(at(deadline)) {
				t.Fatalf("open store %+v, want it claimed with its deadline at %v", *st, at(deadline))
			}
			for _, step := range tt.tail {
				runTrainerSteps(t, b, []trainerStep{step})
				if at(step.at).Before(at(tt.endAt)) && !b.store.claimed {
					t.Fatalf("%s: place released before the session ended", step.name)
				}
			}
			st := &b.store
			if st.active() || st.claimed || b.cfg.Stores.Open() != 0 || !st.deadline.IsZero() || st.threat || st.stand || !st.nextAt.Equal(at(tt.endAt+5*time.Minute)) {
				t.Errorf("store %+v, registry %d open, want it ended, released and the next opening Retry after %v", *st, b.cfg.Stores.Open(), tt.endAt)
			}
		})
	}
}

// TestStoreAttackedWhileOpening checks that an attack during an opening, or
// on a store the server shows that the bot did not open, quits it, stands
// the bot up and gives the place back.
func TestStoreAttackedWhileOpening(t *testing.T) {
	quit := botwire.EncodeRequestPrivateStoreQuitSell()
	hit := []Event{Attack{AttackerID: kindsMob, Hits: []AttackHit{{TargetID: selfID, Damage: 12}}}}
	tests := []struct {
		name  string
		setup func(b *Brain)
		steps []trainerStep
	}{
		{
			name: "waiting for the manage list",
			setup: func(b *Brain) {
				id, _ := b.cfg.Stores.claim(Point{}, false)
				b.store.claim, b.store.claimed, b.store.step, b.store.waitUntil = id, true, storeAskManage, at(2*time.Minute)
			},
			steps: []trainerStep{
				// Standing already: the session ends with the quit.
				{name: "quit", at: time.Minute, events: hit, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "session over", at: time.Minute + time.Second, events: []Event{AutoAttackStart{ObjectID: selfID}}, wantRule: "attacked", wantKind: actSelect},
			},
		},
		{
			name: "store the bot did not open",
			setup: func(b *Brain) {
				b.world.Self.StoreType, b.world.Self.Sitting = storeTypeSell, true
			},
			steps: []trainerStep{
				{name: "quit", at: time.Minute, events: hit, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "stand up", at: time.Minute + time.Second, setup: func(b *Brain) { b.world.Self.StoreType = 0 }, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: time.Minute + 2*time.Second, events: []Event{ChangeWaitType{ObjectID: selfID, Type: WaitStanding}}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newStoreBrain(t, 1000, adenaStack(10), skinLoot)
			b.world.Apply(NPCInfo{ObjectID: kindsMob, NPCID: 20001, Attackable: true, Pos: Point{X: 100}}, t0)
			tt.setup(b)
			runTrainerSteps(t, b, tt.steps)
			if st := &b.store; st.active() || st.claimed || b.cfg.Stores.Open() != 0 || st.stand {
				t.Errorf("store %+v, registry %d open, want it ended and released", *st, b.cfg.Stores.Open())
			}
		})
	}
}

// TestStoreDeadline checks the session deadline drawn at an opening.
func TestStoreDeadline(t *testing.T) {
	tests := []struct {
		name             string
		min, max         time.Duration
		wantLo, wantHi   time.Duration
		wantNoneDeadline bool
	}{
		{name: "merchant default: none", wantNoneDeadline: true},
		{name: "fixed", min: 10 * time.Minute, max: 10 * time.Minute, wantLo: 10 * time.Minute, wantHi: 10 * time.Minute},
		{name: "drawn", min: 10 * time.Minute, max: 20 * time.Minute, wantLo: 10 * time.Minute, wantHi: 20 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newStoreBrain(t, 1000)
			b.persona.Store.SessionMin, b.persona.Store.SessionMax = tt.min, tt.max
			for range 20 {
				got := b.storeDeadline(t0)
				if tt.wantNoneDeadline {
					if !got.IsZero() {
						t.Fatalf("storeDeadline = %v, want none", got)
					}
					continue
				}
				if d := got.Sub(t0); d < tt.wantLo || d > tt.wantHi {
					t.Fatalf("storeDeadline = %v after the opening, want %v to %v", d, tt.wantLo, tt.wantHi)
				}
			}
		})
	}
}
