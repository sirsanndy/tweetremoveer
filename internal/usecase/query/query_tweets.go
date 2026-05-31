package query

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"tweet-archive/internal/entity"
	"tweet-archive/internal/infra/logger"
	"tweet-archive/internal/usecase"
)

type QueryTweetsUseCase struct {
	tweetRepo usecase.TweetRepository
	logger    *zap.Logger
}

func NewQueryTweetsUseCase(tweetRepo usecase.TweetRepository, log *zap.Logger) *QueryTweetsUseCase {
	return &QueryTweetsUseCase{tweetRepo: tweetRepo, logger: log}
}

func (uc *QueryTweetsUseCase) ByDate(ctx context.Context, date string) ([]*entity.Tweet, error) {
	log := logger.WithTrace(ctx, uc.logger)
	log.Info("QueryTweetsUseCase.ByDate started", zap.String("date", date))

	tweets, err := uc.tweetRepo.GetByDate(ctx, date)
	if err != nil {
		log.Error("ByDate query failed", zap.String("date", date), zap.Error(err))
		return nil, fmt.Errorf("query by date %q: %w", date, err)
	}

	log.Info("QueryTweetsUseCase.ByDate finished",
		zap.String("date", date),
		zap.Int("result_count", len(tweets)),
	)
	return tweets, nil
}

func (uc *QueryTweetsUseCase) ByText(ctx context.Context, substring string) ([]*entity.Tweet, error) {
	log := logger.WithTrace(ctx, uc.logger)
	log.Info("QueryTweetsUseCase.ByText started", zap.String("substring", substring))

	tweets, err := uc.tweetRepo.SearchByText(ctx, substring)
	if err != nil {
		log.Error("ByText query failed", zap.String("substring", substring), zap.Error(err))
		return nil, fmt.Errorf("search by text %q: %w", substring, err)
	}

	log.Info("QueryTweetsUseCase.ByText finished",
		zap.String("substring", substring),
		zap.Int("result_count", len(tweets)),
	)
	return tweets, nil
}

func (uc *QueryTweetsUseCase) ByYearRange(ctx context.Context, fromYear, toYear int) ([]*entity.Tweet, error) {
	log := logger.WithTrace(ctx, uc.logger)
	log.Info("QueryTweetsUseCase.ByYearRange started",
		zap.Int("from_year", fromYear),
		zap.Int("to_year", toYear),
	)

	if fromYear > toYear {
		return nil, fmt.Errorf("from_year (%d) must be <= to_year (%d)", fromYear, toYear)
	}

	tweets, err := uc.tweetRepo.GetByYearRange(ctx, fromYear, toYear)
	if err != nil {
		log.Error("ByYearRange query failed", zap.Error(err))
		return nil, fmt.Errorf("query by year range %d-%d: %w", fromYear, toYear, err)
	}

	log.Info("QueryTweetsUseCase.ByYearRange finished",
		zap.Int("from_year", fromYear),
		zap.Int("to_year", toYear),
		zap.Int("result_count", len(tweets)),
	)
	return tweets, nil
}
