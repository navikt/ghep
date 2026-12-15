package slack

import (
	"fmt"

	"github.com/navikt/ghep/internal/github"
)

func CreateRepositoryAdvisoryMessage(channel string, event github.Event) *Message {
	advisoryURL := event.RepositoryAdvisory.URL
	if advisoryURL == "" {
		advisoryURL = fmt.Sprintf("%s/security/advisories/%s", event.Repository.URL, event.RepositoryAdvisory.GHSAID)
	}

	if event.Action == "reported" {
		return &Message{
			Channel: channel,
			Text:    fmt.Sprintf("A <%s|private vulnerability report> was just submitted for %s.", advisoryURL, event.Repository.ToSlack()),
		}
	}

	text := fmt.Sprintf("A <%s|security advisory> was just %s for %s.", advisoryURL, event.Action, event.Repository.ToSlack())

	attachments := []Attachment{
		{
			Text:       fmt.Sprintf("*%s*\n%s", event.RepositoryAdvisory.Summary, event.RepositoryAdvisory.Description),
			Color:      getColorBySeverity(event.RepositoryAdvisory.SeverityType()),
			FooterIcon: neutralGithubIcon,
			Footer:     event.Repository.ToSlack(),
		},
	}

	return &Message{
		Channel:     channel,
		Text:        text,
		Attachments: attachments,
	}
}
