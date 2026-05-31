package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"tweet-archive/internal/adapter/repository"
	"tweet-archive/internal/entity"
	"tweet-archive/internal/infra/database"
	"tweet-archive/internal/infra/logger"
	queryuc "tweet-archive/internal/usecase/query"
)

var (
	queryDate       string
	queryText       string
	queryYear       int
	queryOutputFile string
	queryJSONStdout bool
)

var queryCmd = &cobra.Command{
	Use:   "query",
	Short: "Search non-deleted tweets in the database",
	Long: `Filter tweets by date, year, or text. Only non-deleted tweets are returned.
Provide exactly one of: --date, --year, or --text (-t).

Flags:
  --date yyyymmdd     Exact date (e.g. 20231215)
  --year yyyy         Calendar year  (e.g. 2022)
  -t, --text string   Text substring (case-insensitive)
  -o, --output file   Save results to a JSON file
  --json              Print results as JSON to stdout

Requires: DB_DSN

Examples:
  tweetcli query --date 20230608
  tweetcli query --year 2022
  tweetcli query -t "golang" --json
  tweetcli query -t "hello" -o results.json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		traceID := logger.NewTraceID()
		ctx := logger.WithTraceID(cmd.Context(), traceID)
		log := logger.WithTrace(ctx, globalLog)

		log.Info("query command started")

		if globalCfg.DatabaseDSN == "" {
			return fmt.Errorf("DB_DSN environment variable is required")
		}

		modes := 0
		if queryDate != "" {
			modes++
		}
		if queryYear != 0 {
			modes++
		}
		if queryText != "" {
			modes++
		}
		if modes != 1 {
			return fmt.Errorf("provide exactly one of: --date yyyymmdd, --year yyyy, or --text (-t)")
		}

		db, err := database.New(globalCfg.DatabaseDSN)
		if err != nil {
			return fmt.Errorf("connect to postgres: %w", err)
		}
		defer db.Close()

		tweetRepo := repository.NewTweetRepo(db)
		uc := queryuc.NewQueryTweetsUseCase(tweetRepo, log)

		var tweets []*entity.Tweet

		switch {
		case queryDate != "":
			isoDate, err := parseYYYYMMDD(queryDate)
			if err != nil {
				return err
			}
			tweets, err = uc.ByDate(ctx, isoDate)
			if err != nil {
				return fmt.Errorf("query by date: %w", err)
			}

		case queryYear != 0:
			tweets, err = uc.ByYearRange(ctx, queryYear, queryYear)
			if err != nil {
				return fmt.Errorf("query by year: %w", err)
			}

		case queryText != "":
			tweets, err = uc.ByText(ctx, queryText)
			if err != nil {
				return fmt.Errorf("query by text: %w", err)
			}
		}

		log.Info("query command finished", zap.Int("result_count", len(tweets)))

		if queryOutputFile != "" {
			data, err := json.MarshalIndent(tweets, "", "  ")
			if err != nil {
				return fmt.Errorf("marshal results: %w", err)
			}
			if err := os.WriteFile(queryOutputFile, data, 0644); err != nil {
				return fmt.Errorf("write output file %q: %w", queryOutputFile, err)
			}
			fmt.Printf("✓ %d tweet(s) saved to %s\n", len(tweets), queryOutputFile)
			return nil
		}

		printQueryResults(tweets, queryJSONStdout)
		return nil
	},
}

func printQueryResults(tweets []*entity.Tweet, asJSON bool) {
	if len(tweets) == 0 {
		fmt.Println("No tweets found.")
		return
	}
	if asJSON {
		data, _ := json.MarshalIndent(tweets, "", "  ")
		fmt.Println(string(data))
		return
	}
	fmt.Printf("Found %d tweet(s):\n\n", len(tweets))
	for i, t := range tweets {
		fmt.Printf("[%d] ID:   %s\n", i+1, t.TweetID)
		fmt.Printf("    Date: %s\n", t.CreateDate.Format("2006-01-02 15:04:05 UTC"))
		fmt.Printf("    Lang: %s   ♥ %s   🔁 %s\n",
			t.Lang,
			strconv.Itoa(t.FavoriteCount),
			strconv.Itoa(t.RetweetCount),
		)
		fmt.Printf("    Text: %s\n\n", truncateText(t.TweetText, 120))
	}
}

func init() {
	queryCmd.Flags().StringVar(&queryDate, "date", "", "Filter by exact date (yyyymmdd, e.g. 20221215)")
	queryCmd.Flags().IntVar(&queryYear, "year", 0, "Filter by calendar year (e.g. 2022)")
	queryCmd.Flags().StringVarP(&queryText, "text", "t", "", "Filter by text substring (case-insensitive)")
	queryCmd.Flags().StringVarP(&queryOutputFile, "output", "o", "", "Save results to a JSON file")
	queryCmd.Flags().BoolVar(&queryJSONStdout, "json", false, "Print results as JSON to stdout")
}
