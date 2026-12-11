package slack

import (
	"testing"

	"github.com/navikt/ghep/internal/github"
)

func TestCreateOutsideCollaboratorAddedMessage(t *testing.T) {
	event := github.Event{
		Member:     github.User{Login: "external-user", Type: "User", URL: "https://github.com/external-user"},
		Sender:     github.User{Login: "Kyrremann", Type: "User", URL: "https://github.com/Kyrremann"},
		Repository: &github.Repository{Name: "some-repo", URL: "https://github.com/navikt/some-repo"},
	}

	message := CreateOutsideCollaboratorAddedMessage("#channel", event)
	want := "<https://github.com/Kyrremann|Kyrremann> added the outside collaborator <https://github.com/external-user|external-user> to <https://github.com/navikt/some-repo|some-repo>"
	if message.Text != want {
		t.Errorf("got %q, want %q", message.Text, want)
	}

	event.Sender = event.Member
	message = CreateOutsideCollaboratorAddedMessage("#channel", event)
	want = "<https://github.com/external-user|external-user> accepted an invitation to <https://github.com/navikt/some-repo|some-repo> as an outside collaborator"
	if message.Text != want {
		t.Errorf("got %q, want %q", message.Text, want)
	}
}
