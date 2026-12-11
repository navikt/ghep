package api

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/navikt/ghep/internal/events"
	"github.com/navikt/ghep/internal/github"
	"github.com/navikt/ghep/internal/sql/gensql"
	"github.com/pashagolub/pgxmock/v6"
)

// Rendering runs against the embedded templates, so these tests catch
// template field typos that parsing alone does not.
func TestFrontendHandlersRender(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer mock.Close()

	apiClient := New(slog.Default(), gensql.New(mock), events.Handler{}, nil, "test-secret", false, github.OrgConfig{})

	t.Run("index", func(t *testing.T) {
		mock.ExpectQuery("SELECT slug FROM teams").
			WillReturnRows(pgxmock.NewRows([]string{"slug"}).AddRow("the-g-team"))
		mock.ExpectQuery("FROM team_repositories").
			WithArgs("the-g-team").
			WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).AddRow(1, "ghep"))

		recorder := httptest.NewRecorder()
		apiClient.frontendGetHandler(recorder, httptest.NewRequest(http.MethodGet, "/internal/", nil))

		if recorder.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", recorder.Code)
		}
	})

	t.Run("deliveries", func(t *testing.T) {
		mock.ExpectQuery("SELECT delivery_id, event_type").
			WithArgs("", "", "", "", int32(0), int32(deliveriesPageSize+1)).
			WillReturnRows(pgxmock.NewRows([]string{"delivery_id", "event_type", "action", "repository", "sender", "received_at"}).
				AddRow("uuid-1", "push", "opened", "ghep", "kyrre", time.Now()))
		mock.ExpectQuery("DISTINCT event_type").
			WillReturnRows(pgxmock.NewRows([]string{"event_type"}).AddRow("push"))

		recorder := httptest.NewRecorder()
		apiClient.deliveriesGetHandler(recorder, httptest.NewRequest(http.MethodGet, "/internal/deliveries", nil))

		if recorder.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", recorder.Code)
		}
	})

	t.Run("delivery detail", func(t *testing.T) {
		payload := `{"ref":"refs/heads/main"}`

		mock.ExpectQuery("SELECT payload").
			WithArgs("uuid-1").
			WillReturnRows(pgxmock.NewRows([]string{"payload"}).AddRow(payload))

		req := httptest.NewRequest(http.MethodGet, "/internal/deliveries/uuid-1", nil)
		req.SetPathValue("id", "uuid-1")

		recorder := httptest.NewRecorder()
		apiClient.deliveryGetHandler(recorder, req)

		if recorder.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", recorder.Code)
		}

		if ct := recorder.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("expected Content-Type application/json, got %q", ct)
		}

		if recorder.Body.String() != payload {
			t.Errorf("expected body %q, got %q", payload, recorder.Body.String())
		}
	})

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("there were unfulfilled expectations: %s", err)
	}
}
