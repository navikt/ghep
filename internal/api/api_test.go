package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/navikt/ghep/internal/events"
	"github.com/navikt/ghep/internal/github"
	"github.com/navikt/ghep/internal/mock"
	"github.com/navikt/ghep/internal/sql/gensql"
	"github.com/pashagolub/pgxmock/v6"
)

func TestIsAnExternalContributorEvent(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	mock.ExpectQuery("EXISTS").
		WithArgs("InternalUser").
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("EXISTS").
		WithArgs("ExternalUser").
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))

	db := gensql.New(mock)
	apiClient := New(slog.Default(), db, events.Handler{}, map[string]github.Team{}, "test-secret", false, github.OrgConfig{ExternalContributorsChannel: "externalChannel"})

	event := github.Event{
		Sender: github.User{
			Login: "InternalUser",
			Type:  "User",
		},
	}
	isExternal, err := apiClient.isAnExternalContributorEvent(context.Background(), event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if isExternal {
		t.Errorf("expected isExternal to be false, got true")
	}

	event.Sender.Login = "ExternalUser"
	isExternal, err = apiClient.isAnExternalContributorEvent(context.Background(), event)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !isExternal {
		t.Errorf("expected isExternal to be true, got false")
	}

	// we make sure that all expectations were met
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}

func TestMemberEvent(t *testing.T) {
	const (
		webhookSecret = "test-secret"
		channel       = "#external-contributors"
	)

	memberPayload := func(member string) []byte {
		return []byte(fmt.Sprintf(`{
  "action": "added",
  "member": %s,
  "repository": {"name": "some-repo", "full_name": "navikt/some-repo", "html_url": "https://github.com/navikt/some-repo"},
  "sender": {"login": "Kyrremann", "type": "User", "html_url": "https://github.com/Kyrremann"}
}`, member))
	}

	tests := []struct {
		name           string
		member         string
		channel        string
		userExists     bool
		expectsDBQuery bool
		wantMessages   int
	}{
		{
			name:           "outside collaborator posts to the channel",
			member:         `{"login": "external-user", "type": "User", "html_url": "https://github.com/external-user"}`,
			channel:        channel,
			userExists:     false,
			expectsDBQuery: true,
			wantMessages:   1,
		},
		{
			name:           "org member stays silent",
			member:         `{"login": "internal-user", "type": "User", "html_url": "https://github.com/internal-user"}`,
			channel:        channel,
			userExists:     true,
			expectsDBQuery: true,
			wantMessages:   0,
		},
		{
			name:         "no channel configured stays silent",
			member:       `{"login": "external-user", "type": "User"}`,
			channel:      "",
			wantMessages: 0,
		},
		{
			name:         "bot collaborator stays silent",
			member:       `{"login": "some-app[bot]", "type": "Bot"}`,
			channel:      channel,
			wantMessages: 0,
		},
		{
			name:         "null member stays silent",
			member:       `null`,
			channel:      channel,
			wantMessages: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockPool, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer mockPool.Close()

			if tt.expectsDBQuery {
				mockPool.ExpectQuery("EXISTS").
					WithArgs(pgxmock.AnyArg()).
					WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(tt.userExists))
			}

			db := gensql.New(mockPool)
			slackMock := &mock.Slack{}
			eventsHandler := events.NewHandler(db, slackMock, nil)
			apiClient := New(slog.Default(), db, eventsHandler, nil, webhookSecret, false, github.OrgConfig{ExternalContributorsChannel: tt.channel})

			body := memberPayload(tt.member)
			req := httptest.NewRequest("POST", "/events", bytes.NewReader(body))
			req.Header.Set("X-GitHub-Event", "member")

			mac := hmac.New(sha256.New, []byte(webhookSecret))
			mac.Write(body)
			req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))

			recorder := httptest.NewRecorder()
			apiClient.eventsPostHandler(recorder, req)

			if recorder.Code != 200 {
				t.Errorf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
			}

			if slackMock.Messages != tt.wantMessages {
				t.Errorf("expected %d messages, got %d", tt.wantMessages, slackMock.Messages)
			}

			if tt.wantMessages > 0 && slackMock.Channels[0] != tt.channel {
				t.Errorf("expected message to channel %s, got %s", tt.channel, slackMock.Channels[0])
			}

			if err := mockPool.ExpectationsWereMet(); err != nil {
				t.Errorf("there were unfulfilled expectations: %s", err)
			}
		})
	}
}
