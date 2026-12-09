package events

import (
	"context"
	"log/slog"
	"testing"

	"github.com/navikt/ghep/internal/github"
)

func TestHandleSecurityAdvisoryEvent(t *testing.T) {
	handler := Handler{}
	log := slog.Default()
	team := github.Team{Name: github.TeamNameSecurityAdvisories}

	event := github.Event{
		Action: "published",
		SecurityAdvisory: &github.SecurityAdvisory{
			GHSAID:   "GHSA-wc4r-xq3c-5cf3",
			Severity: "high",
			Summary:  "A vulnerability",
		},
	}

	t.Run("published posts a message", func(t *testing.T) {
		message, err := handler.handleSecurityAdvisoryEvent(context.Background(), log, team, github.Source{Channel: "#test"}, event)
		if err != nil {
			t.Fatal(err)
		}
		if message == nil {
			t.Error("expected a message, got nil")
		}
	})

	t.Run("withdrawn posts a message", func(t *testing.T) {
		withdrawn := event
		withdrawn.Action = "withdrawn"

		message, err := handler.handleSecurityAdvisoryEvent(context.Background(), log, team, github.Source{Channel: "#test"}, withdrawn)
		if err != nil {
			t.Fatal(err)
		}
		if message == nil {
			t.Error("expected a message, got nil")
		}
	})

	t.Run("updated is dropped", func(t *testing.T) {
		updated := event
		updated.Action = "updated"

		message, err := handler.handleSecurityAdvisoryEvent(context.Background(), log, team, github.Source{Channel: "#test"}, updated)
		if err != nil {
			t.Fatal(err)
		}
		if message != nil {
			t.Errorf("expected no message, got %+v", message)
		}
	})

	t.Run("below severity filter is dropped", func(t *testing.T) {
		source := github.Source{
			Channel: "#test",
			Config: github.SourceConfig{
				Security: github.Security{SeverityFilter: "critical"},
			},
		}

		message, err := handler.handleSecurityAdvisoryEvent(context.Background(), log, team, source, event)
		if err != nil {
			t.Fatal(err)
		}
		if message != nil {
			t.Errorf("expected no message, got %+v", message)
		}
	})

	t.Run("matching severity filter posts a message", func(t *testing.T) {
		source := github.Source{
			Channel: "#test",
			Config: github.SourceConfig{
				Security: github.Security{SeverityFilter: "medium"},
			},
		}

		message, err := handler.handleSecurityAdvisoryEvent(context.Background(), log, team, source, event)
		if err != nil {
			t.Fatal(err)
		}
		if message == nil {
			t.Error("expected a message, got nil")
		}
	})
}
