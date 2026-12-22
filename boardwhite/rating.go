package boardwhite

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/boar-d-white-foundation/drone/db"
	"github.com/boar-d-white-foundation/drone/leetcode"
	"github.com/boar-d-white-foundation/drone/retry"
	"github.com/boar-d-white-foundation/drone/tg"
	"golang.org/x/exp/slog"
	tele "gopkg.in/telebot.v4"
)

var estimatedComplexityRe = regexp.MustCompile(`[OoоО]\s?\((.+)\)[^OoоО]*[OoоО]\s?\((.+)\)`)

type solutionKey struct {
	DayIdx int64 `json:"day_idx"`
	UserID int64 `json:"user_id"`
}

func (k *solutionKey) UnmarshalText(data []byte) error {
	parts := strings.Split(string(data), "|")
	if len(parts) != 2 {
		return errors.New("invalid parts")
	}
	dayIdx, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return err
	}
	userID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return err
	}
	k.DayIdx = dayIdx
	k.UserID = userID
	return nil
}

func (k solutionKey) MarshalText() ([]byte, error) {
	return []byte(fmt.Sprintf("%d|%d", k.DayIdx, k.UserID)), nil
}

type solution struct {
	Update tele.Update `json:"update"`
}

type solutions map[solutionKey]solution

func okReaction(hasComplexityEstimate bool) tg.Reaction {
	if hasComplexityEstimate {
		return tg.ReactionFire
	}
	return tg.ReactionOk
}

func (s *Service) makeStatsHandler(
	daysKey string,
	solutionsKey string,
	ratingOpts ratingOpts,
) func(context.Context, tele.Context) error {
	return func(ctx context.Context, c tele.Context) error {
		update, msg, sender := c.Update(), c.Message(), c.Sender()
		if msg == nil || sender == nil || msg.Chat == nil {
			return nil
		}
		if msg.ReplyTo == nil || msg.ReplyTo.Sender.ID != s.telegram.BotID() {
			return nil
		}

		dest := tg.DestOf(msg)
		set := tg.SetReactionFor(s.telegram, dest, msg.ID)
		return s.database.Do(ctx, func(tx db.Tx) error {
			days, err := getDailyDays(tx, daysKey)
			if err != nil {
				return err
			}
			dayPos := slices.IndexFunc(days, func(day dailyDay) bool {
				return day.ChatID == msg.Chat.ID && day.MessageID == msg.ReplyTo.ID
			})
			if dayPos == -1 {
				return nil
			}

			switch {
			case len(msg.Text) > 0:
				match := lcSubmissionRe.FindStringSubmatch(msg.Text)
				if len(match) < 2 {
					return set(tg.ReactionClown)
				}

				submissionID, err := leetcode.ParseSubmissionID(match[1])
				if err != nil {
					return set(tg.ReactionClown)
				}

				backoff := retry.LinearBackoff{
					Delay:       time.Millisecond * 50,
					MaxAttempts: 3,
				}
				submission, err := retry.Do(
					ctx, "get lc submission "+submissionID.String(), backoff,
					func() (leetcode.Submission, error) {
						submission, err := s.lcClient.GetSubmission(ctx, submissionID)
						if err != nil {
							return leetcode.Submission{}, fmt.Errorf("get lc submission %s: %w", submissionID, err)
						}

						return submission, err
					},
				)
				if err != nil {
					return err
				}

				if !submission.IsSolved() {
					return set(tg.ReactionClown)
				}

				if s.mediaGenerator != nil {
					err := s.tasks.postCodeSnippet.Schedule(tx, 1, postCodeSnippetArgs{
						Dest:       dest,
						MessageID:  msg.ID,
						Submission: submission,
					})
					if err != nil {
						s.alerts.Errorxf(err, "err schedule post code snippet: %v", msg.Text)
					}
				}
			case msg.Photo != nil:
				if !msg.HasMediaSpoiler {
					return set(tg.ReactionClown)
				}
			default:
				return set(tg.ReactionClown)
			}

			if dayPos != len(days)-1 {
				return set(tg.ReactionMoai) // deadline miss
			}

			sols, err := db.GetJsonDefault(tx, solutionsKey, make(solutions))
			if err != nil {
				return fmt.Errorf("get solutions: %w", err)
			}

			key := solutionKey{
				DayIdx: days[dayPos].DayIdx,
				UserID: sender.ID,
			}

			oldSol, ok := sols[key]
			hasComplexityEstimate := !ratingOpts.noComplexityEstimations && extractEstimatedComplexity(*msg).isFull()
			oldSolHasComplexityEstimate := !ratingOpts.noComplexityEstimations && oldSol.Update.Message != nil &&
				extractEstimatedComplexity(*oldSol.Update.Message).isFull()

			if ok && (ratingOpts.noComplexityEstimations || oldSolHasComplexityEstimate || !hasComplexityEstimate) {
				return set(okReaction(hasComplexityEstimate)) // keep only first solution to not ruin solve time stats
			}

			sols[key] = solution{Update: update}
			if err := db.SetJson(tx, solutionsKey, sols); err != nil {
				return fmt.Errorf("set solutions: %w", err)
			}

			return set(okReaction(hasComplexityEstimate))
		})
	}
}

