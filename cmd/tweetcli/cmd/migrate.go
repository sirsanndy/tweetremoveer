package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"tweet-archive/internal/infra/database"
	"tweet-archive/internal/infra/logger"
)

var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Apply database schema migrations",
	RunE: func(cmd *cobra.Command, args []string) error {
		traceID := logger.NewTraceID()
		ctx := logger.WithTraceID(cmd.Context(), traceID)
		log := logger.WithTrace(ctx, globalLog)

		log.Info("migrate command started")

		if globalCfg.DatabaseDSN == "" {
			return fmt.Errorf("DB_DSN environment variable is required")
		}

		db, err := database.New(globalCfg.DatabaseDSN)
		if err != nil {
			return fmt.Errorf("connect to postgres: %w", err)
		}
		defer db.Close()

		log.Info("running migrations")
		if err := database.RunMigrations(db); err != nil {
			log.Error("migration failed", zap.Error(err))
			return fmt.Errorf("run migrations: %w", err)
		}

		log.Info("migrate command finished")
		fmt.Println("✓ Database migrations applied.")
		return nil
	},
}
