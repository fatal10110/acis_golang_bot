package botpanel

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestDashboardOut: the dashboard counts the bots marked online whose run
// does not play and names why, grouped, the largest group first (#847).
func TestDashboardOut(t *testing.T) {
	gate := botclient.NewLoginGate(botclient.SystemClock{}, rand.New(rand.NewPCG(1, 2)))
	p := &Panel{cfg: Config{Gate: gate, Metrics: botmetrics.NewRegistry(), MaxOnline: 5}}
	view := func(account string, online bool, run botregistry.RunState, reason string) botView {
		return botView{Bot: botregistry.Bot{Account: account, Online: online, StopReason: reason}, Run: run}
	}
	halted := botclient.ErrLoginsHalted.Error()
	d := p.dashboardOf([]botView{
		view("hz1", true, botregistry.RunActive, ""),
		view("hz2", true, botregistry.RunHalted, halted),
		view("hz3", true, botregistry.RunHalted, halted),
		view("hz4", true, botregistry.RunCoolingDown, "repeated aborts"),
		view("hz5", false, botregistry.RunNone, "commanded logout"),
	})
	want := []botregistry.OutReason{
		{Run: botregistry.RunHalted, Reason: halted, Bots: 2},
		{Run: botregistry.RunCoolingDown, Reason: "repeated aborts", Bots: 1},
	}
	if d.OutBots != 3 || !slices.Equal(d.Out, want) || d.Running != 1 {
		t.Fatalf("out %d %+v running %d, want 3 %+v running 1", d.OutBots, d.Out, d.Running, want)
	}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); !strings.Contains(s, `"out_bots":3`) || !strings.Contains(s, `"out":[{"run":"halted","reason":"`+halted+`","bots":2}`) {
		t.Fatalf("dashboard JSON %s", s)
	}
}
