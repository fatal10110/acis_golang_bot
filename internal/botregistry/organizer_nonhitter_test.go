package botregistry

import (
	"io"
	"log/slog"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestPartyOrderCarriesNonHitter checks the organizer hands a party order's
// NonHitter to the bot's command (D59), as it does Keepers, and logs the
// slot without it.
func TestPartyOrderCarriesNonHitter(t *testing.T) {
	for _, tt := range []struct {
		o    botparty.Order
		want bool
	}{
		{botparty.Order{Account: "a", Kind: botparty.OrderJoin, Names: []string{"Lead"}, NonHitter: true}, true},
		{botparty.Order{Account: "a", Kind: botparty.OrderLead, Names: []string{"Mate"}, NonHitter: true}, true},
		{botparty.Order{Account: "a", Kind: botparty.OrderJoin, Names: []string{"Lead"}}, false},
	} {
		f := newFakeBot("Bot")
		var l partyLink
		l.order(f, tt.o, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if len(f.cmds) != 1 || f.cmds[0].NonHitter != tt.want {
			t.Fatalf("%+v: commands %+v, want one with NonHitter %v", tt.o, f.cmds, tt.want)
		}
		if s := tt.o.Slot(); s != tt.o.Kind.String()+" "+tt.o.Names[0] {
			t.Errorf("Slot = %q", s)
		}
	}
}
