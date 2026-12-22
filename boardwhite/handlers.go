package boardwhite

import (
	"context"
	"fmt"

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

func (s *Service) handler(ctx context.Context, f func(context.Context, tele.Context) error) tele.HandlerFunc {
	return func(c tele.Context) error {
		if chat := c.Chat(); chat != nil && chat.ID == s.cfg.OldChatID {
			return nil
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
