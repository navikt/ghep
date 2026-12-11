package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/navikt/ghep/internal/events"
	"github.com/navikt/ghep/internal/github"
	"github.com/navikt/ghep/internal/sql/gensql"
	"github.com/pashagolub/pgxmock/v6"
)

func signedRequest(t *testing.T, secret, deliveryID, eventType, body string) *http.Request {
	t.Helper()

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))

	req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
	req.Header.Set("X-GitHub-Delivery", deliveryID)
	req.Header.Set("X-GitHub-Event", eventType)
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))

	return req
}

func TestEventsPostHandlerStoresDelivery(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	secret := "test-secret"
	body := `{"ref":"refs/heads/main","after":"abc123","repository":{"name":"some-repo"},"sender":{"login":"kyrre"}}`

	mock.ExpectExec("INSERT INTO deliveries").
		WithArgs("delivery-123", "push", pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec("UPDATE deliveries").
		WithArgs("delivery-123",
			pgtype.Text{String: "", Valid: true},
			pgtype.Text{String: "some-repo", Valid: true},
			pgtype.Text{String: "kyrre", Valid: true}).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectQuery("team_repositories").
		WithArgs("some-repo").
		WillReturnRows(pgxmock.NewRows([]string{"slug"}))

	db := gensql.New(mock)
	apiClient := New(slog.Default(), db, events.Handler{}, map[string]github.Team{}, secret, false, github.OrgConfig{})

	recorder := httptest.NewRecorder()
	apiClient.eventsPostHandler(recorder, signedRequest(t, secret, "delivery-123", "push", body))

	if recorder.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}

func TestEventsPostHandlerRejectsInvalidSignature(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	db := gensql.New(mock)
	apiClient := New(slog.Default(), db, events.Handler{}, map[string]github.Team{}, "test-secret", false, github.OrgConfig{})

	req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(`{}`))
	req.Header.Set("X-GitHub-Delivery", "delivery-123")
	req.Header.Set("X-GitHub-Event", "push")
	req.Header.Set("X-Hub-Signature-256", "sha256=deadbeef")

	recorder := httptest.NewRecorder()
	apiClient.eventsPostHandler(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", recorder.Code)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}