func (s *Service) publishRating(
	ctx context.Context,
	questionsToInclude int,
	opts ratingOpts,
	header string,
	dest tg.Dest,
	daysKey string,
	solutionsKey string,
) error {
	return s.database.Do(ctx, func(tx db.Tx) error {
		days, err := getDailyDays(tx, daysKey)
		if err != nil {
			return err
		}

		sols, err := db.GetJson[solutions](tx, solutionsKey)
		switch {
		case err == nil:
		case errors.Is(err, db.ErrKeyNotFound):
			return nil
		default:
			return fmt.Errorf("get solutions: %w", err)
		}

		lastDayIdx := nextDayIdx(days) - 1
		rating := buildRating(sols, lastDayIdx-int64(questionsToInclude)+1, lastDayIdx, opts)
		if len(rating.rows) == 0 {
			slog.Info("rating is empty skipping posting", slog.String("header", header))
			return nil
		}

		_, err = s.telegram.SendMarkdownV2(dest, rating.toMarkdownV2(header))
		if err != nil {
			return fmt.Errorf("send rating: %w", err)
		}

		return nil
	})
}

type ratingRow struct {
	Mention             string
	Solved              int
	CurrentStreak       int
	MaxStreak           int
	ComplexityEstimates int
	SolveTime           time.Duration
}

func (r ratingRow) less(other ratingRow) bool {
	if r.Solved != other.Solved {
		return -r.Solved < -other.Solved
	}
	if r.CurrentStreak != other.CurrentStreak {
		return -r.CurrentStreak < -other.CurrentStreak
	}
	if r.MaxStreak != other.MaxStreak {
		return -r.MaxStreak < -other.MaxStreak
	}
	if r.ComplexityEstimates != other.ComplexityEstimates {
		return -r.ComplexityEstimates < -other.ComplexityEstimates
	}
	return r.SolveTime < other.SolveTime
}

type ratingOpts struct {
	noComplexityEstimations bool
}

type rating struct {
	rows []ratingRow
	opts ratingOpts
}

type complexity struct {
	time   string
	memory string
}

func (c complexity) isFull() bool {
	return len(c.time) > 0 && len(c.memory) > 0
}

func extractEstimatedComplexity(msg tele.Message) complexity {
	var text string
	if len(msg.Caption) > 0 {
		text = msg.Caption
	} else {
		text = msg.Text
	}
	match := estimatedComplexityRe.FindStringSubmatch(text)
	if len(match) < 3 {
		return complexity{}
	}

	return complexity{
		time:   match[1],
		memory: match[2],
	}
}

func buildRating(sols solutions, dayIdxFrom, dayIdxTo int64, opts ratingOpts) rating {
	type userSolution struct {
		solutionKey
		solution
	}

	userSolutions := make(map[int64][]userSolution)
	for key, solution := range sols {
		if !(key.DayIdx >= dayIdxFrom && key.DayIdx <= dayIdxTo) {
			continue
		}
		userSolutions[key.UserID] = append(userSolutions[key.UserID], userSolution{
			solutionKey: key,
			solution:    solution,
		})
	}

	rows := make([]ratingRow, 0, len(userSolutions))
	for _, solutions := range userSolutions {
		sort.Slice(solutions, func(i, j int) bool {
			return solutions[i].DayIdx < solutions[j].DayIdx
		})

		row := ratingRow{}
		currIdx, currStreak, maxStreak := int64(0), 0, 0
		for _, sol := range solutions {
			msg := sol.Update.Message
			if msg == nil || msg.Sender == nil || msg.ReplyTo == nil {
				continue
			}
			row.Mention = tg.BuildMentionMarkdownV2(*msg.Sender)
			row.Solved++
			row.SolveTime += msg.Time().Sub(msg.ReplyTo.Time())
			if !opts.noComplexityEstimations && extractEstimatedComplexity(*msg).isFull() {
				row.ComplexityEstimates++
			}

			if sol.DayIdx-currIdx > 1 {
				maxStreak = max(maxStreak, currStreak)
				currStreak = 0
			}
			currStreak++
			currIdx = sol.DayIdx
		}
		if dayIdxTo-currIdx > 1 { // we allow gap of one because there's time after rating post and before next daily
			maxStreak = max(maxStreak, currStreak)
			currStreak = 0
		}
		row.CurrentStreak = currStreak
		row.MaxStreak = max(maxStreak, currStreak)
		rows = append(rows, row)
	}

	sort.Slice(rows, func(i, j int) bool {
		return rows[i].less(rows[j])
	})
	return rating{
		rows: rows,
		opts: opts,
	}
}

func (r rating) toMarkdownV2(header string) string {
	var buf strings.Builder
	buf.Grow(len(header) + len(r.rows)*30)
	buf.WriteString(tg.EscapeMD(header) + "\n")
	for _, row := range r.rows {
		solveTime := tg.EscapeMD(fmt.Sprintf("%.1fh", row.SolveTime.Hours()))
		buf.WriteString(fmt.Sprintf(
			"%s \\- solved %d, streak %d, max streak %d, ",
			row.Mention, row.Solved, row.CurrentStreak, row.MaxStreak,
		))
		if !r.opts.noComplexityEstimations {
			buf.WriteString(tg.EscapeMD(fmt.Sprintf("O(f) estimates %d, ", row.ComplexityEstimates)))
		}
		buf.WriteString(fmt.Sprintf("total time %s\n", solveTime))
	}
	return buf.String()
}
