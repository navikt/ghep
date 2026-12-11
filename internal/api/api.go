package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/navikt/ghep/internal/events"
	"github.com/navikt/ghep/internal/github"
	"github.com/navikt/ghep/internal/sql/gensql"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Client struct {
	log           *slog.Logger
	db            *gensql.Queries
	events        events.Handler
	metrics       *metrics
	teamConfig    map[string]github.Team
	webhookSecret string

	ExternalContributorsChannel string
	SubscribeToOrg              bool
	SecurityAdvisories          *github.SecurityAdvisoriesConfig
}

func New(log *slog.Logger, db *gensql.Queries, events events.Handler, teamConfig map[string]github.Team, webhookSecret string, subscribeToOrg bool, orgConfig github.OrgConfig) Client {
	return Client{
		log:           log,
		db:            db,
		events:        events,
		metrics:       newMetrics(),
		teamConfig:    teamConfig,
		webhookSecret: webhookSecret,

		ExternalContributorsChannel: orgConfig.ExternalContributorsChannel,
		SubscribeToOrg:              subscribeToOrg,
		SecurityAdvisories:          orgConfig.SecurityAdvisories,
	}
}

func (c *Client) Run(base, addr string) error {
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("POST %s/events", base), c.eventsPostHandler)
	mux.HandleFunc("GET /internal/health", c.healthGetHandler)
	mux.Handle("GET /internal/metrics", promhttp.Handler())
	mux.HandleFunc("GET /internal/deliveries", c.deliveriesGetHandler)
	mux.HandleFunc("GET /internal/deliveries/{id}", c.deliveryGetHandler)
	mux.HandleFunc("GET /internal/", c.frontendGetHandler)

	srv := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	return srv.ListenAndServe()
}

