package valuables

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// adEntries are the entries not released with carried units an ad names, by score V (then template
// and enchant), highest first.
func (v *Valuables) adEntries() []Key {
	return v.byScore(func(e *botclient.ValuableEntry) bool { return e.Carried() > 0 && !e.Released() })
}

// adLabels are the labels of the carried entries an ad may name, by score, and their keys: none in
// named, none too long for a line alone.
func (v *Valuables) adLabels(named map[Key]bool) ([]Key, []string) {
	var keys []Key
	var labels []string
	for _, k := range v.adEntries() {
		e := v.d.Book.Entry(k)
		l := v.travel().ItemLabel(k, e.Carried(), e.Ask())
		if _, n := botclient.AdText([]string{l}); n == 0 || named[k] {
			continue
		}
		keys, labels = append(keys, k), append(labels, l)
	}
	return keys, labels
}

// adTurn is the ad step of an open valuables round at its anchor (docs/valuables/ads.md): one Trade
// line naming the round's next carried entries by score, from where the last line left off and from
// the top once every entry was named; a label too long for a line alone is never named. It says one
// when the round said fewer than AdLines, none within AdEvery, the bot stands in a restart region,
// the chat gate lets a line out at now (frame bucket included, so send at now never holds it), and
// the ad board grants the claim; otherwise it says nothing this decision and queues nothing.
//
// Pacing: Say2 Trade, one per AdEvery and AdLines a round per bot (RoundGap between rounds), each
// through the chat gap and the frame bucket; across the process one per DefaultAdRegionGap a region
// and DefaultAdProcessPerHour an hour (AdBoard). The server's TradeChatTime gate is 0 by default
// (network/chat.go chatTrade); the bot never relies on it.
func (v *Valuables) adTurn(now time.Time) (Action, bool) {
	r, p := v.d.Book.Round(), v.policy()
	m := v.travel()
	if m == nil || v.d.Cfg.Ads == nil || r.Ads() >= p.AdLines || !r.AdAt().IsZero() && now.Sub(r.AdAt()) < p.AdEvery {
		return Action{}, false
	}
	pos := v.d.World.Self.Position(now)
	region := m.RestartRegion(pos.X, pos.Y)
	if region < 0 {
		return Action{}, false
	}
	keys, labels := v.adLabels(r.Named())
	if len(labels) == 0 {
		keys, labels = v.adLabels(nil)
		r.SetNamed(nil)
	}
	text, n := botclient.AdText(labels)
	if n == 0 || v.d.Gate != nil && !v.d.Gate(now) || !v.d.Cfg.Ads.Claim(region, now) {
		return Action{}, false
	}
	named := r.Named()
	if named == nil {
		named = make(map[Key]bool)
		r.SetNamed(named)
	}
	for _, k := range keys[:n] {
		named[k] = true
	}
	if r.Ads() == 0 {
		r.SetFirst(now)
	}
	r.SetAds(r.Ads() + 1)
	r.SetAdAt(now)
	v.d.Metrics.ValuablesAd()
	var a Action
	a.SetKind(botclient.ActSay)
	a.SetPayload(botwire.EncodeSay2(text, botwire.ChatTrade))
	return a, true
}
