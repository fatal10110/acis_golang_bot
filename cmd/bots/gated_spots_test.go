package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestBuildSharedChecksGatedSpots holds that the shared set asks the gated
// spots of its navigation when it loads them: a clanHalls.xml it cannot read
// stops the start, as every datapack table does (#1633).
func TestBuildSharedChecksGatedSpots(t *testing.T) {
	xml, geo := lakeDatapack(t)
	if err := os.WriteFile(filepath.Join(xml, "clanHalls.xml"), []byte("<list>"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := wiringOptions{datapack: xml, spawnMultiplier: 1, geo: geo, spotDryShare: botclient.DefaultSpotDryShare}
	_, _, err := buildShared(o, botclient.SystemClock{}, slog.New(slog.DiscardHandler))
	if err == nil || !strings.Contains(err.Error(), "clanHalls.xml") {
		t.Fatalf("buildShared = %v, want the clan halls' read error", err)
	}
}
