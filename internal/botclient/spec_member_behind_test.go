package botclient_test

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() {
	registerSpecs(TestSpecMemberBehindLine)
}

// Features: party.
//
// A join member whose leader is reported out of range, and that the organizer then
// unparties, logs once what it did meanwhile (#1720).
func TestSpecMemberBehindLine(t *testing.T) {
	l := leftMember(t, leftConfig(t), followHome, 0)
	l.feed(botclient.DeleteObject{ObjectID: leaderID},
		botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: followAt(3000, 0)}}})
	l.framesFor(30 * time.Second)
	if err := l.command(botclient.Command{Kind: botclient.CommandUnparty}); err != nil {
		t.Fatal(err)
	}
	rec := l.record("party: unparty out of range of the bot leader")
	if rec["leader"] != leaderName || rec["was_in_range"] != true {
		t.Fatalf("record %v, want the leader, once in range", rec)
	}
	if d, err := time.ParseDuration(rec["behind_for"].(string)); err != nil || d < 25*time.Second || d > 31*time.Second {
		t.Fatalf("behind_for %v, want about 30s", rec["behind_for"])
	}
	if rec["dist"].(float64) <= 1500 || !strings.Contains(rec["rules"].(string), "follow=") {
		t.Fatalf("record %v, want a distance past the range and the rules", rec)
	}
}
