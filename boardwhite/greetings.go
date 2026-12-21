package boardwhite

import (
	"context"
	"fmt"
	"time"

	"github.com/boar-d-white-foundation/drone/db"
	"github.com/boar-d-white-foundation/drone/iterx"
	"github.com/boar-d-white-foundation/drone/tg"
	tele "gopkg.in/telebot.v4"
)

// users usually join several chats at once, one greeting is enough
const greetingsCooldown = 24 * time.Hour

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

	return s.database.Do(ctx, func(tx db.Tx) error {
		lastGreetedAt, err := db.GetJsonDefault(tx, keyGreetingsLastGreetedAt, make(map[int64]time.Time))
		if err != nil {
			return fmt.Errorf("get last greeted at: %w", err)
		}

		greetedAt, isOldUser := lastGreetedAt[user.ID]
		if isOldUser && time.Since(greetedAt) < greetingsCooldown {
			return nil
		}

		templates := s.cfg.GreetingsNewUsersTemplates
		if isOldUser {
			templates = s.cfg.GreetingsOldUsersTemplates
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

		lastGreetedAt[user.ID] = time.Now()
		if err := db.SetJson(tx, keyGreetingsLastGreetedAt, lastGreetedAt); err != nil {
			return fmt.Errorf("set last greeted at: %w", err)
		}

		return nil
	})
}
