package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"tweet-archive/internal/adapter/archive"
	"tweet-archive/internal/adapter/repository"
	"tweet-archive/internal/infra/database"
	"tweet-archive/internal/infra/logger"
	loaderuc "tweet-archive/internal/usecase/loader"
)

var (
	loadInputFile  string
	loadOutputFile string
)

var loadCmd = &cobra.Command{
	Use:   "load",
	Short: "Load tweets from a Twitter/X archive file",
	Long: `Parse and import tweets from a Twitter/X data export into PostgreSQL.

Supported formats:
  - Twitter ZIP export  (contains data/tweet.js)
  - Extracted tweet.js  (window.YTD JavaScript prefix stripped automatically)
  - Plain tweets.json   (JSON array)

Duplicate tweets (by tweet_id) are silently skipped.

Flags:
  -i, --input <file>   Archive file to load (required)
  -o, --output <file>  Save parsed tweets to a JSON file (optional)

Requires: DB_DSN

Examples:
  tweetcli load -i ./twitter-2024-01-01-archive.zip
  tweetcli load -i ./data/tweet.js -o parsed.json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		traceID := logger.NewTraceID()
		ctx := logger.WithTraceID(cmd.Context(), traceID)
		log := logger.WithTrace(ctx, globalLog)

		log.Info("load command started",
			zap.String("input_file", loadInputFile),
			zap.String("output_file", loadOutputFile),
		)

		if loadInputFile == "" {
			return fmt.Errorf("--input (-i) is required")
		}
		if globalCfg.DatabaseDSN == "" {
			return fmt.Errorf("DB_DSN environment variable is required")
		}

		db, err := database.New(globalCfg.DatabaseDSN)
		if err != nil {
			return fmt.Errorf("connect to postgres: %w", err)
		}
		defer db.Close()

		tweetRepo := repository.NewTweetRepo(db)
		archiveLoader := archive.NewJSONLoader()
		uc := loaderuc.NewLoadTweetsUseCase(archiveLoader, tweetRepo, log)

		tweets, err := uc.Execute(ctx, loadInputFile)
		if err != nil {
			log.Error("load command failed", zap.Error(err))
			return fmt.Errorf("load tweets: %w", err)
		}

		if loadOutputFile != "" {
			data, err := json.MarshalIndent(tweets, "", "  ")
			if err != nil {
				return fmt.Errorf("marshal tweets to JSON: %w", err)
			}
			if err := os.WriteFile(loadOutputFile, data, 0644); err != nil {
				return fmt.Errorf("write output file %q: %w", loadOutputFile, err)
			}
			log.Info("tweets saved to output file",
				zap.String("output_file", loadOutputFile),
				zap.Int("count", len(tweets)),
			)
			fmt.Printf("✓ Saved %d tweets to %s\n", len(tweets), loadOutputFile)
		}

		log.Info("load command finished", zap.Int("count", len(tweets)))
		fmt.Printf("✓ Loaded %d tweets from %s into database.\n", len(tweets), loadInputFile)
		return nil
	},
}

func init() {
	loadCmd.Flags().StringVarP(&loadInputFile, "input", "i", "", "Archive file (ZIP, tweet.js, or tweets.json)")
	loadCmd.Flags().StringVarP(&loadOutputFile, "output", "o", "", "Save parsed tweets to this JSON file")
}
