package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func TestLoadGM(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		mode    os.FileMode
		want    GM
		wantErr string
	}{
		{"three keys", "account=e2egm\npassword=pw x\ncharacter=e2eGM\n", 0o600, GM{Account: "e2egm", password: "pw x", Character: "e2eGM"}, ""},
		{"comments, blanks and spaces", "# gm\n\n account = e2egm \npassword=pw\ncharacter=e2eGM", 0o400, GM{Account: "e2egm", password: "pw", Character: "e2eGM"}, ""},
		{"readable by the group", "account=a\npassword=pw\ncharacter=c\n", 0o640, GM{}, "mode"},
		{"password missing", "account=a\ncharacter=c\n", 0o600, GM{}, "all set"},
		{"unknown key", "account=a\npassword=hunter2\ncharacter=c\nlevel=7\n", 0o600, GM{}, "line 4"},
		{"no equals sign", "account=a\nhunter2\ncharacter=c\n", 0o600, GM{}, "line 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "gm")
			if err := os.WriteFile(path, []byte(tt.body), tt.mode); err != nil {
				t.Fatal(err)
			}
			got, err := LoadGM(path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("LoadGM = %v, want an error naming %q", err, tt.wantErr)
				}
				if strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "pw") {
					t.Fatalf("error %q carries the password", err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("LoadGM = %+v, %v; want %+v", got, err, tt.want)
			}
			if s := fmt.Sprintf("%v %+v %s", got, got, got); strings.Contains(s, got.Password()) {
				t.Fatalf("GM formats as %q, with its password", s)
			}
		})
	}
}

