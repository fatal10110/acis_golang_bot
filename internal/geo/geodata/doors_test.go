package geodata

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoadDoorsLogsProblems checks what the bot adds to the server's
// doors.xml loader: an out-of-world door is logged by id, a name the loader
// does not read is logged too, and the other doors load.
func TestLoadDoorsLogsProblems(t *testing.T) {
	const body = `<list>
	<door id="1" type="DOOR" level="1" name="near" colour="red">
		<position x="0" y="0" z="0"/>
		<coordinates><loc x="0" y="0"/><loc x="10" y="0"/><loc x="10" y="10"/></coordinates>
		<stats hp="1" pDef="1" mDef="1" height="10"/>
	</door>
	<door id="2" type="WALL" level="1" name="far_away">
		<position x="900000" y="0" z="0"/>
		<coordinates><loc x="900000" y="0"/><loc x="900010" y="0"/><loc x="900010" y="10"/></coordinates>
		<stats hp="1" pDef="1" mDef="1" height="10"/>
	</door>
</list>`
	path := filepath.Join(t.TempDir(), "doors.xml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	table, err := LoadDoors(path, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatalf("LoadDoors(): %v", err)
	}
	if _, ok := table.Get(1); !ok || table.Len() != 1 {
		t.Fatalf("loaded %d doors, want door 1 alone", table.Len())
	}
	for _, want := range []string{"door_id=2", "unknown attribute", "colour"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("logs %q, want %q", logs.String(), want)
		}
	}
}
