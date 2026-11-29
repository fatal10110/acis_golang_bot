package botregistry

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// keptProject is a farmer's open recipe project: 30 hours played.
var keptProject = botclient.Project{Recipe: 900, Product: 7950, Started: time.Date(2026, 11, 25, 9, 30, 0, 0, time.UTC), Played: 30 * time.Hour}

// TestRegistryProjectRoundTrip checks a bot's recipe project survives a
// reopen and a bot with none writes no project field
// (docs/crafter-market.md section 7.4, "Persistence").
func TestRegistryProjectRoundTrip(t *testing.T) {
	dir := t.TempDir()
	r := openPanel(t, dir)
	kept, err := r.NewBot(Bot{Preset: "farmer"})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := r.NewBot(Bot{Preset: "farmer"})
	if err != nil {
		t.Fatal(err)
	}
	p := keptProject
	if err := r.UpdateLater(kept.Account, func(b *Bot) { b.Project = &p }); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), `"project":`); n != 1 {
		t.Fatalf("registry file holds %d project fields, want one:\n%s", n, raw)
	}
	r = openPanel(t, dir)
	if b, ok := r.Bot(kept.Account); !ok || b.Project == nil || !reflect.DeepEqual(*b.Project, keptProject) {
		t.Fatalf("project after reopen %+v, want %+v", b.Project, keptProject)
	}
	if b, ok := r.Bot(plain.Account); !ok || b.Project != nil {
		t.Fatalf("bot with no project after reopen %+v", b)
	}
}

// TestKeepProgressProject checks a run's last snapshot replaces the kept
// project once the bot entered the world, none clearing it (an ended
// project), and a snapshot of a bot that never entered keeps it.
func TestKeepProgressProject(t *testing.T) {
	later := keptProject
	later.Played += time.Hour
	tests := []struct {
		name string
		st   botclient.Status
		want *botclient.Project
	}{
		{"never entered keeps the stored one", botclient.Status{State: botclient.StateStopped}, &keptProject},
		{"entered copies the snapshot's", botclient.Status{Level: 20, Project: &later}, &later},
		{"entered with none clears it", botclient.Status{Level: 20}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := keptProject
			b := Bot{Project: &p}
			keepProgress(&b, tt.st)
			if !reflect.DeepEqual(b.Project, tt.want) {
				t.Fatalf("project %+v, want %+v", b.Project, tt.want)
			}
			if b.Project != nil && b.Project == tt.st.Project {
				t.Fatal("bot project shares the snapshot's")
			}
		})
	}
}

// TestSupervisorRunProject checks a restored bot's run carries its kept
// project, as its own copy.
func TestSupervisorRunProject(t *testing.T) {
	reg := openPanel(t, t.TempDir())
	p := keptProject
	if _, err := reg.NewBot(Bot{Class: ptr(0), Preset: "farmer", Online: true, Project: &p}); err != nil {
		t.Fatal(err)
	}
	h := startSupervisor(t, reg, newClock(), 3)
	r := h.next(t)
	if r.Project == nil || !reflect.DeepEqual(*r.Project, keptProject) {
		t.Fatalf("run project %+v, want %+v", r.Project, keptProject)
	}
	if b, _ := reg.Bot(r.Account); b.Project == r.Project {
		t.Fatal("run project shares the registry's")
	}
}