func TestScopeCheck(t *testing.T) {
	const bot, other, mob, strangerMob, door = 101, 102, 201, 202, 17220005
	scope := func(target int32) *Scope {
		s := newScope()
		s.addChar("e2eBot", bot)
		s.addChar("e2eOther", other)
		s.npcs[mob] = true
		s.doors[door] = true
		s.target = target
		return s
	}
	tests := []struct {
		cmd    string
		target int32
		ok     bool
	}{
		{"teleport -84318 244579 -3730", 0, true},
		{"teleport -84318 244579", 0, false},
		{"teleport a b c", 0, false},
		{"teleportto e2ebot", 0, true},
		{"teleportto SomePlayer", 0, false},
		{"recall e2eBot", 0, true},
		{"recall party e2eBot", 0, false},
		{"recall clan e2eBot", 0, false},
		{"recall SomePlayer", 0, false},
		{"kick e2eBot", 0, true},
		{"kick all", 0, false},
		{"kick SomePlayer", bot, false},
		{"kill e2eBot", 0, true},
		{"kill e2eBot 500", 0, false},
		{"kill", mob, true},
		{"kill", strangerMob, false},
		{"kill", 0, false},
		{"res e2eOther", 0, true},
		{"heal", bot, true},
		{"heal SomePlayer", 0, false},
		{"cancel e2eBot", 0, true},
		{"cancel", mob, true},
		{"cancel SomePlayer", 0, false},
		{"cancel e2eBot 500", 0, false},
		{"set level 20", bot, true},
		{"set level 20", 0, false},
		{"set level 20", mob, false},
		{"set level twenty", bot, false},
		{"set sp 20000", bot, true},
		{"set sp 0", bot, true},
		{"set sp 100000", bot, true},
		{"set sp 100001", bot, false},
		{"set sp -1", bot, false},
		{"set sp 20000", 0, false},
		{"set sp 20000", mob, false},
		{"set exp 20000", bot, false},
		{"set class 1", bot, true},
		{"set class 14", other, true},
		{"set class 0", bot, true},
		{"set class 118", bot, true},
		{"set class 1", 0, false},
		{"set class 1", mob, false},
		{"set class 1", strangerMob, false},
		{"set class one", bot, false},
		{"set class 119", bot, false},
		{"set class -1", bot, false},
		{"set class", bot, false},
		{"set class 1 2", bot, false},
		{"set sp", bot, false},
		{"set access 7", bot, false},
		{"skill set 1177 1", bot, true},
		{"skill set all", other, true},
		{"skill set 1177 1", 0, false},
		{"skill remove 1177", bot, false},
		{"hide", 0, true},
		{"hide on", 0, false},
		{"pledge create e2eClan7", bot, true},
		{"pledge create e2eClan7", 0, false},
		{"pledge create e2eClan7", mob, false},
		{"pledge create a", bot, false},
		{"pledge create Clan_7", bot, false},
		{"pledge create Clan7Clan7Clan7Cla", bot, false},
		{"pledge create", bot, false},
		{"pledge dismiss", other, true},
		{"pledge dismiss", 0, false},
		{"pledge level 1", bot, true},
		{"pledge level 8", other, true},
		{"pledge level 0", bot, true},
		{"pledge level 1", 0, false},
		{"pledge level 1", mob, false},
		{"pledge level 9", bot, false},
		{"pledge level -1", bot, false},
		{"pledge level x", bot, false},
		{"pledge level", bot, false},
		{"pledge transfer", bot, false},
		{"give 1061 5", bot, true},
		{"give 1835", other, true},
		{"give 1061 5", 0, false},
		{"give 1061 5", mob, false},
		{"give 57 10001", bot, true},
		{"give 57 500000", bot, true},
		{"give 57 500001", bot, false},
		{"give 1061 10001", bot, false},
		{"give 57 0", bot, false},
		{"give 57 -5", bot, false},
		{"give potion 5", bot, false},
		{"give 1061 5 500", bot, false},
		{"item 1061 5", bot, false},
		{"item coin adena 100", bot, false},
		{"spawn 20001", 0, true},
		{"spawn 20001 60", 0, false},
		{"spawn gremlin", 0, false},
		{"delete", mob, true},
		{"delete", strangerMob, false},
		{"delete", bot, false},
		{"para", mob, true},
		{"para", strangerMob, false},
		{"para", bot, false},
		{"para 5", mob, false},
		{"open 17220005", 0, true},
		{"close 17220005", 0, true},
		{"open 17220006", 0, false},
		{"close", mob, false},
		{"open 17220005 1", 0, false},
		{"set karma 0", 0, true},
		{"set karma 0", bot, true},
		{"set karma 0", mob, false},
		{"set karma 0", strangerMob, false},
		{"set karma 5", 0, false},
		{"set karma 5", bot, true},
		{"set karma 1000", bot, true},
		{"set karma 1001", bot, false},
		{"set karma -1", bot, false},
		{"set karma many", bot, false},
		{"set karma 5", mob, false},
		{"set karma 5", strangerMob, false},
		{"set karma 5", 303, false}, // a player not of the run
		{"set karma -1", 0, false},
		{"set karma", 0, false},
		{"set karma 0 e2eBot", 0, false},
		{"announce hello", 0, false},
		{"shutdown 1", 0, false},
		{"reload npc", 0, false},
		{"tele", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		err := scope(tt.target).check(tt.cmd)
		if tt.ok != (err == nil) || err != nil && !errors.Is(err, ErrCommandRefused) {
			t.Errorf("check(%q) with target %d = %v, want ok %v", tt.cmd, tt.target, err, tt.ok)
		}
	}
}

// TestGMToChar: the wait after a GM teleportto ends on the GM's own landing
// (#1074). A CharInfo of the character broadcast before it, a store or gear
// change, must not end the wait: the helper consumes the GM's own
// TeleportToLocation (Await answers it with Appearing) and then a CharInfo
// of the character.
func TestGMToChar(t *testing.T) {
	const gmID, charID, otherID int32 = 11, 22, 33
	charInfo := func(id int32) botclient.Event { return botclient.CharInfo{ObjectID: id} }
	landed := func(id int32) botclient.Event { return botclient.TeleportToLocation{ObjectID: id} }
	command := botwire.EncodeSendBypassBuildCmd("teleportto e2eBot")
	appearing := botwire.EncodeAppearing()
	tests := []struct {
		name string
		char string
		// in is what the server sends after the command.
		in      []botclient.Event
		wantErr string
		// sent is what the GM sent.
		sent [][]byte
	}{
		{
			"a CharInfo before the landing does not end it", "e2eBot",
			[]botclient.Event{charInfo(charID), landed(gmID), charInfo(charID)},
			"",
			[][]byte{command, appearing},
		},
		{
			"the landing, then the CharInfo", "e2eBot",
			[]botclient.Event{landed(gmID), charInfo(charID)},
			"",
			[][]byte{command, appearing},
		},
		{
			"unrelated events between", "e2eBot",
			[]botclient.Event{charInfo(otherID), landed(otherID), landed(gmID), charInfo(otherID), charInfo(charID)},
			"",
			[][]byte{command, appearing},
		},
		{
			"no landing of the GM", "e2eBot",
			[]botclient.Event{charInfo(charID), landed(otherID), charInfo(charID)},
			"GM teleported to e2eBot",
			[][]byte{command},
		},
		{
			"the landing without the character", "e2eBot",
			[]botclient.Event{landed(gmID), charInfo(otherID)},
			"GM next to e2eBot",
			[][]byte{command, appearing},
		},
		{
			"a CharInfo of the character only before the landing", "e2eBot",
			[]botclient.Event{charInfo(charID), landed(gmID)},
			"GM next to e2eBot",
			[][]byte{command, appearing},
		},
		{
			"a character that is not the run's", "SomePlayer",
			nil, "refused", nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newPipeConn()
			c := newClient("gm", botclient.Self{ObjectID: gmID}, p, fireClock{}, func() {})
			defer c.Close()
			tg := &Target{scope: newScope()}
			tg.scope.addChar("e2eBot", charID)
			gm := &GMClient{Client: c, t: tg}
			for _, ev := range tt.in {
				c.in.push(item{ev: ev})
			}
			// The stream ends after them: a wait that wants more fails on the
			// end instead of hanging.
			c.in.close(io.EOF)
			err := gmToChar(t.Context(), gm, tt.char, charID)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("gmToChar = %v, want nil", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Fatalf("gmToChar = %v, want an error naming %q", err, tt.wantErr)
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if len(p.sent) != len(tt.sent) {
				t.Fatalf("sent %d frames, want %d", len(p.sent), len(tt.sent))
			}
			for i, want := range tt.sent {
				if !bytes.Equal(p.sent[i], want) {
					t.Errorf("frame %d = %x, want %x", i, p.sent[i], want)
				}
			}
			if tt.wantErr == "" {
				if it, ok := c.in.pop(); ok && it.err == nil {
					t.Errorf("unread %T after the wait ended: it ended before the CharInfo that followed the landing", it.ev)
				}
			}
		})
	}
}

// TestTeleporttoOnlyInGMToChar: every scenario's teleportto goes through
// gmToChar, so none ends its wait on a CharInfo that came before the GM's
// own landing (#1074).
func TestTeleporttoOnlyInGMToChar(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		switch f {
		case "helpers_m3_live_test.go", "gm_test.go", "gm.go":
			continue
		}
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), `"teleportto`) {
			t.Errorf("%s sends teleportto itself: use gmToChar", f)
		}
	}
}
