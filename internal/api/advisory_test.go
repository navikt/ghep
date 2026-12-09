package api

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/navikt/ghep/internal/events"
	"github.com/navikt/ghep/internal/github"
	"github.com/navikt/ghep/internal/mock"
	"github.com/navikt/ghep/internal/sql/gensql"
	"github.com/pashagolub/pgxmock/v6"
)

func signedEventRequest(t *testing.T, payloadPath string) *http.Request {
	t.Helper()

	body, err := os.ReadFile(filepath.Join("../testdata/events", payloadPath))
	if err != nil {
		t.Fatal(err)
	}

	mac := hmac.New(sha256.New, []byte("test-secret"))
	mac.Write(body)

	req := httptest.NewRequest(http.MethodPost, "/events", bytes.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	return req
}

func advisoryTestClient(t *testing.T, pool pgxmock.PgxPoolIface, slackClient *mock.Slack, securityAdvisories *github.SecurityAdvisoriesConfig) Client {
	t.Helper()

	teamConfig := map[string]github.Team{
		"nada": {
			Name: "nada",
			Sources: []github.Source{
				{SourceType: "security", Channel: "#nada-security"},
			},
		},
	}

	handler := events.NewHandler(&mock.Database{}, slackClient, teamConfig)
	return New(slog.Default(), gensql.New(pool), handler, teamConfig, "test-secret", false, github.OrgConfig{SecurityAdvisories: securityAdvisories})
}

func TestGlobalSecurityAdvisoryRouting(t *testing.T) {
	securityAdvisories := &github.SecurityAdvisoriesConfig{Channel: "#org-security"}

	t.Run("published advisory goes to the org channel", func(t *testing.T) {
		pool, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		slackClient := &mock.Slack{}
		client := advisoryTestClient(t, pool, slackClient, securityAdvisories)

		recorder := httptest.NewRecorder()
		client.eventsPostHandler(recorder, signedEventRequest(t, "security-advisory-published-1.json"))

		if recorder.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", recorder.Code, recorder.Body)
		}
		if len(slackClient.Channels) != 1 || slackClient.Channels[0] != "#org-security" {
			t.Errorf("expected one message to #org-security, got %v", slackClient.Channels)
		}
	})

	t.Run("updated advisory is dropped", func(t *testing.T) {
		pool, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		slackClient := &mock.Slack{}
		client := advisoryTestClient(t, pool, slackClient, securityAdvisories)

		recorder := httptest.NewRecorder()
		client.eventsPostHandler(recorder, signedEventRequest(t, "security-advisory-updated-1.json"))

		if recorder.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", recorder.Code, recorder.Body)
		}
		if slackClient.Messages != 0 {
			t.Errorf("expected no messages, got %d", slackClient.Messages)
		}
	})

	t.Run("advisory is dropped when no org channel is configured", func(t *testing.T) {
		pool, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		slackClient := &mock.Slack{}
		client := advisoryTestClient(t, pool, slackClient, nil)

		recorder := httptest.NewRecorder()
		client.eventsPostHandler(recorder, signedEventRequest(t, "security-advisory-published-1.json"))

		if recorder.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", recorder.Code, recorder.Body)
		}
		if slackClient.Messages != 0 {
			t.Errorf("expected no messages, got %d", slackClient.Messages)
		}
	})
}

func TestRepositoryAdvisoryRouting(t *testing.T) {
	securityAdvisories := &github.SecurityAdvisoriesConfig{Channel: "#org-security"}

	t.Run("advisory goes to the owning team", func(t *testing.T) {
		pool, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		pool.ExpectQuery("SELECT t.slug").
			WithArgs("ghep").
			WillReturnRows(pgxmock.NewRows([]string{"slug"}).AddRow("nada"))

		slackClient := &mock.Slack{}
		client := advisoryTestClient(t, pool, slackClient, securityAdvisories)

		recorder := httptest.NewRecorder()
		client.eventsPostHandler(recorder, signedEventRequest(t, "repository-advisory-published-1.json"))

		if recorder.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", recorder.Code, recorder.Body)
		}
		if len(slackClient.Channels) != 1 || slackClient.Channels[0] != "#nada-security" {
			t.Errorf("expected one message to #nada-security, got %v", slackClient.Channels)
		}

		if err := pool.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %s", err)
		}
	})

	t.Run("advisory for an unowned repo falls back to the org channel", func(t *testing.T) {
		pool, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		pool.ExpectQuery("SELECT t.slug").
			WithArgs("ghep").
			WillReturnRows(pgxmock.NewRows([]string{"slug"}))

		slackClient := &mock.Slack{}
		client := advisoryTestClient(t, pool, slackClient, securityAdvisories)

		recorder := httptest.NewRecorder()
		client.eventsPostHandler(recorder, signedEventRequest(t, "repository-advisory-published-1.json"))

		if recorder.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", recorder.Code, recorder.Body)
		}
		if len(slackClient.Channels) != 1 || slackClient.Channels[0] != "#org-security" {
			t.Errorf("expected one message to #org-security, got %v", slackClient.Channels)
		}

		if err := pool.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %s", err)
		}
	})

	t.Run("reported advisory for an unowned repo falls back to the org channel", func(t *testing.T) {
		pool, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		pool.ExpectQuery("SELECT t.slug").
			WithArgs("ghep").
			WillReturnRows(pgxmock.NewRows([]string{"slug"}))

		slackClient := &mock.Slack{}
		client := advisoryTestClient(t, pool, slackClient, securityAdvisories)

		recorder := httptest.NewRecorder()
		client.eventsPostHandler(recorder, signedEventRequest(t, "repository-advisory-reported-1.json"))

		if recorder.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", recorder.Code, recorder.Body)
		}
		if len(slackClient.Channels) != 1 || slackClient.Channels[0] != "#org-security" {
			t.Errorf("expected one message to #org-security, got %v", slackClient.Channels)
		}

		if err := pool.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %s", err)
		}
	})

	t.Run("advisory for an unowned repo is dropped without an org channel", func(t *testing.T) {
		pool, err := pgxmock.NewPool()
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		pool.ExpectQuery("SELECT t.slug").
			WithArgs("ghep").
			WillReturnRows(pgxmock.NewRows([]string{"slug"}))

		slackClient := &mock.Slack{}
		client := advisoryTestClient(t, pool, slackClient, nil)

		recorder := httptest.NewRecorder()
		client.eventsPostHandler(recorder, signedEventRequest(t, "repository-advisory-published-1.json"))

		if recorder.Code != http.StatusOK {
			t.Errorf("expected 200, got %d: %s", recorder.Code, recorder.Body)
		}
		if slackClient.Messages != 0 {
			t.Errorf("expected no messages, got %d", slackClient.Messages)
		}

		if err := pool.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %s", err)
		}
	})
}
