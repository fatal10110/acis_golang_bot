package botparty

import (
	"fmt"
	"strconv"
	"strings"
)

// CutoffMethod is how the server decides which members of a party share a kill's exp
// (players.properties PartyXpCutoffMethod; server player/party_reward.go PartyXPCutoff).
type CutoffMethod string

// The server's cutoff methods.
const (
	// CutoffLevel counts a member at most XPCutoff.Level levels under the party's top member.
	CutoffLevel CutoffMethod = "level"
	// CutoffPercentage counts a member whose squared level is at least XPCutoff.Percent percent
	// of the members' summed squared levels.
	CutoffPercentage CutoffMethod = "percentage"
	// CutoffAuto counts a member whose squared level outweighs the bonus the last member to join
	// adds.
	CutoffAuto CutoffMethod = "auto"
	// CutoffNone counts every member.
	CutoffNone CutoffMethod = "none"
)

// PercentLimit is the most an XPCutoff's Percent may be.
const PercentLimit = 100

// partyBonus is the server's party exp multiplier by the number of members that share a kill, up
// to a full party of nine (server player/party_reward.go partyBonus, copied): the auto cutoff
// reads it.
var partyBonus = [...]float64{1, 1, 1.30, 1.39, 1.50, 1.54, 1.58, 1.63, 1.67, 1.71}

// XPCutoff is the server's party exp cutoff the organizer forms and keeps parties by (#1007):
// a party whose bot member the cutoff leaves out of the kill's share earns that member nothing,
// so none is formed or kept. Its text form (String, ParseXPCutoff) is "none", "auto",
// "level N" or "percentage P", the -party-xp-cutoff flag's and the panel setting's. The zero
// XPCutoff counts every member, as none: a Policy that sets none keeps the organizer as before.
type XPCutoff struct {
	Method CutoffMethod
	// Level is CutoffLevel's N, 0 to SpreadLimit.
	Level int32
	// Percent is CutoffPercentage's P, 0 to PercentLimit.
	Percent float64
}

// DefaultXPCutoff is the server's default: method level, 20 levels (players.properties
// PartyXpCutoffMethod and PartyXpCutoffLevel).
var DefaultXPCutoff = XPCutoff{Method: CutoffLevel, Level: 20}

// ParseXPCutoff reads a cutoff's text form (XPCutoff), refusing a method the server does not
// name (the server's own counts no member then) and a number out of its bounds.
func ParseXPCutoff(s string) (XPCutoff, error) {
	f := strings.Fields(strings.ToLower(s))
	if len(f) == 0 {
		return XPCutoff{}, fmt.Errorf("party xp cutoff %q: want none, auto, level N or percentage P", s)
	}
	switch m := CutoffMethod(f[0]); m {
	case CutoffNone, CutoffAuto:
		if len(f) == 1 {
			return XPCutoff{Method: m}, nil
		}
	case CutoffLevel:
		if len(f) == 2 {
			n, err := strconv.ParseInt(f[1], 10, 32)
			if err != nil || n < 0 || n > SpreadLimit {
				return XPCutoff{}, fmt.Errorf("party xp cutoff %q: want a level of 0 to %d", s, SpreadLimit)
			}
			return XPCutoff{Method: m, Level: int32(n)}, nil
		}
	case CutoffPercentage:
		if len(f) == 2 {
			p, err := strconv.ParseFloat(f[1], 64)
			if err != nil || !(p >= 0 && p <= PercentLimit) {
				return XPCutoff{}, fmt.Errorf("party xp cutoff %q: want a percentage of 0 to %d", s, PercentLimit)
			}
			return XPCutoff{Method: m, Percent: p}, nil
		}
	}
	return XPCutoff{}, fmt.Errorf("party xp cutoff %q: want none, auto, level N or percentage P", s)
}

// String is x's text form, which ParseXPCutoff reads back.
func (x XPCutoff) String() string {
	switch x.Method {
	case CutoffLevel:
		return fmt.Sprintf("%s %d", x.Method, x.Level)
	case CutoffPercentage:
		return fmt.Sprintf("%s %s", x.Method, strconv.FormatFloat(x.Percent, 'f', -1, 64))
	case "":
		return string(CutoffNone)
	}
	return string(x.Method)
}

// Counts reports whether the cutoff counts every one of levels in a kill's share, as the server's
// PartyXPRules.Shares decides it with the top of levels for the party's level: the bot members
// of a party, players left out (composition.md, "Level band").
func (x XPCutoff) Counts(levels []int32) bool {
	var top int32
	var sum float64
	for _, l := range levels {
		top = max(top, l)
		sum += float64(l) * float64(l)
	}
	size := min(max(len(levels), 1), len(partyBonus)-1)
	for _, l := range levels {
		sq := float64(l) * float64(l)
		switch x.Method {
		case CutoffLevel:
			if top-l > x.Level {
				return false
			}
		case CutoffPercentage:
			if sq*100 < sum*x.Percent {
				return false
			}
		case CutoffAuto:
			if sq < sum*(1-1/(1+partyBonus[size]-partyBonus[size-1])) {
				return false
			}
		case CutoffNone, "":
		default:
			return false
		}
	}
	return true
}
