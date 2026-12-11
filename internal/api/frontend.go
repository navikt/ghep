package api

import (
	"embed"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/navikt/ghep/internal/sql/gensql"
)

//go:embed templates/*.html
var templatesFS embed.FS

var pageTemplates = template.Must(template.ParseFS(templatesFS, "templates/*.html"))

func (c *Client) frontendGetHandler(w http.ResponseWriter, r *http.Request) {
	type Team struct {
		Name         string
		Repositories []string
	}

	teamNames, err := c.db.ListTeams(r.Context())
	if err != nil {
		c.log.Error("Listing teams from database", "error", err)
		http.Error(w, fmt.Sprintf("error listing teams from database: %s", err.Error()), http.StatusInternalServerError)
		return
	}

	teams := make([]Team, len(teamNames))
	for i, teamName := range teamNames {
		repositories, err := c.db.ListTeamRepositories(r.Context(), teamName)
		if err != nil {
			c.log.Error("Listing repositories from database", "team", teamName, "error", err)
			http.Error(w, fmt.Sprintf("error listing teams from database: %s", err.Error()), http.StatusInternalServerError)
			return
		}

		repos := make([]string, len(repositories))
		for j, repository := range repositories {
			repos[j] = repository.Name
		}

		teams[i] = Team{
			Name:         teamName,
			Repositories: repos,
		}
	}

	if err := pageTemplates.ExecuteTemplate(w, "index.html", teams); err != nil {
		c.log.Error("Creating site from template", "error", err)
	}
}

const deliveriesPageSize = 100

var osloLoc = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Oslo")
	if err != nil {
		return time.UTC
	}
	return loc
}()

type deliveryFilter struct {
	EventType  string
	Action     string
	Repository string
	Sender     string
}

func (f deliveryFilter) query(offset int) string {
	v := url.Values{}
	if f.EventType != "" {
		v.Set("event_type", f.EventType)
	}
	if f.Action != "" {
		v.Set("action", f.Action)
	}
	if f.Repository != "" {
		v.Set("repository", f.Repository)
	}
	if f.Sender != "" {
		v.Set("sender", f.Sender)
	}
	if offset > 0 {
		v.Set("offset", strconv.Itoa(offset))
	}
	return v.Encode()
}

type deliveryRow struct {
	DeliveryID string
	EventType  string
	Action     string
	Repository string
	Sender     string
	ReceivedAt string
}

func (c *Client) deliveriesGetHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := deliveryFilter{
		EventType:  q.Get("event_type"),
		Action:     q.Get("action"),
		Repository: q.Get("repository"),
		Sender:     q.Get("sender"),
	}

	offset64, _ := strconv.ParseInt(q.Get("offset"), 10, 32)
	offset := int(max(offset64, 0))

	// Fetch one extra row to detect whether a next page exists, avoiding a COUNT query.
	rows, err := c.db.ListDeliveries(r.Context(), gensql.ListDeliveriesParams{
		EventTypeFilter:  filter.EventType,
		ActionFilter:     filter.Action,
		RepositoryFilter: filter.Repository,
		SenderFilter:     filter.Sender,
		PageLimit:        deliveriesPageSize + 1,
		PageOffset:       int32(offset),
	})
	if err != nil {
		c.log.Error("Listing deliveries", "error", err)
		http.Error(w, fmt.Sprintf("error listing deliveries: %s", err.Error()), http.StatusInternalServerError)
		return
	}

	eventTypes, err := c.db.ListDeliveryEventTypes(r.Context())
	if err != nil {
		c.log.Error("Listing delivery event types", "error", err)
		http.Error(w, fmt.Sprintf("error listing delivery event types: %s", err.Error()), http.StatusInternalServerError)
		return
	}

	nextURL := ""
	if len(rows) > deliveriesPageSize {
		rows = rows[:deliveriesPageSize]
		nextURL = filter.query(offset + deliveriesPageSize)
	}

	prevURL := ""
	if offset > 0 {
		prevURL = filter.query(max(offset-deliveriesPageSize, 0))
	}

	deliveries := make([]deliveryRow, len(rows))
	for i, row := range rows {
		deliveries[i] = deliveryRow{
			DeliveryID: row.DeliveryID,
			EventType:  row.EventType,
			Action:     row.Action.String,
			Repository: row.Repository.String,
			Sender:     row.Sender.String,
			ReceivedAt: row.ReceivedAt.Time.In(osloLoc).Format("2006-01-02 15:04:05"),
		}
	}

	page := struct {
		Filter     deliveryFilter
		EventTypes []string
		Deliveries []deliveryRow
		PrevURL    string
		NextURL    string
	}{
		Filter:     filter,
		EventTypes: eventTypes,
		Deliveries: deliveries,
		PrevURL:    prevURL,
		NextURL:    nextURL,
	}

	if err := pageTemplates.ExecuteTemplate(w, "deliveries.html", page); err != nil {
		c.log.Error("Creating deliveries page from template", "error", err)
	}
}

func (c *Client) deliveryGetHandler(w http.ResponseWriter, r *http.Request) {
	delivery, err := c.db.GetDelivery(r.Context(), r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		c.log.Error("Getting delivery", "error", err)
		http.Error(w, fmt.Sprintf("error getting delivery: %s", err.Error()), http.StatusInternalServerError)
		return
	}

	page := struct {
		DeliveryID string
		EventType  string
		Action     string
		Repository string
		Sender     string
		ReceivedAt string
		Payload    string
	}{
		DeliveryID: delivery.DeliveryID,
		EventType:  delivery.EventType,
		Action:     delivery.Action.String,
		Repository: delivery.Repository.String,
		Sender:     delivery.Sender.String,
		ReceivedAt: delivery.ReceivedAt.Time.In(osloLoc).Format("2006-01-02 15:04:05"),
		Payload:    delivery.Payload,
	}

	if err := pageTemplates.ExecuteTemplate(w, "delivery.html", page); err != nil {
		c.log.Error("Creating delivery page from template", "error", err)
	}
}
