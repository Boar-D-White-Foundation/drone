package boardwhite

import (
	"context"
	"fmt"

	"github.com/boar-d-white-foundation/drone/db"
	"github.com/boar-d-white-foundation/drone/iterx"
	"github.com/boar-d-white-foundation/drone/tg"
	tele "gopkg.in/telebot.v4"
)

func greetedUsersKey(chatID int64) string {
	return fmt.Sprintf("boardwhite:greetings:%d:greeted_users", chatID)
}

func (s *Service) OnGreetJoinedUser(ctx context.Context, c tele.Context) error {
	msg, chat := c.Message(), c.Chat()
	if msg == nil {
		return nil
	}
	if allowed, err := s.isAllowedChat(ctx, chat); err != nil || !allowed {
		return err
	}

	// joins from a community come without new_chat_members, the joined user is the message author
	user := msg.UserJoined
	if msg.CommunityChatJoined != nil {
		user = msg.Sender
	}
	if user == nil || user.IsBot {
		return nil
	}

	key := greetedUsersKey(chat.ID)
	return s.database.Do(ctx, func(tx db.Tx) error {
		greetedUsers, err := db.GetJsonDefault(tx, key, make(map[int64]struct{}))
		if err != nil {
			return fmt.Errorf("get greetedUsers: %w", err)
		}

		var templates []string
		if _, ok := greetedUsers[user.ID]; ok {
			templates = s.cfg.GreetingsOldUsersTemplates
		} else {
			templates = s.cfg.GreetingsNewUsersTemplates
		}

		template, err := iterx.PickRandom(templates)
		if err != nil {
			return fmt.Errorf("pick template :%w", err)
		}

		username := tg.BuildMentionMarkdownV2(*user)
		greetMessage := fmt.Sprintf(template, username)
		_, err = s.telegram.SendMarkdownV2(tg.DestOf(msg), greetMessage)
		if err != nil {
			return fmt.Errorf("greet user: %w", err)
		}

		greetedUsers[user.ID] = struct{}{}
		if err := db.SetJson(tx, key, greetedUsers); err != nil {
			return fmt.Errorf("set %q: %w", key, err)
		}

		return nil
	})
}
