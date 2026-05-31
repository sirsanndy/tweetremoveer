package cmd

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"tweet-archive/internal/infra/config"
	"tweet-archive/internal/infra/logger"
)

var (
	globalCfg *config.Config
	globalLog *zap.Logger
)

var rootCmd = &cobra.Command{
	Use:   "tweetcli",
	Short: "Tweet Archive Manager — load, query, and delete Twitter/X tweets",
	Long: `tweetcli manages a Twitter/X tweet archive stored in PostgreSQL.

Commands:
  migrate  Apply database schema migrations
  load     Import tweets from a Twitter/X archive (-i archive.zip)
  query    Search tweets (--year, --date yyyymmdd, -t text, -o file)
  delete   Delete tweets via Twitter API (--id, --year, --date, -t)

Environment variables:
  DB_DSN              PostgreSQL DSN
  VALKEY_ADDR         Valkey address   (default: localhost:6379)
  VAULT_ADDR          Vault URL        (default: http://127.0.0.1:8200)
  VAULT_TOKEN         Vault token
  VAULT_SECRET_PATH   KV v2 path      (default: secret/twitter)
  LOG_LEVEL           debug|info|warn|error  (default: info)
  LOG_DIR             Log directory    (default: logs)
  LOG_PREFIX          Log filename prefix (default: tweetcli)`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		globalCfg = config.Load()
		log, err := logger.New(globalCfg.LogLevel, globalCfg.LogDir, globalCfg.LogPrefix)
		if err != nil {
			return fmt.Errorf("init logger: %w", err)
		}
		globalLog = log
		return nil
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(migrateCmd, loadCmd, queryCmd, deleteCmd)
}

func parseYYYYMMDD(yyyymmdd string) (string, error) {
	t, err := time.Parse("20060102", yyyymmdd)
	if err != nil {
		return "", fmt.Errorf("invalid date %q: expected yyyymmdd (e.g. 20221215)", yyyymmdd)
	}
	return t.Format("2006-01-02"), nil
}

func uniqueStrings(ss []string) []string {
	seen := make(map[string]struct{}, len(ss))
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}

func truncateText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.TrimSpace(s[:n]) + "…"
}
