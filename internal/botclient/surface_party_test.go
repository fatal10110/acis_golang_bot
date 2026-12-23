package botclient

import (
	"testing"
	"time"
)

// TestPartySurface holds the exported names to the unexported ones they
// stand for, and the two wrappers to what they wrap.
func TestPartySurface(t *testing.T) {
	if MsgLeftParty != msgLeftParty || MsgS1 != msgS1 || MsgAlreadyInParty != msgAlreadyInParty || InviteJailedText != inviteJailedText ||
		ReplyJoinPartyFull != replyPartyFull || ReplyJoinAskPrefix != replyAskPrefix || UserCommandChannelList != userCommandChannelList ||
		ChannelAskGap != channelAskGap || ChannelRetry != channelRetry || ChannelRefresh != channelRefresh {
		t.Error("an exported name differs from the one it stands for")
	}
	long := make([]rune, chatMaxText+10)
	for i := range long {
		long[i] = 'a'
	}
	if got := ClipChat(string(long)); got != clipChat(string(long)) || len(got) != chatMaxText {
		t.Errorf("ClipChat kept %d bytes, want %d", len(got), chatMaxText)
	}
	l, now := NewChatLog(), time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	if !l.JoinAllows(now, 1) || l.JoinAllows(now, 1) || !l.JoinAllows(now.Add(joinReplyWindow), 1) {
		t.Error("JoinAllows does not count one reply per window")
	}
}
