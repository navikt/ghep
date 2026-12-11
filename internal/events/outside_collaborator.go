package events

import (
	"encoding/json"
	"log/slog"

	"github.com/navikt/ghep/internal/github"
	"github.com/navikt/ghep/internal/slack"
)

func (h *Handler) HandleOutsideCollaboratorAdded(log *slog.Logger, channel string, event github.Event) error {
	message := slack.CreateOutsideCollaboratorAddedMessage(channel, event)

	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}

	if _, err := h.slack.PostMessage(payload); err != nil {
		log.Error("Posting outside collaborator added message", "error", err, "channel", channel)
		return err
	}

	return nil
}
