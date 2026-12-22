package boardwhite

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/boar-d-white-foundation/drone/alert"
	"github.com/boar-d-white-foundation/drone/config"
	"github.com/boar-d-white-foundation/drone/db"
	"github.com/boar-d-white-foundation/drone/dbq"
	"github.com/boar-d-white-foundation/drone/leetcode"
	"github.com/boar-d-white-foundation/drone/media"
	"github.com/boar-d-white-foundation/drone/tg"
	tele "gopkg.in/telebot.v4"
)

const (
	keyLCDays      = "boardwhite:leetcode:days"
	keyLCSolutions = "boardwhite:leetcode:solutions"

	keyLCEasyDays                = "boardwhite:leetcode_easy:days"
	keyLCEasySolutions           = "boardwhite:leetcode_easy:solutions"
	keyLCEasyFallbackQuestionIdx = "boardwhite:leetcode_easy:fallback_question_idx"

	keyNCDays      = "boardwhite:neetcode:days"
	keyNCSolutions = "boardwhite:neetcode:solutions"

	keyChatCommunities = "boardwhite:chat_communities"

	keyGreetingsLastGreetedAt = "boardwhite:greetings:last_greeted_at"

	keyOboronaLastGeneratedAt = "boardwhite:oborona:last_generated_at"

	keyOkrValues        = "boardwhite:okr:values"
	keyOkrPinnedMessage = "boardwhite:okr:pinned_message"
)

var (
	lcSubmissionRe = regexp.MustCompile(`https://leetcode\.com.*/submissions/(?:detail/)?(?P<submissionID>-?\d+)`)
)

type MockConfig struct {
	Period     time.Duration
	StickerIDs []string
}

type Config struct {
	CommunityID                int64
	OldChatID                  int64
	Leetcode                   tg.Dest
	LeetcodeEasy               tg.Dest
	Interviews                 tg.Dest
	DailyStickersIDs           []string
	DailyEasyStickerIDs        []string
	DpStickerID                string
	Mocks                      map[string]MockConfig
	GreetingsNewUsersTemplates []string
	GreetingsOldUsersTemplates []string
	OboronaPeriod              time.Duration
	OboronaTemplate            string
	OboronaWords               [][]string
}

type tasks struct {
	postCodeSnippet dbq.Task[postCodeSnippetArgs]
}

type Service struct {
	cfg             Config
	tasks           tasks
	database        db.DB
	telegram        tg.Client
	lcEasyQuestions lcEasyQuestions
	alerts          *alert.Manager
	mediaGenerator  *media.Generator // can be nil
	lcClient        *leetcode.Client
	vcLinkRe        *regexp.Regexp
}

func NewService(
	cfg Config,
	telegram tg.Client,
	database db.DB,
	alerts *alert.Manager,
	mediaGenerator *media.Generator,
	lcClient *leetcode.Client,
	vcLinkRe *regexp.Regexp,
) (*Service, error) {
	questions, err := newLCEasyQuestions()
	if err != nil {
		return nil, fmt.Errorf("load lcEasyQuestions: %w", err)
	}

	return &Service{
		cfg:             cfg,
		database:        database,
		telegram:        telegram,
		lcEasyQuestions: questions,
		alerts:          alerts,
		mediaGenerator:  mediaGenerator,
		lcClient:        lcClient,
		vcLinkRe:        vcLinkRe,
	}, nil
}

