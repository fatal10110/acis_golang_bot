package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// account is one account's figures, added up over all its sessions.
type account struct {
	Seconds int64
	Deaths  int64 // meter deaths; entry deaths are not in it
	Exp     int64
	Adena   int64
}

// runLog is what the script keeps of a home run's log. Names (accounts,
// characters) stay in these maps in memory and are never printed.
type runLog struct {
	Sessions int
	Accounts map[string]*account
	// Character is the account's character, from any line that carries
	// both account= and character=; the first one seen wins.
	Character map[string]string
	// Joins counts, per account, the "join <leader> ..." party orders by
	// the leader's character name.
	Joins map[string]map[string]int
}

const maxLine = 16 << 20

// parseLog reads a slog text log. It keeps the `session meter` lines, the
// join orders of `party order` and the account-to-character pairs; every
// other line is skipped. An error names a line number, never its content.
func parseLog(r io.Reader) (*runLog, error) {
	l := &runLog{
		Accounts:  map[string]*account{},
		Character: map[string]string{},
		Joins:     map[string]map[string]int{},
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 1<<20), maxLine)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		switch {
		case strings.Contains(line, `msg="session meter"`):
			if err := l.addMeter(fieldsOf(line)); err != nil {
				return nil, fmt.Errorf("line %d: %w", n, err)
			}
		case strings.Contains(line, `msg="party order"`):
			l.addOrder(fieldsOf(line))
		case strings.Contains(line, " account=") && strings.Contains(line, " character="):
			f := fieldsOf(line)
			if a, c := f["account"], f["character"]; a != "" && c != "" {
				if _, ok := l.Character[a]; !ok {
					l.Character[a] = c
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading the log: %w", err)
	}
	return l, nil
}

func (l *runLog) addMeter(f map[string]string) error {
	name := f["account"]
	if name == "" {
		return fmt.Errorf("session meter without account")
	}
	var v [4]int64
	for i, key := range [...]string{"played_s", "deaths", "exp", "adena"} {
		n, err := strconv.ParseInt(f[key], 10, 64)
		if err != nil {
			return fmt.Errorf("session meter: bad %s", key)
		}
		v[i] = n
	}
	a := l.Accounts[name]
	if a == nil {
		a = &account{}
		l.Accounts[name] = a
	}
	a.Seconds += v[0]
	a.Deaths += v[1]
	a.Exp += v[2]
	a.Adena += v[3]
	l.Sessions++
	return nil
}

func (l *runLog) addOrder(f map[string]string) {
	words := strings.Fields(f["order"])
	if len(words) < 2 || words[0] != "join" || f["account"] == "" {
		return
	}
	m := l.Joins[f["account"]]
	if m == nil {
		m = map[string]int{}
		l.Joins[f["account"]] = m
	}
	m[words[1]]++
}

// fieldsOf splits a slog text line into its key=value pairs. A value is
// either a double-quoted string with backslash escapes or a run of
// non-space bytes.
func fieldsOf(line string) map[string]string {
	out := map[string]string{}
	i := 0
	for i < len(line) {
		for i < len(line) && line[i] == ' ' {
			i++
		}
		start := i
		for i < len(line) && line[i] != ' ' && line[i] != '=' {
			i++
		}
		if i >= len(line) || line[i] != '=' {
			continue // a token without a value
		}
		key := line[start:i]
		i++
		if i < len(line) && line[i] == '"' {
			i++
			var b strings.Builder
			for i < len(line) && line[i] != '"' {
				if line[i] == '\\' && i+1 < len(line) {
					i++
				}
				b.WriteByte(line[i])
				i++
			}
			i++ // closing quote
			out[key] = b.String()
			continue
		}
		start = i
		for i < len(line) && line[i] != ' ' {
			i++
		}
		out[key] = line[start:i]
	}
	return out
}
