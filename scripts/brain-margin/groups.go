package main

import "sort"

// unit is what a split moves as one piece: a bot, or a group of bots.
type unit struct {
	Hours  float64
	Deaths float64
	Exp    float64
	Adena  float64
	Bots   int
}

func (u *unit) add(a *account) {
	u.Hours += float64(a.Seconds) / 3600
	u.Deaths += float64(a.Deaths)
	u.Exp += float64(a.Exp)
	u.Adena += float64(a.Adena)
	u.Bots++
}

// botUnits makes one unit of every account, in the order of account name,
// so that a seed fixes the split.
func botUnits(l *runLog) []unit {
	names := sortedAccounts(l)
	units := make([]unit, 0, len(names))
	for _, name := range names {
		var u unit
		u.add(l.Accounts[name])
		units = append(units, u)
	}
	return units
}

// partyUnits makes one unit of every party group (see partyGroups).
func partyUnits(l *runLog) []unit {
	group := partyGroups(l)
	byKey := map[string]*unit{}
	var keys []string
	for _, name := range sortedAccounts(l) {
		k := group[name]
		u := byKey[k]
		if u == nil {
			u = &unit{}
			byKey[k] = u
			keys = append(keys, k)
		}
		u.add(l.Accounts[name])
	}
	sort.Strings(keys)
	units := make([]unit, 0, len(keys))
	for _, k := range keys {
		units = append(units, *byKey[k])
	}
	return units
}

func sortedAccounts(l *runLog) []string {
	names := make([]string, 0, len(l.Accounts))
	for name := range l.Accounts {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// partyGroups gives every account of the meter a group key. The log has no
// party at a time, only the orders, and parties break and re-form (the
// run's 2,803 breaks), so a group is a star:
//
//   - an account's leader is the one it was most often ordered to join
//     (a tie goes to the leader's name that sorts first);
//   - an account that is the leader of another account is the centre of its
//     own group, whoever it joined itself;
//   - any other account joins its leader's group, and one that was never
//     ordered to join stays alone.
//
// Linking the accounts through every join order instead (connected
// components) gives one component of about 820 bots in the run the result
// is read from, so a split by it would be a coin flip. A leader whose character no line ties
// to an account cannot be the centre: its followers share the group "char:"
// plus its character name.
func partyGroups(l *runLog) map[string]string {
	byChar := map[string]string{} // character -> account
	for a, c := range l.Character {
		byChar[c] = a
	}
	leaderOf := map[string]string{} // account -> group key of its leader
	for a, joined := range l.Joins {
		best, bestN := "", 0
		for c, n := range joined {
			if n > bestN || (n == bestN && c < best) {
				best, bestN = c, n
			}
		}
		key := "char:" + best
		if la, ok := byChar[best]; ok {
			key = la
		}
		if key != a {
			leaderOf[a] = key
		}
	}
	centre := map[string]bool{}
	for _, key := range leaderOf {
		centre[key] = true
	}
	group := make(map[string]string, len(l.Accounts))
	for a := range l.Accounts {
		switch key, led := leaderOf[a]; {
		case centre[a]:
			group[a] = a
		case led:
			group[a] = key
		default:
			group[a] = a
		}
	}
	return group
}
