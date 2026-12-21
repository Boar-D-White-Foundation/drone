package boardwhite

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/boar-d-white-foundation/drone/tg"
	tele "gopkg.in/telebot.v4"
)

var twitterLinkRe = regexp.MustCompile(`(https?://)?(www\.)?\b(x\.com|twitter\.com)/[-a-zA-Z0-9@:%_+~#?&/=]+`)

func (s *Service) OnPostTwitterEmbed(ctx context.Context, c tele.Context) error {
	msg, chat := c.Message(), c.Chat()
	if msg == nil {
		return nil
	}
	if allowed, err := s.isAllowedChat(ctx, chat); err != nil || !allowed {
		return err
	}

	matchedTwitterLinks := twitterLinkRe.FindStringSubmatch(msg.Text)
	if len(matchedTwitterLinks) == 0 {
		return nil
	}

	firstTwitterLink := matchedTwitterLinks[0]
	embedTwitterLink := strings.Replace(firstTwitterLink, "x.com/", "i.fixupx.com/", 1)
	embedTwitterLink = strings.Replace(embedTwitterLink, "twitter.com/", "i.fixupx.com/", 1)

	_, err := s.telegram.ReplyWithText(tg.DestOf(msg), msg.ID, embedTwitterLink)
	if err != nil {
		return fmt.Errorf("reply with twitter embed: %w", err)
	}

	return nil
}
