package boardwhite

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/boar-d-white-foundation/drone/db"
	"github.com/boar-d-white-foundation/drone/iterx"
	"github.com/boar-d-white-foundation/drone/leetcode"
	"golang.org/x/exp/rand"
)

const (
	defaultDailyHeader     = "LeetCode Daily Question"
	defaultDailyEasyHeader = "LeetCode Daily Easy Question"
)

func (s *Service) PublishLCDaily(ctx context.Context) error {
	dailyInfo, err := leetcode.GetDailyInfo(ctx)
	if err != nil {
		return fmt.Errorf("get link: %w", err)
	}

	stickerID, err := iterx.PickRandom(s.cfg.DailyStickersIDs)
	if err != nil {
		return fmt.Errorf("get sticker: %w", err)
	}

	return s.database.Do(ctx, func(tx db.Tx) error {
		days, err := getDailyDays(tx, keyLCDays)
		if err != nil {
			return fmt.Errorf("get lc days: %w", err)
		}

		_, err = s.publishDaily(tx, publishDailyReq{
			dest:      s.cfg.Leetcode,
			header:    defaultDailyHeader,
			text:      dailyInfo.Link,
			stickerID: stickerID,
			daysKey:   keyLCDays,
			days:      days,
		})
		if err != nil {
			return fmt.Errorf("publish lc daily: %w", err)
		}

		return nil
	})
}

func (s *Service) PublishLCRating(ctx context.Context) error {
	return s.publishRating(
		ctx,
		35,
		ratingOpts{},
		"Leetcode leaderboard (last 35 questions):",
		s.cfg.Leetcode,
		keyLCDays,
		keyLCSolutions,
	)
}

type lcEasyQuestions struct {
	questions        []leetcode.Question
	shuffledPosition []int
}

func newLCEasyQuestions() (lcEasyQuestions, error) {
	questions, err := leetcode.Questions()
	if err != nil {
		return lcEasyQuestions{}, fmt.Errorf("get lc questions: %w", err)
	}

	easyQuestions := make([]leetcode.Question, 0)
	for _, q := range questions {
		if q.Difficulty == leetcode.DifficultyEasy && !q.IsPremium {
			easyQuestions = append(easyQuestions, q)
		}
	}

	// use pseudorandom deterministic order for fallback questions
	rnd := rand.New(rand.NewSource(315135236))
	shuffledPosition := make([]int, 0, len(easyQuestions))
	for i := range easyQuestions {
		shuffledPosition = append(shuffledPosition, i)
	}
	for i := range shuffledPosition {
		j := rnd.Intn(i + 1)
		shuffledPosition[i], shuffledPosition[j] = shuffledPosition[j], shuffledPosition[i]
	}

	result := lcEasyQuestions{
		questions:        easyQuestions,
		shuffledPosition: shuffledPosition,
	}
	return result, nil
}

func (eq *lcEasyQuestions) getNextQuestion(tx db.Tx) (leetcode.Question, error) {
	idx, err := db.GetJsonDefault[int](tx, keyLCEasyFallbackQuestionIdx, 0)
	if err != nil {
		return leetcode.Question{}, fmt.Errorf("get idx: %w", err)
	}

	question := eq.questions[eq.shuffledPosition[idx%len(eq.questions)]]
	idx++
	if err := db.SetJson(tx, keyLCEasyFallbackQuestionIdx, idx); err != nil {
		return leetcode.Question{}, fmt.Errorf("set keyLCEasyFallbackQuestionIdx: %w", err)
	}

	return question, nil
}

func (s *Service) PublishLCEasyDaily(ctx context.Context) error {
	dailyInfo, err := leetcode.GetDailyInfo(ctx)
	if err != nil {
		return fmt.Errorf("get link: %w", err)
	}

	stickerID, err := iterx.PickRandom(s.cfg.DailyEasyStickerIDs)
	if err != nil {
		return fmt.Errorf("get sticker: %w", err)
	}

	return s.database.Do(ctx, func(tx db.Tx) error {
		days, err := getDailyDays(tx, keyLCEasyDays)
		if err != nil {
			return fmt.Errorf("get lc easy days: %w", err)
		}

		link, err := s.selectLCEasyDailyLink(tx, dailyInfo)
		if err != nil {
			return fmt.Errorf("select link: %w", err)
		}

		_, err = s.publishDaily(tx, publishDailyReq{
			dest:      s.cfg.LeetcodeEasy,
			header:    defaultDailyEasyHeader,
			text:      link,
			stickerID: stickerID,
			daysKey:   keyLCEasyDays,
			days:      days,
		})
		if err != nil {
			return fmt.Errorf("publish lc easy daily: %w", err)
		}

		return nil
	})
}

func (s *Service) selectLCEasyDailyLink(
	tx db.Tx,
	dailyInfo leetcode.DailyInfo,
) (string, error) {
	if dailyInfo.Difficulty == leetcode.DifficultyEasy {
		slog.Info("daily is easy, selecting it")
		return dailyInfo.Link, nil
	}

	slog.Info("daily is not easy, selecting fallback")
	question, err := s.lcEasyQuestions.getNextQuestion(tx)
	if err != nil {
		return "", fmt.Errorf("get fallback question: %w", err)
	}

	return question.Link, nil
}

func (s *Service) PublishLCEasyRating(ctx context.Context) error {
	return s.publishRating(
		ctx,
		35,
		ratingOpts{noComplexityEstimations: true},
		"Leetcode easy leaderboard (last 35 questions):",
		s.cfg.LeetcodeEasy,
		keyLCEasyDays,
		keyLCEasySolutions,
	)
}