func NewServiceFromConfig(
	cfg config.Config,
	telegram tg.Client,
	database db.DB,
	alerts *alert.Manager,
	mediaGenerator *media.Generator,
	lcClient *leetcode.Client,
) (*Service, error) {
	mocks := make(map[string]MockConfig)
	for _, v := range cfg.Mocks {
		period, err := time.ParseDuration(v.Period)
		if err != nil {
			return nil, fmt.Errorf("parse duration %q: %w", v.Period, err)
		}
		mocks[v.Username] = MockConfig{
			Period:     period,
			StickerIDs: v.StickerIDs,
		}
	}

	vcLinkRe := regexp.MustCompile(fmt.Sprintf(
		`(?P<link>https://%s/[^/]+/\d+)`,
		strings.Replace(cfg.VC.Domain, ".", `\.`, -1),
	))
	serviceCfg := Config{
		CommunityID:                cfg.Boardwhite.CommunityID,
		OldChatID:                  cfg.Boardwhite.OldChatID,
		Leetcode:                   tg.Dest(cfg.Boardwhite.Leetcode),
		LeetcodeEasy:               tg.Dest(cfg.Boardwhite.LeetcodeEasy),
		Interviews:                 tg.Dest(cfg.Boardwhite.Interviews),
		DailyStickersIDs:           cfg.DailyStickerIDs,
		DailyEasyStickerIDs:        cfg.DailyEasyStickerIDs,
		DpStickerID:                cfg.DPStickerID,
		Mocks:                      mocks,
		GreetingsNewUsersTemplates: cfg.GreetingsNewUsersTemplates,
		GreetingsOldUsersTemplates: cfg.GreetingsOldUsersTemplates,
		OboronaPeriod:              cfg.Oborona.Period,
		OboronaTemplate:            cfg.Oborona.Template,
		OboronaWords:               cfg.Oborona.Words,
	}
	return NewService(serviceCfg, telegram, database, alerts, mediaGenerator, lcClient, vcLinkRe)
}

const recheckPeriodChatCommunity = 30 * 24 * time.Hour

type chatCommunity struct {
	CommunityID int64     `json:"community_id"`
	CheckedAt   time.Time `json:"checked_at"`
}

func (s *Service) isAllowedChat(ctx context.Context, chat *tele.Chat) (bool, error) {
	if chat == nil || chat.Type == tele.ChatPrivate {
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

type dailyDay struct {
	DayIdx      int64     `json:"day_idx"` // subsequent days must have values v, v+1
	ChatID      int64     `json:"chat_id"`
	MessageID   int       `json:"message_id"`
	PublishedAt time.Time `json:"published_at"`
}

// last day is considered active
func getDailyDays(tx db.Tx, daysKey string) ([]dailyDay, error) {
	days, err := db.GetJsonDefault[[]dailyDay](tx, daysKey, nil)
	if err != nil {
		return nil, fmt.Errorf("get key %s: %w", daysKey, err)
	}

	return days, nil
}

func nextDayIdx(days []dailyDay) int64 {
	if len(days) == 0 {
		return 0
	}

	return days[len(days)-1].DayIdx + 1
}

type publishDailyReq struct {
	dest      tg.Dest
	header    string
	text      string
	stickerID string
	daysKey   string
	days      []dailyDay
}

func (s *Service) publishDaily(tx db.Tx, req publishDailyReq) (int, error) {
	days := req.days
	if len(days) > 0 {
		last := days[len(days)-1]
		err := s.telegram.Unpin(tg.Dest{ChatID: last.ChatID}, last.MessageID)
		if err != nil {
			slog.Error("err unpin", slog.Any("err", err))
		}
	}

	messageID, err := s.telegram.SendSpoilerLink(req.dest, req.header, req.text)
	if err != nil {
		return 0, fmt.Errorf("send daily: %w", err)
	}

	_, err = s.telegram.SendSticker(req.dest, req.stickerID)
	if err != nil {
		return 0, fmt.Errorf("send sticker: %w", err)
	}

	err = s.telegram.Pin(req.dest, messageID)
	if err != nil {
		return 0, fmt.Errorf("pin: %w", err)
	}

	days = append(days, dailyDay{
		DayIdx:      nextDayIdx(days),
		ChatID:      req.dest.ChatID,
		MessageID:   messageID,
		PublishedAt: time.Now(),
	})
	if err := db.SetJson(tx, req.daysKey, days); err != nil {
		return 0, fmt.Errorf("set key %s: %w", req.daysKey, err)
	}

	return messageID, nil
}
