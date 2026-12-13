package botclient

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// TestMeter plays events into a world with no brain, after an entry with exp
// 1000, and checks the session's figures.
func TestMeter(t *testing.T) {
	die := Die{ObjectID: selfID}
	revive := Revive{ObjectID: selfID}
	exp := func(n int64) Event { return UserInfo{ObjectID: selfID, Exp: n, HP: 10, MaxHP: 20} }
	adena := func(id, item, number int32) Event { return SystemMessage{ID: id, Item: item, Number: number} }
	const played = 90 * time.Minute
	tests := []struct {
		name   string
		events []Event
		want   SessionFigures
	}{
		{"nothing happened", nil, SessionFigures{}},
		{
			"entered dead, then died once more",
			[]Event{ItemList{}, die, SkillCoolTime{}, ActionFailed{}, revive, die},
			SessionFigures{EntryDeaths: 1, Deaths: 1},
		},
		{"a death after the entry's cool times", []Event{SkillCoolTime{}, die}, SessionFigures{Deaths: 1}},
		{"a death after the entry's last frame", []Event{ActionFailed{}, die}, SessionFigures{Deaths: 1}},
		{"a death after entering dead", []Event{die, revive, die}, SessionFigures{EntryDeaths: 1, Deaths: 1}},
		{"a repeated Die", []Event{SkillCoolTime{}, die, die}, SessionFigures{Deaths: 1}},
		{"two deaths", []Event{SkillCoolTime{}, die, revive, die}, SessionFigures{Deaths: 2}},
		{"another's death", []Event{SkillCoolTime{}, Die{ObjectID: npcID}}, SessionFigures{}},
		{"exp gained", []Event{exp(1400), exp(1900)}, SessionFigures{Exp: 900}},
		{"exp lost to a death", []Event{exp(1200), exp(400)}, SessionFigures{Exp: -600}},
		{
			"adena the notices name",
			[]Event{
				adena(msgPickedUpS1, adenaID, 0), // 1
				adena(msgPickedUpS2S1, adenaID, 20),
				adena(msgEarnedS1Adena, 0, 300),
				adena(msgEarnedS2S1S, adenaID, 4000),
				adena(msgEarnedItemS1, adenaID, 0), // 1
				adena(msgPetPickedAdena, 0, 50000),
				adena(msgEarnedS1Adena, 0, 0), // a party share under 1
			},
			SessionFigures{Adena: 54322},
		},
		{
			"notices of other items",
			[]Event{
				adena(msgPickedUpS1, 1869, 0),
				adena(msgPickedUpS2S1, 1869, 20),
				adena(msgEarnedS2S1S, 1869, 20),
				adena(msgEarnedItemS1, 1869, 0),
				adena(msgDeathPenaltyLevelAdded, 0, 4),
			},
			SessionFigures{},
		},
		{
			"an inventory change is no adena earned",
			[]Event{InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: Item{ObjectID: 9, TemplateID: adenaID, Count: 500}}}}},
			SessionFigures{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := UserInfo{ObjectID: selfID, Exp: 1000, HP: 10, MaxHP: 20}
			w := buildWorld(Self{ObjectID: selfID}, []Event{info}, t0)
			for _, ev := range tt.events {
				w.Apply(ev, t0)
			}
			want := tt.want
			want.Played = played
			if got := w.Figures(played); got != want {
				t.Errorf("figures = %+v, want %+v", got, want)
			}
		})
	}
}

// runBotFrozen is runBot with the time frozen while a session is live: the
// brain's timers fire there, but only the server's script moves the clock.
func runBotFrozen(ctx context.Context, b *Bot, clock *fakeClock) error {
	errc := make(chan error, 1)
	go func() { errc <- b.Run(ctx) }()
	for {
		select {
		case err := <-errc:
			return err
		case <-clock.armed:
			b.mu.Lock()
			playing := b.inSession
			b.mu.Unlock()
			if playing && ctx.Err() == nil {
				clock.advanceWithin(0)
			} else {
				clock.advanceToNext()
			}
		}
	}
}

// TestMeterSessionLine: each session reports its figures once as it ends,
// with its time in the world on the bot's clock.
func TestMeterSessionLine(t *testing.T) {
	played := gameScript{
		events: []Event{SkillCoolTime{}, SystemMessage{ID: msgEarnedS1Adena, Number: 700}},
		hangUp: true,
	}
	n := &fakeNet{games: []gameScript{played}, cancelAt: 2}
	b, clock, ctx := startBot(t, true, n)
	// The reader holds its events until the brain's timers have fired many
	// times, then moves the clock 90 s: that is all of the session's time,
	// however often the timers fire.
	n.games[0].lag = func(closed <-chan struct{}) {
		from := -1
		clock.waitFor(closed, func(_ time.Time, fires int) bool {
			if from < 0 {
				from = fires
			}
			return fires-from >= 100
		})
		clock.Advance(90 * time.Second)
	}
	var buf bytes.Buffer
	b.log = slog.New(slog.NewTextHandler(&buf, nil))
	if err := runBotFrozen(ctx, b, clock); err != nil {
		t.Fatalf("Run = %v", err)
	}
	var lines []string
	for line := range strings.Lines(buf.String()) {
		if strings.Contains(line, `msg="session meter"`) {
			lines = append(lines, line)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("%d meter lines, want one per session: %q", len(lines), lines)
	}
	var seconds, deaths, entered, exp, adena int
	_, fields, _ := strings.Cut(lines[0], `msg="session meter" `)
	if _, err := fmt.Sscanf(fields, "played_s=%d deaths=%d entry_deaths=%d exp=%d adena=%d",
		&seconds, &deaths, &entered, &exp, &adena); err != nil {
		t.Fatalf("line %q: %v", lines[0], err)
	}
	if seconds != 90 || deaths != 0 || entered != 0 || exp != 0 || adena != 700 {
		t.Errorf("first session's line = %q, want 90 s played and adena 700", lines[0])
	}
}
