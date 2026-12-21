package charmodel

import (
	"sync"

	"github.com/fatal10110/acis_golang/shared/model/skill"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// monsterMemoCap bounds the monster memo: a shipped datapack has a few
// thousand distinct monsters (a template and its spot copies share a key),
// so the cap leaves room for all of them and for a level or two of synthetic
// ones.
const monsterMemoCap = 1 << 14

// monsterMemoPassives is how many passives a memo key holds; a template with
// more is computed anew on each call. No shipped template has more
// (TestMonsterMemoShipped).
const monsterMemoPassives = 16

// monsterKey is what monster reads of a template, by value: its level, run
// speed, the base numbers and stats of its Combat, and its passives by the
// address of each definition and their count (a nil among them is an error
// to the pipeline, which the padding of the array would hide). It leaves out what Monster only passes through
// to the profile (BowReuse, Dual, Weapon), which the caller overlays. A
// NaN in a number never equals itself, so it never hits the memo and only
// fills it up to the cap.
type monsterKey struct {
	level                          int
	runSpeed                       float64
	hp, pAtk, pDef, mAtk, mDef     float64
	atkSpd, crit                   float64
	str, con, dex, intel, wit, men int
	nPassives                      int
	passives                       [monsterMemoPassives]*skill.Definition
}

// memoEntry is what the memo stores for a key: monster's profile and whether
// the pipeline built it. A template it cannot build keeps the zero profile,
// with no pass-through field overlaid.
type memoEntry struct {
	p  Profile
	ok bool
}

// monsterMemo caches Monster's profile by monsterKey. Monster is a pure
// function of its key (and of the definitions the key holds, which are not
// changed once loaded), and every bot's brain asks it for the same few
// thousand monsters on each spot pick and trip plan, so the pipeline runs
// once per monster. The memo is shared by all the brains' goroutines: mu
// guards m, and the pipeline runs outside it. A full memo is cleared whole,
// which needs no goroutine and keeps the bound hard; the next calls refill
// it with what is in use. The key holds the definitions' addresses, so the
// memo keeps those definitions alive and an address is never reused while
// its entry lives.
var monsterMemo = struct {
	mu sync.RWMutex
	m  map[monsterKey]memoEntry
}{m: make(map[monsterKey]memoEntry)}

// memoKey is n's key, false for a template with more passives than a key
// holds.
func memoKey(n datapack.NPC) (monsterKey, bool) {
	c := n.Combat
	if len(c.Passives) > monsterMemoPassives {
		return monsterKey{}, false
	}
	k := monsterKey{
		level: n.Level, runSpeed: n.RunSpeed,
		hp: c.HP, pAtk: c.PAtk, pDef: c.PDef, mAtk: c.MAtk, mDef: c.MDef,
		atkSpd: c.AtkSpd, crit: c.Crit, nPassives: len(c.Passives),
		str: c.STR, con: c.CON, dex: c.DEX, intel: c.INT, wit: c.WIT, men: c.MEN,
	}
	copy(k.passives[:], c.Passives)
	return k, true
}

// memoProfile is monster's profile of n, from the memo when n's key is in it
// and stored there when it is not; the entry of a template the pipeline
// cannot build is stored too, and its profile stays zero. The pass-through
// fields of a built profile are n's own.
func memoProfile(n datapack.NPC) Profile {
	k, ok := memoKey(n)
	if !ok {
		return MonsterFighter(n).Profile
	}
	monsterMemo.mu.RLock()
	e, hit := monsterMemo.m[k]
	monsterMemo.mu.RUnlock()
	if !hit {
		f, _, err := monster(n)
		e = memoEntry{p: f.Profile, ok: err == nil}
		monsterMemo.mu.Lock()
		if len(monsterMemo.m) >= monsterMemoCap {
			clear(monsterMemo.m)
		}
		monsterMemo.m[k] = e
		monsterMemo.mu.Unlock()
	}
	if !e.ok {
		return Profile{}
	}
	p := e.p
	p.BowReuse, p.Dual, p.Weapon = n.Combat.BowReuse, n.Combat.Dual, n.Combat.Weapon
	return p
}
