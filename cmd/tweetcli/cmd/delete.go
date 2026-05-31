package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"tweet-archive/internal/adapter/broker"
	"tweet-archive/internal/adapter/repository"
	twitteradapter "tweet-archive/internal/adapter/twitter"
	vaultadapter "tweet-archive/internal/adapter/vault"
	"tweet-archive/internal/infra/database"
	"tweet-archive/internal/infra/logger"
	deletionuc "tweet-archive/internal/usecase/deletion"
	queryuc "tweet-archive/internal/usecase/query"
)

var (
	deleteTweetIDs []string
	deleteYear     int
	deleteDate     string
	deleteText     string
	deleteQuery    string
)

var deleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete tweet(s) via Twitter API using an event-driven workflow",
	Long: `Delete one or more tweets via the Twitter API.

Provide at least one filter to select tweets:
  --id   <tweet_id>    Explicit tweet ID (repeatable: --id 111 --id 222)
  --year <yyyy>        Delete all tweets from this year
  --date <yyyymmdd>    Delete all tweets from this date (e.g. 20221215)
  -t,--text <string>   Delete tweets matching this text substring

Deletion workflow per tweet:
  1. Tweet retrieved from database
  2. Delete event published → tweet:delete channel
  3. Twitter API DELETE /2/tweets/{id} called
  4. On success → update event published → tweet:update channel
  5. deleted_flag set to true in database
  6. On failure → error recorded in audit_logs table

Requires:
  DB_DSN, VAULT_TOKEN, VAULT_ADDR, VALKEY_ADDR

Examples:
  tweetcli delete --id 1612345678901234001
  tweetcli delete --id 111 --id 222
  tweetcli delete --year 2022
  tweetcli delete --date 20221215
  tweetcli delete -t "test tweet"`,
	RunE: func(cmd *cobra.Command, args []string) error {
		traceID := logger.NewTraceID()
		ctx := logger.WithTraceID(cmd.Context(), traceID)
		log := logger.WithTrace(ctx, globalLog)

		hasFilter := deleteYear != 0 || deleteDate != "" || deleteText != "" || deleteQuery != ""
		hasIDs := len(deleteTweetIDs) > 0

		if !hasFilter && !hasIDs {
			return fmt.Errorf("provide at least one of: --id, --year, --date, --text (-t), --query (-q)")
		}

		log.Info("delete command started",
			zap.Strings("explicit_ids", deleteTweetIDs),
			zap.Int("year_filter", deleteYear),
			zap.String("date_filter", deleteDate),
			zap.String("text_filter", deleteText),
			zap.String("query_filter", deleteQuery),
		)

		if globalCfg.DatabaseDSN == "" {
			return fmt.Errorf("DB_DSN environment variable is required")
		}
		if globalCfg.VaultToken == "" {
			return fmt.Errorf("VAULT_TOKEN environment variable is required")
		}

		db, err := database.New(globalCfg.DatabaseDSN)
		if err != nil {
			return fmt.Errorf("connect to postgres: %w", err)
		}
		defer db.Close()

		tweetRepo := repository.NewTweetRepo(db)
		auditRepo := repository.NewAuditRepo(db)

		var finalTweetIDs []string

		if hasFilter {
			qUC := queryuc.NewQueryTweetsUseCase(tweetRepo, log)

			var filterErr error
			var filteredIDs []string

			switch {
			case deleteYear != 0:
				log.Info("querying tweets by year filter", zap.Int("year", deleteYear))
				tweets, err := qUC.ByYearRange(ctx, deleteYear, deleteYear)
				filterErr = err
				for _, t := range tweets {
					filteredIDs = append(filteredIDs, t.TweetID)
				}

			case deleteDate != "":
				isoDate, err := parseYYYYMMDD(deleteDate)
				if err != nil {
					return err
				}
				log.Info("querying tweets by date filter", zap.String("date", isoDate))
				tweets, err := qUC.ByDate(ctx, isoDate)
				filterErr = err
				for _, t := range tweets {
					filteredIDs = append(filteredIDs, t.TweetID)
				}

			case deleteText != "":
				log.Info("querying tweets by text filter", zap.String("text", deleteText))
				tweets, err := qUC.ByText(ctx, deleteText)
				filterErr = err
				for _, t := range tweets {
					filteredIDs = append(filteredIDs, t.TweetID)
				}

			case deleteQuery != "":
				log.Info("querying tweets by query filter", zap.String("query", deleteQuery))
				tweets, err := qUC.ByText(ctx, deleteQuery)
				filterErr = err
				for _, t := range tweets {
					filteredIDs = append(filteredIDs, t.TweetID)
				}
			}

			if filterErr != nil {
				log.Error("filter query failed", zap.Error(filterErr))
				return fmt.Errorf("query tweets by filter: %w", filterErr)
			}

			log.Info("filter query returned tweets", zap.Int("count", len(filteredIDs)))
			if len(filteredIDs) > 0 {
				fmt.Printf("Filter matched %d tweet(s):\n", len(filteredIDs))
				for _, id := range filteredIDs {
					fmt.Printf("  → %s\n", id)
				}
				fmt.Println()
			}
			finalTweetIDs = append(finalTweetIDs, filteredIDs...)
		}

		finalTweetIDs = uniqueStrings(append(finalTweetIDs, deleteTweetIDs...))

		if len(finalTweetIDs) == 0 {
			fmt.Println("No eligible tweets found. Nothing to delete.")
			return nil
		}

		log.Info("loading Twitter credentials from Vault",
			zap.String("vault_addr", globalCfg.VaultAddr),
			zap.String("vault_path", globalCfg.VaultSecretPath),
		)
		vaultLoader, err := vaultadapter.NewLoader(
			globalCfg.VaultAddr,
			globalCfg.VaultToken,
			globalCfg.VaultSecretPath,
		)
		if err != nil {
			return fmt.Errorf("create vault loader: %w", err)
		}
		creds, err := vaultLoader.LoadCredentials(ctx)
		if err != nil {
			return fmt.Errorf("load twitter credentials from vault: %w", err)
		}
		log.Info("Twitter credentials loaded from Vault")

		twitterClient := twitteradapter.NewClient(creds, log)

		valkeyBroker, err := broker.NewValkeyBroker(globalCfg.ValkeyAddr, log)
		if err != nil {
			return fmt.Errorf("connect to valkey at %q: %w", globalCfg.ValkeyAddr, err)
		}
		defer valkeyBroker.Close()

		deleteUC := deletionuc.NewDeleteTweetsUseCase(
			tweetRepo, auditRepo, valkeyBroker, twitterClient, log,
		)

		fmt.Printf("Starting deletion workflow for %d tweet(s)...\n\n", len(finalTweetIDs))

		var results []deletionuc.DeletionResult
		for _, id := range finalTweetIDs {
			log.Info("initiating deletion for tweet", zap.String("tweet_id", id))
			res, err := deleteUC.Execute(ctx, []string{id})
			if err != nil {
				log.Error("deletion workflow failed for tweet", zap.String("tweet_id", id), zap.Error(err))
				results = append(results, deletionuc.DeletionResult{
					TweetID: id,
					Err:     err,
				})
				continue
			}
			results = append(results, res...)
		}

		fmt.Println("─────────────────────────────────────────────")
		fmt.Println("  Deletion Results")
		fmt.Println("─────────────────────────────────────────────")

		successCount := 0
		for _, r := range results {
			if r.Err != nil {
				fmt.Printf("  ✗  Tweet ID: %s\n     Error:    %s\n\n", r.TweetID, r.Err.Error())
			} else {
				fmt.Printf("  ✓  Tweet ID: %s\n     Status:   deleted\n\n", r.TweetID)
				successCount++
			}
		}

		fmt.Println("─────────────────────────────────────────────")
		fmt.Printf("  Total: %d deleted, %d failed  (trace: %s)\n",
			successCount, len(results)-successCount, traceID,
		)
		fmt.Println("─────────────────────────────────────────────")

		log.Info("delete command finished",
			zap.Int("success", successCount),
			zap.Int("failed", len(results)-successCount),
			zap.Strings("tweet_ids", strings.Split(strings.Join(finalTweetIDs, ","), ",")),
		)
		return nil
	},
}

func init() {
	deleteCmd.Flags().StringArrayVar(&deleteTweetIDs, "id", nil, "Tweet ID to delete (repeatable)")
	deleteCmd.Flags().IntVar(&deleteYear, "year", 0, "Delete tweets from this year (e.g. 2022)")
	deleteCmd.Flags().StringVar(&deleteDate, "date", "", "Delete tweets from this date (yyyymmdd, e.g. 20221215)")
	deleteCmd.Flags().StringVarP(&deleteText, "text", "t", "", "Delete tweets matching text substring")
	deleteCmd.Flags().StringVarP(&deleteQuery, "query", "q", "", "Retrieve tweets by this text query from DB for deletion")
}
