package botpanel

import (
	"net/http"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// A party order a bot's profile refuses is a conflict, not a server error.
func TestStatusOfNoPartyFeature(t *testing.T) {
	if got := statusOf(botclient.ErrNoPartyFeature); got != http.StatusConflict {
		t.Errorf("statusOf = %d, want %d", got, http.StatusConflict)
	}
}
