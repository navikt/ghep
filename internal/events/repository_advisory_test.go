package events

import (
	"context"
	"log/slog"
	"testing"

	"github.com/navikt/ghep/internal/github"
)

func TestHandleRepositoryAdvisoryEvent(t *testing.T) {
	handler := Handler{}
	log := slog.Default()
	team := github.Team{Name: "nada"}

	event := github.Event{
		Action: "published",
		RepositoryAdvisory: &github.RepositoryAdvisory{
			GHSAID:   "GHSA-jj4w-8q4h-x4vf",
			Severity: "high",
			Summary:  "A vulnerability",
		},
		Repository: &github.Repository{
			Name:     "ghep",
			FullName: "navikt/ghep",
			URL:      "https://github.com/navikt/ghep",
		},
	}

	t.Run("published posts a message", func(t *testing.T) {
		message, err := handler.handleRepositoryAdvisoryEvent(context.Background(), log, team, github.Source{Channel: "#test"}, event)
		if err != nil {
			t.Fatal(err)
		}
		if message == nil {
			t.Error("expected a message, got nil")
		}
	})

	t.Run("reported posts a message", func(t *testing.T) {
		reported := event
		reported.Action = "reported"

		message, err := handler.handleRepositoryAdvisoryEvent(context.Background(), log, team, github.Source{Channel: "#test"}, reported)
		if err != nil {
			t.Fatal(err)
		}
		if message == nil {
			t.Error("expected a message, got nil")
		}
	})

	t.Run("advisory without severity passes a high filter", func(t *testing.T) {
		noSeverity := event
		noSeverity.RepositoryAdvisory = &github.RepositoryAdvisory{
			GHSAID:  "GHSA-m2qf-f5cx-vv6m",
			Summary: "A vulnerability with no severity set",
		}

		source := github.Source{
			Channel: "#test",
			Config: github.SourceConfig{
				Security: github.Security{SeverityFilter: "high"},
			},
		}

		message, err := handler.handleRepositoryAdvisoryEvent(context.Background(), log, team, source, noSeverity)
		if err != nil {
			t.Fatal(err)
		}
		if message == nil {
			t.Error("expected a message, got nil")
		}
	})

	t.Run("below severity filter is dropped", func(t *testing.T) {
		source := github.Source{
			Channel: "#test",
			Config: github.SourceConfig{
				Security: github.Security{SeverityFilter: "critical"},
			},
		}

		message, err := handler.handleRepositoryAdvisoryEvent(context.Background(), log, team, source, event)
		if err != nil {
			t.Fatal(err)
		}
		if message != nil {
			t.Errorf("expected no message, got %+v", message)
		}
	})
}
