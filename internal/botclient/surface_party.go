package botclient

import "time"

// What the new brain's party package takes from kept code that stays
// unexported here (docs/new-brain.md section 6, docs/new-brain/party.md): the
// system messages a lead bot reads, the texts of the 1987 refusals, the
// replies to a join, the command channel's ask and its pacing, and the two
// helpers of the replies. Names and wrappers, no logic of their own.

// The system messages a lead bot reads (server network/party.go
// requestJoinParty, party/party.go BeginInvite and remove). MsgS1IsBusyTryLater
// (153) is pvp's.
const (
	MsgLeftParty         = msgLeftParty
	MsgWrongTarget       = msgWrongTarget
	MsgOnlyLeaderInvites = msgOnlyLeaderInvites
	MsgPartyFull         = msgPartyFull
	MsgAlreadyInParty    = msgAlreadyInParty
	MsgWaitingForReply   = msgWaitingForReply
	MsgNoSuchInvitee     = msgNoSuchInvitee
	MsgIgnoredBy         = msgIgnoredBy
	MsgBlockedEverything = msgBlockedEverything
	MsgS1                = msgS1
)

// The texts of the 1987 refusals: the invitee is detached or either side is
// jailed.
const (
	InviteDetachedText = inviteDetachedText
	InviteJailedText   = inviteJailedText
)

// The replies to a join (docs/parties/players.md).
const (
	ReplyJoinPartyFull = replyPartyFull
	ReplyJoinAskPrefix = replyAskPrefix
)

// UserCommandChannelList is /channellistupdate (userCommandChannelList).
const UserCommandChannelList = userCommandChannelList

// The command channel's ask pacing (channelAskGap, channelRetry,
// channelRefresh).
const (
	ChannelAskGap  = channelAskGap
	ChannelRetry   = channelRetry
	ChannelRefresh = channelRefresh
)

// JoinAllows reports whether a join reply at now stays within limit, and
// counts it when it does (joinAllows).
func (l *ChatLog) JoinAllows(now time.Time, limit int) bool { return l.joinAllows(now, limit) }

// ClipChat cuts text to the length of one chat line (clipChat).
func ClipChat(text string) string { return clipChat(text) }
