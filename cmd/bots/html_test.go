package main

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// writeHTML writes an html directory with one dialog page under dir, which
// holds the datapack's xml directory: the pages requireHTML looks for.
func writeHTML(t *testing.T, dir string) {
	t.Helper()
	pages := filepath.Join(dir, "html", "merchant")
	if err := os.MkdirAll(pages, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pages, "30001.htm"), []byte("<html><body>Hello</body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestRequireHTML stops a datapack with no html directory beside it,
// naming the directory it looked for (#776).
func TestRequireHTML(t *testing.T) {
	withPages := t.TempDir()
	writeHTML(t, withPages)
	noPages := t.TempDir()
	notDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(notDir, "html"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, root, want string
	}{
		{"pages beside the datapack", withPages, ""},
		{"no html directory", noPages, filepath.Join(noPages, "html")},
		{"html is a file", notDir, filepath.Join(notDir, "html") + " is not a directory"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := requireHTML(filepath.Join(tt.root, "xml"))
			if tt.want == "" {
				if err != nil {
					t.Fatalf("requireHTML: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("requireHTML error = %v, want it to name %s", err, tt.want)
			}
		})
	}
}

// TestBuildSharedNeedsHTML stops buildShared, which `bots swarm` and `bots
// ui` both call, before it builds anything, and leaves the commands
// without -datapack alone.
func TestBuildSharedNeedsHTML(t *testing.T) {
	root := t.TempDir()
	xml := filepath.Join(root, "xml")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	outcomes := filepath.Join(t.TempDir(), "outcomes.log")
	_, cleanup, err := buildShared(wiringOptions{datapack: xml, outcomeLog: outcomes}, botclient.SystemClock{}, log)
	if err == nil || cleanup != nil || !strings.Contains(err.Error(), filepath.Join(root, "html")) {
		t.Fatalf("err %v, cleanup set %v: want an error naming %s and no cleanup", err, cleanup != nil, filepath.Join(root, "html"))
	}
	if _, statErr := os.Stat(outcomes); statErr == nil {
		t.Errorf("the outcome log %s was opened before the check", outcomes)
	}
	_, cleanup, err = buildShared(wiringOptions{}, botclient.SystemClock{}, log)
	if err != nil {
		t.Fatalf("without -datapack: %v", err)
	}
	cleanup()
}

// TestCommandsNeedHTML runs both commands over a datapack without html
// pages: each stops with the directory named, exit 1.
func TestCommandsNeedHTML(t *testing.T) {
	root := t.TempDir()
	xml := filepath.Join(root, "xml")
	if err := os.Mkdir(xml, 0o700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, bytes.Repeat([]byte("ab"), 24), 0o600); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "html")
	for _, tt := range []struct {
		name string
		args []string
	}{
		{"swarm", []string{"swarm", "-login", "192.0.2.1:1", "-secret-file", secret, "-prefix", "bot", "-bots", "2", "-persistent", "-datapack", xml, "-crash-file", filepath.Join(t.TempDir(), "crash.log")}},
		{"ui", []string{"ui", "-secret-file", secret, "-data-dir", t.TempDir(), "-prefix", "home", "-datapack", xml}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(t.Context(), tt.args, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), want) {
				t.Fatalf("exit %d, stderr %q: want 1 naming %s", code, stderr.String(), want)
			}
		})
	}
}

// TestLoadSpotsLogsMultisells logs the multisell index at the start. The
// fixture of TestLoadSpots has no reachable list: both counts are zero.
func TestLoadSpotsLogsMultisells(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "internal", "datapack", "testdata", "xml"))); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	if _, _, _, err := loadSpots(dir, 1, botclient.DefaultSupplyConfig(), botclient.DefaultSpotDryShare, nil, slog.New(slog.NewTextHandler(&logs, nil))); err != nil {
		t.Fatalf("loadSpots: %v", err)
	}
	if want := `msg="multisell index" rows=0 items=0 gear_items=0 dual_gear=0 luxury_gear=0`; !strings.Contains(logs.String(), want) {
		t.Fatalf("log %q, want %q", logs.String(), want)
	}
}