func (c *Client) eventsPostHandler(w http.ResponseWriter, r *http.Request) {
	c.metrics.eventsReceivedTotal.Inc()

	deliveryID := r.Header.Get("X-GitHub-Delivery")
	eventType := r.Header.Get("X-GitHub-Event")
	log := c.log.With("delivery_id", deliveryID, "header_event_type", eventType)

	body, err := io.ReadAll(r.Body)
	if err != nil {
		log.Error("Reading body", "error", err)
		http.Error(w, fmt.Sprintf("error reading body: %s", err.Error()), http.StatusInternalServerError)
		return
	}
	defer r.Body.Close()

	if !c.validSignature(r.Header.Get("X-Hub-Signature-256"), body) {
		log.Warn("Invalid webhook signature")
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	if deliveryID != "" {
		if err := c.db.CreateDelivery(r.Context(), gensql.CreateDeliveryParams{
			DeliveryID: deliveryID,
			EventType:  eventType,
			Payload:    body,
		}); err != nil {
			log.Error("Storing delivery", "error", err)
		}
	}

	event, err := github.CreateEvent(body)
	if err != nil {
		log.Error("Creating event", "error", err)
		http.Error(w, fmt.Sprintf("error creating event: %s", err.Error()), http.StatusInternalServerError)
		return
	}

	// If we parsed the event, enrich it with more detailed data, so NULL metadata means the delivery never parsed.
	if deliveryID != "" {
		if err := c.db.EnrichDelivery(r.Context(), gensql.EnrichDeliveryParams{
			DeliveryID: deliveryID,
			Action:     pgtype.Text{String: event.Action, Valid: true},
			Repository: pgtype.Text{String: event.GetRepositoryName(), Valid: true},
			Sender:     pgtype.Text{String: event.Sender.Login, Valid: true},
		}); err != nil {
			log.Error("Enriching delivery", "error", err)
		}
	}

	if slices.Contains([]string{"member_added", "member_removed"}, event.Action) {
		log.Info("Handling org event", "action", event.Action, "user", event.Membership.User.Login, "triggered_by", event.Sender.Login)
		switch event.Action {
		case "member_added":
			if err := c.db.CreateUser(r.Context(), event.Membership.User.Login); err != nil {
				log.Error("Creating user in database", "user", event.Membership.User.Login, "error", err)
				http.Error(w, fmt.Sprintf("Error creating user in database: %s", err.Error()), http.StatusInternalServerError)
				c.metrics.eventsHandledFailedTotal.Inc()
				return
			}
		case "member_removed":
			if err := c.db.DeleteUser(r.Context(), event.Membership.User.Login); err != nil {
				log.Error("Deleting user from database", "user", event.Membership.User.Login, "error", err)
				http.Error(w, fmt.Sprintf("Error deleting user from database: %s", err.Error()), http.StatusInternalServerError)
				c.metrics.eventsHandledFailedTotal.Inc()
				return
			}
		}

		c.metrics.eventsHandledTotal.Inc()
		fmt.Fprint(w, "Member event handled for org\n")
		return
	}

	if eventType == "member" {
		if event.Action != "added" || c.ExternalContributorsChannel == "" || event.Member.Login == "" || event.Repository == nil || event.Member.IsBot() {
			fmt.Fprint(w, "Member event ignored\n")
			return
		}

		log := log.With("user", event.Member.Login, "repository", event.GetRepositoryName(), "triggered_by", event.Sender.Login)

		exists, err := c.db.ExistsUser(r.Context(), event.Member.Login)
		if err != nil {
			log.Error("Checking if user exists", "error", err)
			http.Error(w, fmt.Sprintf("Error checking if user exists: %s", err.Error()), http.StatusInternalServerError)
			c.metrics.eventsHandledFailedTotal.Inc()
			return
		}

		if !exists {
			log.Info("Outside collaborator added to repository")
			if err := c.events.HandleOutsideCollaboratorAdded(log, c.ExternalContributorsChannel, event); err != nil {
				log.Error("Handling outside collaborator added", "error", err)
				http.Error(w, "Error handling outside collaborator added", http.StatusInternalServerError)
				c.metrics.eventsHandledFailedTotal.Inc()
				return
			}
		}

		c.metrics.eventsHandledTotal.Inc()
		fmt.Fprint(w, "Member event handled\n")
		return
	}

	isAnExternalContributorEvent, err := c.isAnExternalContributorEvent(r.Context(), event)
	if err != nil {
		log.Error("Checking if user is an external contributor", "user", event.Sender.Login, "error", err)
		http.Error(w, fmt.Sprintf("Error checking if user is an external contributor: %s", err.Error()), http.StatusInternalServerError)
		c.metrics.eventsHandledFailedTotal.Inc()
		return
	}

	if isAnExternalContributorEvent {
		team := github.Team{
			Name: github.TeamNameExternalContributors,
			Sources: []github.Source{
				{SourceType: "pulls", Channel: c.ExternalContributorsChannel},
				{SourceType: "issues", Channel: c.ExternalContributorsChannel},
			},
		}

		log := log.With("repository", event.GetRepositoryName(), "team", team.Name, "action", event.Action, "user", event.Sender.Login, "external_contributor", true)
		log.Info("Handling event for external contributors")
		if err := c.events.Handle(r.Context(), log, team, event); err != nil {
			log.Error("Handling event for external contributors", "error", err)
			http.Error(w, "Error handling event for external contributors", http.StatusInternalServerError)
			c.metrics.eventsHandledFailedTotal.Inc()
			return
		}
	}

	var teams []string
	if c.SubscribeToOrg {
		if event.Team != nil {
			if _, ok := c.teamConfig[event.Team.Name]; !ok {
				fmt.Fprintf(w, "Event has team, but org subscription is enabled, ignoring events for %s\n", event.Team.Name)
				return
			}

			teams = append(teams, event.Team.Name)
		} else {
			for name := range c.teamConfig {
				teams = append(teams, name)
				break
			}
		}
	} else {
		if event.Team != nil {
			team, err := c.db.GetTeam(r.Context(), event.Team.Name)
			if err != nil {
				if !errors.Is(err, pgx.ErrNoRows) {
					log.Error("Getting team from database", "team", event.Team.Name, "error", err)
					http.Error(w, fmt.Sprintf("Error getting team from database: %s", err.Error()), http.StatusInternalServerError)
					c.metrics.eventsHandledFailedTotal.Inc()
					return
				}

				fmt.Fprintf(w, "%s is not using Ghep\n", event.Team.Name)
				return
			}

			_, ok := c.teamConfig[team]
			if ok {
				teams = append(teams, team)
			}
		} else {
			teamsFromDB, err := c.db.ListTeamsByRepository(r.Context(), event.GetRepositoryName())
			if err != nil {
				log.Error("Listing teams by repository", "repository", event.GetRepositoryName(), "error", err)
				http.Error(w, fmt.Sprintf("Error listing teams by repository: %s", err.Error()), http.StatusInternalServerError)
				c.metrics.eventsHandledFailedTotal.Inc()
				return
			}

			for _, name := range teamsFromDB {
				_, ok := c.teamConfig[name]
				if ok {
					teams = append(teams, name)
				}
			}
		}
	}

	if len(teams) == 0 {
		if event.RepositoryAdvisory != nil && c.SecurityAdvisories != nil {
			log := log.With("repository", event.GetRepositoryName(), "repository_ghsa", event.RepositoryAdvisory.GHSAID, "action", event.Action)
			log.Info("Repository advisory not owned by any team, sending to security advisories channel")
			if err := c.handleSecurityAdvisory(r.Context(), log, event); err != nil {
				log.Error("Handling repository advisory", "error", err)
				http.Error(w, "Error handling repository advisory", http.StatusInternalServerError)
				c.metrics.eventsHandledFailedTotal.Inc()
				return
			}

			c.metrics.eventsHandledTotal.Inc()
			fmt.Fprintf(w, "Repository advisory event handled for org\n")
			return
		}

		fmt.Fprintf(w, "Event is not tied to a team using Ghep\n")
		return
	}

	for _, name := range teams {
		log = log.With("repository", event.GetRepositoryName(), "team", name, "action", event.Action)
		if err := c.events.Handle(r.Context(), log, c.teamConfig[name], event); err != nil {
			log.Error("Handling event", "team", name, "error", err)
			http.Error(w, fmt.Sprintf("Error handling event for %s", name), http.StatusInternalServerError)
			c.metrics.eventsHandledFailedTotal.Inc()
			return
		}
	}

	// Advisories are also mirrored to the org-wide channel
	if event.RepositoryAdvisory != nil && c.SecurityAdvisories != nil {
		log := log.With("repository_ghsa", event.RepositoryAdvisory.GHSAID)
		if err := c.handleSecurityAdvisory(r.Context(), log, event); err != nil {
			log.Error("Mirroring repository advisory to security advisories channel", "error", err)
		}
	}

	c.metrics.eventsHandledTotal.Inc()
	if len(teams) > 1 {
		escaped := make([]string, len(teams))
		for i, t := range teams {
			escaped[i] = html.EscapeString(t)
		}
		fmt.Fprintf(w, "Event handled for teams %s\n", escaped)
	} else {
		fmt.Fprintf(w, "Event handled for team %s\n", html.EscapeString(teams[0]))
	}
}

// handleSecurityAdvisory routes a repository advisory to the org-wide
// security advisories channel, using its severity filter.
func (c *Client) handleSecurityAdvisory(ctx context.Context, log *slog.Logger, event github.Event) error {
	team := github.Team{
		Name: github.TeamNameSecurityAdvisories,
		Sources: []github.Source{
			{
				SourceType: "security",
				Channel:    c.SecurityAdvisories.Channel,
				Config: github.SourceConfig{
					Security: github.Security{SeverityFilter: c.SecurityAdvisories.SeverityFilter},
				},
			},
		},
	}

	return c.events.Handle(ctx, log, team, event)
}

func (c *Client) isAnExternalContributorEvent(ctx context.Context, event github.Event) (bool, error) {
	// If the external contributors channel is not set, we do not handle external contributors as a special case.
	if c.ExternalContributorsChannel == "" {
		return false, nil
	}

	// If the event is an alert, we do not handled it as an external contributor event.
	if event.Alert != nil {
		return false, nil
	}

	// If the sender is a bot, we do not handle it as an external contributor event.
	if event.Sender.IsBot() {
		return false, nil
	}

	if event.Sender.Login == "" {
		return false, nil
	}

	// Check if the user is in the database, if not, we consider them an external contributor.
	exisits, err := c.db.ExistsUser(ctx, event.Sender.Login)
	return !exisits, err
}

func (c *Client) validSignature(signature string, body []byte) bool {
	expected, ok := strings.CutPrefix(signature, "sha256=")
	if !ok {
		return false
	}

	mac := hmac.New(sha256.New, []byte(c.webhookSecret))
	mac.Write(body)
	actual := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expected), []byte(actual))
}
