package geodata

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoadDoorsUnknownName checks that a doors.xml with a name the server's
// loader does not read fails the load, naming the file and the name (#1142):
// bots plan routes around its doors.
func TestLoadDoorsUnknownName(t *testing.T) {
	const door = `<door id="1" type="DOOR" level="1" name="near">
		<position x="0" y="0" z="0"/>
		<coordinates><loc x="0" y="0"/><loc x="10" y="0"/><loc x="10" y="10"/></coordinates>
		<stats hp="1" pDef="1" mDef="1" height="10"/>
	</door>`
	for _, tt := range []struct{ name, body, want string }{
		{"attribute", strings.Replace(door, `name="near"`, `name="near" colour="red"`, 1), "colour"},
		{"element", strings.Replace(door, `<stats`, `<hinge/><stats`, 1), "hinge"},
		// The renamed attribute fails the load by itself; the message still
		// says which name the loader did not know.
		{"renamed", strings.Replace(door, `type="DOOR"`, `kind="DOOR"`, 1), "kind"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "doors.xml")
			if err := os.WriteFile(path, []byte("<list>"+tt.body+"</list>"), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := LoadDoors(path, slog.New(slog.DiscardHandler))
			if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadDoors() error = %v, want it to name %s and %q", err, path, tt.want)
			}
		})
	}
}
