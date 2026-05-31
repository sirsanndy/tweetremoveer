package loader

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"tweet-archive/internal/entity"
	"tweet-archive/internal/infra/logger"
	"tweet-archive/internal/usecase"
)

type LoadTweetsUseCase struct {
	archiveLoader usecase.ArchiveLoader
	tweetRepo     usecase.TweetRepository
	logger        *zap.Logger
}

func NewLoadTweetsUseCase(
	archiveLoader usecase.ArchiveLoader,
	tweetRepo usecase.TweetRepository,
	log *zap.Logger,
) *LoadTweetsUseCase {
	return &LoadTweetsUseCase{
		archiveLoader: archiveLoader,
		tweetRepo:     tweetRepo,
		logger:        log,
	}
}

func (uc *LoadTweetsUseCase) Execute(ctx context.Context, archivePath string) ([]*entity.Tweet, error) {
	log := logger.WithTrace(ctx, uc.logger)
	log.Info("LoadTweetsUseCase.Execute started", zap.String("archive_path", archivePath))

	tweets, err := uc.archiveLoader.Load(ctx, archivePath)
	if err != nil {
		log.Error("failed to load archive",
			zap.String("archive_path", archivePath),
			zap.Error(err),
		)
		return nil, fmt.Errorf("load archive: %w", err)
	}
	log.Info("archive parsed", zap.Int("tweet_count", len(tweets)))

	if len(tweets) == 0 {
		log.Warn("no tweets found in archive")
		return tweets, nil
	}

	if err := uc.tweetRepo.Save(ctx, tweets); err != nil {
		log.Error("failed to save tweets to database", zap.Error(err))
		return nil, fmt.Errorf("save tweets: %w", err)
	}

	log.Info("LoadTweetsUseCase.Execute finished", zap.Int("saved_count", len(tweets)))
	return tweets, nil
}
