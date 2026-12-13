package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the hunter's chat: the canned reply to a whisper.

// chattyHunter is a hunter with one reply line, so that the reply it draws
// by chance is that line.
func chattyHunter(t *testing.T) *spec {
	t.Helper()
	cfg := hunterConfig(t)
	cfg.Persona.Chat.Replies = []string{"hey"}
	return newHunter(t, cfg)
}

// whispers is the player name's line on the channel kind to the hunter.
func whispers(kind int32, name, text string) botclient.CreatureSay {
	return botclient.CreatureSay{ObjectID: strangerID, Type: kind, Name: name, Text: text}
}

// Features: chat.
//
// A whisper of a player gets one reply, after a few seconds, to its sender.
// A line on another channel, a whisper of another bot and a whisper the
// hunter reads as a command get none.
func TestSpecHunterChatReplies(t *testing.T) {
	for _, tt := range []struct {
		name    string
		line    botclient.CreatureSay
		replies bool
	}{
		{name: "a player's whisper", line: whispers(botwire.ChatTell, "Alden", "hi there"), replies: true},
		{name: "the all channel", line: whispers(0, "Alden", "hi there")},
		{name: "a bot's whisper", line: whispers(botwire.ChatTell, "AldenBot", "hi there")},
		{name: "a command", line: whispers(botwire.ChatTell, "Alden", "follow")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := chattyHunter(t)
			s.feed(tt.line)
			if !tt.replies {
				if got := countFrames[botwire.ClientSay2](s.framesFor(30 * time.Second)); got != 0 {
					t.Fatalf("%d replies to %q", got, tt.line.Text)
				}
				return
			}
			s.quiet(2 * time.Second)
			s.want(12*time.Second, "chat", botwire.ClientSay2{Text: "hey", Channel: botwire.ChatTell, Target: tt.line.Name})
		})
	}
}

// Features: chat.
//
// The same player is not answered again for minutes.
func TestSpecHunterChatAnswersASenderOnce(t *testing.T) {
	s := chattyHunter(t)
	s.feed(whispers(botwire.ChatTell, "Alden", "hi"))
	s.want(15*time.Second, "chat", botwire.ClientSay2{Text: "hey", Channel: botwire.ChatTell, Target: "Alden"})
	s.played(time.Minute)
	s.feed(whispers(botwire.ChatTell, "Alden", "you there?"))
	if got := countFrames[botwire.ClientSay2](s.framesFor(30 * time.Second)); got != 0 {
		t.Fatalf("%d more replies", got)
	}
}
