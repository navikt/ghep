package ghep

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/navikt/ghep/internal/api"
	"github.com/navikt/ghep/internal/events"
	"github.com/navikt/ghep/internal/github"
	"github.com/navikt/ghep/internal/slack"
	"github.com/navikt/ghep/internal/sql/gensql"
)

func Run(ctx context.Context, log *slog.Logger, db *gensql.Queries, teamConfig map[string]github.Team, githubClient github.Client, slackAPI slack.Client, subscribeToOrg bool, securityAdvisories *github.SecurityAdvisoriesConfig) error {
	log.Info("Starting Ghep", "org", os.Getenv("GITHUB_ORG"))

	webhookSecret := os.Getenv("GITHUB_WEBHOOK_SECRET")
	if webhookSecret == "" {
		return fmt.Errorf("GITHUB_WEBHOOK_SECRET is required")
	}

	teams := make([]string, 0, len(teamConfig))
	for name := range teamConfig {
		teams = append(teams, name)
	}

	log.Info("Teams using Ghep", "teams", strings.Join(teams, ", "))

	log.Info("Ensuring Slack channels")
	if err := slackAPI.EnsureChannels(teamConfig); err != nil {
		return fmt.Errorf("ensuring Slack channels: %w", err)
	}

	log.Info("Creating event handler")
	eventHandler := events.NewHandler(db, slackAPI, teamConfig)

	apiClient := api.New(
		log.With("client", "api"),
		db,
		eventHandler,
		teamConfig,
		webhookSecret,
		os.Getenv("EXTERNAL_CONTRIBUTORS_CHANNEL"),
		subscribeToOrg,
		securityAdvisories,
	)

	addr := os.Getenv("SERVER_ADDR")
	if addr == "" {
		addr = "0.0.0.0:8080"
	}

	log.Info("Starting API server")
	if err := apiClient.Run(os.Getenv("API_BASE_PATH"), addr); err != nil {
		return fmt.Errorf("starting API server: %w", err)
	}

	return nil
}
