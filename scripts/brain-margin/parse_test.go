package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestFieldsOf(t *testing.T) {
	tests := []struct {
		name string
		line string
		want map[string]string
	}{
		{
			name: "plain and quoted values",
			line: `time=2026-01-01T00:00:00.000+02:00 level=INFO msg="session meter" account=acc1 played_s=10`,
			want: map[string]string{"time": "2026-01-01T00:00:00.000+02:00", "level": "INFO", "msg": "session meter", "account": "acc1", "played_s": "10"},
		},
		{
			name: "escaped quote and a token without a value",
			line: `a=1 stray b="x \"y\" z" c=`,
			want: map[string]string{"a": "1", "b": `x "y" z`, "c": ""},
		},
		{
			name: "invalid utf-8 passes through",
			line: "a=\xff\xfe b=2",
			want: map[string]string{"a": "\xff\xfe", "b": "2"},
		},
		{name: "empty line", line: "", want: map[string]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fieldsOf(tt.line); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("fieldsOf = %v, want %v", got, tt.want)
			}
		})
	}
}

const madeUpLog = `time=2026-01-01T00:00:00.000+02:00 level=INFO msg="bot: restart" account=acc1 character=CharA
time=2026-01-01T00:00:01.000+02:00 level=INFO msg="session meter" account=acc1 played_s=3600 deaths=2 entry_deaths=1 exp=1000 adena=500 switches=rest-with-party
time=2026-01-01T00:00:02.000+02:00 level=INFO msg="session meter" account=acc1 played_s=1800 deaths=1 entry_deaths=0 exp=-200 adena=100 switches=rest-with-party
time=2026-01-01T00:00:03.000+02:00 level=INFO msg="session meter" account=acc2 played_s=7200 deaths=0 entry_deaths=0 exp=50 adena=0 switches=rest-with-party
time=2026-01-01T00:00:04.000+02:00 level=INFO msg="party order" account=acc2 order="join CharA CharB"
time=2026-01-01T00:00:05.000+02:00 level=INFO msg="party order" account=acc2 order="join CharA CharC"
time=2026-01-01T00:00:06.000+02:00 level=INFO msg="party order" account=acc2 order="join CharD CharB"
time=2026-01-01T00:00:07.000+02:00 level=INFO msg="party order" account=acc1 order="lead CharB CharC"
time=2026-01-01T00:00:08.000+02:00 level=INFO msg="party order" account=acc2 order=unparty
time=2026-01-01T00:00:09.000+02:00 level=INFO msg="errand: gave up" account=acc2 errand=trainer note="bad \xff byte" character=CharB
time=2026-01-01T00:00:10.000+02:00 level=INFO msg="bot: died" account=acc2 character=CharOther
time=2026-01-01T00:00:11.000+02:00 level=INFO msg="something else" account=acc3
`

func TestParseLog(t *testing.T) {
	l, err := parseLog(strings.NewReader(madeUpLog))
	if err != nil {
		t.Fatal(err)
	}
	if l.Sessions != 3 {
		t.Errorf("sessions = %d, want 3", l.Sessions)
	}
	want := map[string]account{
		"acc1": {Seconds: 5400, Deaths: 3, Exp: 800, Adena: 600}, // sessions added, entry deaths left out
		"acc2": {Seconds: 7200, Deaths: 0, Exp: 50, Adena: 0},
	}
	if len(l.Accounts) != len(want) {
		t.Fatalf("accounts = %d, want %d", len(l.Accounts), len(want))
	}
	for name, w := range want {
		if got := *l.Accounts[name]; got != w {
			t.Errorf("%s = %+v, want %+v", name, got, w)
		}
	}
	wantChar := map[string]string{"acc1": "CharA", "acc2": "CharB"} // the first pair seen wins
	if !reflect.DeepEqual(l.Character, wantChar) {
		t.Errorf("characters = %v, want %v", l.Character, wantChar)
	}
	wantJoins := map[string]map[string]int{"acc2": {"CharA": 2, "CharD": 1}}
	if !reflect.DeepEqual(l.Joins, wantJoins) {
		t.Errorf("joins = %v, want %v", l.Joins, wantJoins)
	}
}

func TestParseLogErrors(t *testing.T) {
	tests := []struct {
		name string
		log  string
	}{
		{"no number", `msg="session meter" account=acc1 played_s=x deaths=0 exp=0 adena=0`},
		{"missing field", `msg="session meter" account=acc1 played_s=1 deaths=0 exp=0`},
		{"no account", `msg="session meter" played_s=1 deaths=0 exp=0 adena=0`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseLog(strings.NewReader("ok\n" + tt.log + "\n"))
			if err == nil {
				t.Fatal("no error")
			}
			if strings.Contains(err.Error(), "acc1") {
				t.Fatalf("the error carries a name: %v", err)
			}
			if !strings.HasPrefix(err.Error(), "line 2:") {
				t.Fatalf("error = %v, want the line number", err)
			}
		})
	}
}
