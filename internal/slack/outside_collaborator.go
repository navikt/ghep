package slack

import (
	"fmt"

	"github.com/navikt/ghep/internal/github"
)

func CreateOutsideCollaboratorAddedMessage(channel string, event github.Event) *Message {
	repository := event.Repository.ToSlack()

	var text string
	if event.Sender.Login == event.Member.Login {
		text = fmt.Sprintf("%s accepted an invitation to %s as an outside collaborator", event.Member.ToSlack(), repository)
	} else {
		text = fmt.Sprintf("%s added the outside collaborator %s to %s", event.Sender.ToSlack(), event.Member.ToSlack(), repository)
	}

	return &Message{
		Channel: channel,
		Text:    text,
	}
}
