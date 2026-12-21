package tg

import (
	"strconv"

	tele "gopkg.in/telebot.v3"
)

type Dest struct {
	ChatID   int64 `json:"chat_id"`
	ThreadID int   `json:"thread_id,omitempty"`
}

func DestOf(msg *tele.Message) Dest {
	dest := Dest{ChatID: msg.Chat.ID}
	// in non-forum supergroups replies also carry message_thread_id, but it's not a topic one can send to
	if msg.TopicMessage {
		dest.ThreadID = msg.ThreadID
	}
	return dest
}

func (d Dest) recipient() tele.ChatID {
	return tele.ChatID(d.ChatID)
}

func (d Dest) stored(messageID int) tele.StoredMessage {
	return tele.StoredMessage{
		MessageID: strconv.Itoa(messageID),
		ChatID:    d.ChatID,
	}
}

// https://core.telegram.org/bots/api#reactiontype
var (
	ReactionClown       = NewReactionEmoji("🤡")
	ReactionOk          = NewReactionEmoji("👌")
	ReactionFire        = NewReactionEmoji("🔥")
	ReactionMoai        = NewReactionEmoji("🗿")
	ReactionEgor        = NewReactionEmoji("🌚")
	ReactionThumbsUp    = NewReactionEmoji("👍")
	ReactionHotDog      = NewReactionEmoji("🌭")
	ReactionEyes        = NewReactionEmoji("👀")
	ReactionHeadExplode = NewReactionEmoji("🤯")
	ReactionWriting     = NewReactionEmoji("✍")
)

type Reaction struct {
	Type    string `json:"type"`
	Emoji   string `json:"emoji,omitempty"`
	EmojiID string `json:"custom_emoji_id,omitempty"`
}

func NewReactionEmoji(emoji string) Reaction {
	return Reaction{
		Type:  "emoji",
		Emoji: emoji,
	}
}

func NewReactionCustomEmoji(emojiID string) Reaction {
	return Reaction{
		Type:    "custom_emoji",
		EmojiID: emojiID,
	}
}

func (e Reaction) IsCustom() bool {
	return e.Type == "custom_emoji"
}
