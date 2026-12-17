package botclient_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// atPriest is a Seven Signs member that decides every 20 ms or so, talking to
// its priest. A page fed the instant a link went out is so decided on over and
// over while the bypass gate still holds the next link.
func atPriest(t *testing.T) *spec {
	t.Helper()
	cfg := signed(t)
	cfg.Tick, cfg.TickJitter = 20*time.Millisecond, time.Millisecond
	cfg.ReactMin, cfg.ReactMax = 10*time.Millisecond, 10*time.Millisecond
	s := newSpec(t, cfg)
	priest := botclient.SignsPriestObject
	s.enter(me(1, 40, 0), botclient.NPCInfo{ObjectID: priest, NPCID: botclient.SignsPriestNPC, Pos: botclient.Point{X: 100}})
	s.want(time.Minute, "signs", botwire.ClientAction{ObjectID: priest})
	s.feed(botclient.MyTargetSelected{ObjectID: priest})
	s.want(time.Minute, "signs", botwire.ClientAction{ObjectID: priest})
	return s
}

// priestPage hands the brain the priest's page html.
func (s *spec) priestPage(html string) {
	s.t.Helper()
	s.feed(botclient.NpcHtmlMessage{ObjectID: botclient.SignsPriestObject, HTML: html})
}

// priestLinkFrame is the frame of the priest's link link.
func priestLinkFrame(link string) botwire.ClientRequestBypassToServer {
	return botwire.ClientRequestBypassToServer{Command: fmt.Sprintf("npc_%d_%s", botclient.SignsPriestObject, link)}
}

// Features: sevensigns.
//
// A link the bypass gate holds is decided again and again before it goes out.
// Only the send counts toward the links of a visit, so the sign-up goes on to
// its last link (#1199).
func TestSpecSignsHeldLinksDoNotCount(t *testing.T) {
	s := atPriest(t)
	for _, step := range []struct{ page, link string }{
		{botclient.SignsGreetingPage, "SevenSigns 3 1"},
		{botclient.SignsAskPage, "SevenSigns 33 1"},
		{botclient.SignsSealsPage, "SevenSigns 20 1"},
		{botclient.SignsSealStatusPage, "Chat 0"},
		{botclient.SignsGreetingPage, "SevenSigns 3 1"},
		{botclient.SignsAskPage, "SevenSigns 33 1"},
		{botclient.SignsSealsPage, "SevenSigns 19 1 1"},
		{botclient.SignsAvaricePage, "SevenSigns 4 1 1"},
	} {
		s.priestPage(step.page)
		s.want(2*time.Second, "signs", priestLinkFrame(step.link))
	}
}

// Features: sevensigns.
//
// A priest that answers every link with the same page takes ten links of a
// visit, held or not, and no eleventh.
func TestSpecSignsLinksCapped(t *testing.T) {
	s := atPriest(t)
	for range 10 {
		s.priestPage(botclient.SignsGreetingPage)
		s.want(2*time.Second, "signs", priestLinkFrame("SevenSigns 3 1"))
	}
	s.priestPage(botclient.SignsGreetingPage)
	if s.does(time.Minute, func(_ string, p botwire.ClientPacket) bool {
		_, link := p.(botwire.ClientRequestBypassToServer)
		return link
	}) {
		t.Fatal("an eleventh link went out")
	}
}
