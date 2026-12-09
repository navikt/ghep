package events

import (
	"context"
	"log/slog"
	"slices"

	"github.com/navikt/ghep/internal/github"
	"github.com/navikt/ghep/internal/slack"
)

func (h *Handler) handleRepositoryAdvisoryEvent(_ context.Context, log *slog.Logger, team github.Team, source github.Source, event github.Event) (*slack.Message, error) {
	if !slices.Contains([]string{"published", "reported"}, event.Action) {
		return nil, nil
	}

	if event.RepositoryAdvisory.SeverityType() < source.Config.Security.SeverityType() {
		return nil, nil
	}

	log.Info("Received repository advisory", "ghsa", event.RepositoryAdvisory.GHSAID, "action", event.Action, "severity", event.RepositoryAdvisory.Severity)
	return slack.CreateRepositoryAdvisoryMessage(source.Channel, event), nil
}
