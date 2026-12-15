package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestLoadSpotsUnknownName is the start's side of #1142: an attribute the
// server's loaders do not read stops it in a table bots use, naming the file
// and the attribute, and does not in a zone file they do not read.
func TestLoadSpotsUnknownName(t *testing.T) {
	for _, tt := range []struct {
		name, file, body string
		stop             bool
	}{
		{"used table", "hennas.xml", `<list shiny="1"/>`, true},
		{"used zone file", "zones/TownZone.xml", `<list shiny="1"/>`, true},
		{"unused zone file", "zones/BossZone.xml", `<list shiny="1"/>`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "xml")
			if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "internal", "datapack", "testdata", "xml"))); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, filepath.FromSlash(tt.file))
			if err := os.WriteFile(path, []byte(tt.body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, _, _, err := loadSpots(dir, 1, botclient.DefaultSupplyConfig(), botclient.DefaultSpotDryShare, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if !tt.stop {
				if err != nil {
					t.Fatalf("loadSpots: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "shiny") {
				t.Fatalf("loadSpots error = %v, want it to name %s and shiny", err, path)
			}
		})
	}
}
