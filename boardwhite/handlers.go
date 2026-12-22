package boardwhite

import (
	"context"
	"fmt"
	"time"

	"github.com/boar-d-white-foundation/drone/db"
	"github.com/boar-d-white-foundation/drone/tg"
	tele "gopkg.in/telebot.v4"
)

func (s *Service) RegisterHandlers(ctx context.Context, registry tg.HandlerRegistry) {
	lcStatsHandler := s.makeStatsHandler(keyLCDays, keyLCSolutions, ratingOpts{})
	lcEasyStatsHandler := s.makeStatsHandler(
		keyLCEasyDays,
		keyLCEasySolutions,
		ratingOpts{noComplexityEstimations: true},
	)
	ncStatsHandler := s.makeStatsHandler(keyNCDays, keyNCSolutions, ratingOpts{})

	registry.RegisterHandler(tele.OnUserJoined, "OnGreetJoinedUser", s.handler(ctx, s.OnGreetJoinedUser))
	registry.RegisterHandler(
		tele.OnCommunityChatJoined, "OnGreetCommunityJoinedUser", s.handler(ctx, s.OnGreetJoinedUser),
	)

	registry.RegisterHandler(tele.OnText, "OnLeetCodeUpdateText", s.handler(ctx, lcStatsHandler))
	registry.RegisterHandler(tele.OnPhoto, "OnLeetCodeUpdatePhoto", s.handler(ctx, lcStatsHandler))
	registry.RegisterHandler(tele.OnText, "OnLeetCodeEasyUpdateText", s.handler(ctx, lcEasyStatsHandler))
	registry.RegisterHandler(tele.OnPhoto, "OnLeetCodeEasyUpdatePhoto", s.handler(ctx, lcEasyStatsHandler))
	registry.RegisterHandler(tele.OnText, "OnNeetCodeUpdateText", s.handler(ctx, ncStatsHandler))
	registry.RegisterHandler(tele.OnPhoto, "OnNeetCodeUpdatePhoto", s.handler(ctx, ncStatsHandler))
	registry.RegisterHandler(tele.OnText, "OnMock", s.handler(ctx, s.OnMock))
	registry.RegisterHandler(tele.OnPinned, "OnBotPinned", s.handler(ctx, s.OnBotPinned))
	registry.RegisterHandler(tele.OnText, "OnGenerateVCPdf", s.handler(ctx, s.OnGenerateVCPdf))
	registry.RegisterHandler(tele.OnText, "OnPostTwitterEmbed", s.handler(ctx, s.OnPostTwitterEmbed))
	registry.RegisterHandler(tele.OnText, "OnOborona", s.handler(ctx, s.OnOborona))
	registry.RegisterHandler(tele.OnText, "OnUpdateOkr", s.handler(ctx, s.OnUpdateOkr))
	registry.RegisterHandler(tele.OnText, "OnRemoveOkr", s.handler(ctx, s.OnRemoveOkr))
}

const recheckPeriodChatCommunity = 30 * 24 * time.Hour

type chatCommunity struct {
	CommunityID int64     `json:"community_id"`
	CheckedAt   time.Time `json:"checked_at"`
}

func (s *Service) isAllowedChat(ctx context.Context, chat *tele.Chat) (bool, error) {
	if chat == nil || chat.Type == tele.ChatPrivate || chat.ID == s.cfg.OldChatID {
		return false, nil
	}

	allowed := false
	err := s.database.Do(ctx, func(tx db.Tx) error {
		communities, err := db.GetJsonDefault(tx, keyChatCommunities, make(map[int64]chatCommunity))
		if err != nil {
			return fmt.Errorf("get chat communities: %w", err)
		}

		cached, ok := communities[chat.ID]
		if !ok || time.Since(cached.CheckedAt) >= recheckPeriodChatCommunity {
			communityID, err := s.telegram.ChatCommunityID(tg.Dest{ChatID: chat.ID})
			if err != nil {
				return fmt.Errorf("get chat community: %w", err)
			}

			cached = chatCommunity{
				CommunityID: communityID,
				CheckedAt:   time.Now(),
			}
			communities[chat.ID] = cached
			if err := db.SetJson(tx, keyChatCommunities, communities); err != nil {
				return fmt.Errorf("set chat communities: %w", err)
			}
		}

		allowed = cached.CommunityID == s.cfg.CommunityID
		return nil
	})
	if err != nil {
		return false, err
	}

	return allowed, nil
}

func (s *Service) handler(ctx context.Context, f func(context.Context, tele.Context) error) tele.HandlerFunc {
	return func(c tele.Context) error {
		if allowed, err := s.isAllowedChat(ctx, c.Chat()); err != nil || !allowed {
			return err
		}

		return f(ctx, c)
	}
}

func (s *Service) OnBotPinned(ctx context.Context, c tele.Context) error {
	msg := c.Message()
	if msg == nil || msg.Chat == nil || msg.PinnedMessage == nil {
		return nil
	}
	if msg.Sender == nil || msg.Sender.ID != s.telegram.BotID() {
		return nil
	}

	err := s.telegram.Delete(tg.DestOf(msg), msg.ID)
	if err != nil {
		return fmt.Errorf("delete pinned message notification: %w", err)
	}

	return nil
}
