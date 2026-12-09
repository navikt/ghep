package events

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/navikt/ghep/internal/github"
	"github.com/navikt/ghep/internal/slack"
	"github.com/navikt/ghep/internal/sql"
	"github.com/navikt/ghep/internal/sql/gensql"
)

type Handler struct {
	db          sql.Database
	slack       slack.Slacker
	teamsConfig map[string]github.Team
}

func NewHandler(db sql.Database, slackClient slack.Slacker, teamsConfig map[string]github.Team) Handler {
	return Handler{
		db:          db,
		slack:       slackClient,
		teamsConfig: teamsConfig,
	}
}

func eventIsFromDependabot(event github.Event) bool {
	if event.Sender.IsDependabot() {
		return true
	}

	// Teams use different bots for merging pull requests, so we need to check the author of the pull request
	if event.PullRequest != nil && event.PullRequest.User.IsDependabot() {
		return true
	}

	if event.IsCommit() {
		for _, commit := range event.Commits {
			if commit.Author.IsDependabot() {
				return true
			}
		}
	}

	return false
}

func (h *Handler) Handle(ctx context.Context, log *slog.Logger, team github.Team, event github.Event) error {
	if event.IsCodeQLWorkflow() {
		return nil
	}

	if team.Config.ShouldSilenceDependabot() && eventIsFromDependabot(event) {
		return nil
	}

	if slices.Contains(team.Config.IgnoreRepositories, event.GetRepositoryName()) {
		return nil
	}

	eventType := event.GetEventType()
	log = log.With("event_type", eventType.String())

	// Handle one-time side effects before iterating over sources
	switch eventType {
	case github.TypeCommit:
		if event.Repository != nil {
			go recordCommitAuthors(log, h.db, event) // #nosec G118 - takes too long to share context with request
		}
	case github.TypeWorkflow:
		if event.Workflow != nil && event.Action == "completed" && event.Workflow.Conclusion == "failure" && event.Repository != nil {
			go recordWorkflowFailure(log, h.db, event) // #nosec G118 - takes too long to share context with request
		}
	case github.TypeRepositoryRenamed:
		if err := h.db.UpdateRepository(ctx, gensql.UpdateRepositoryParams{
			Name:    event.Repository.Name,
			OldName: event.Changes.Repository.Name.From,
		}); err != nil {
			return err
		}
	case github.TypeTeam:
		if err := h.handleTeamSideEffects(ctx, log, event); err != nil {
			return err
		}
	case github.TypePullRequest:
		if event.PullRequest.Merged {
			event.Action = "merged"
		}
	}

	sources := team.SourcesForType(eventType)
	for _, source := range sources {
		if err := h.handleSource(ctx, log, team, source, event); err != nil {
			log.Error("Handling source", "error", err, "source_type", source.SourceType, "channel", source.Channel)
		}
	}

	return nil
}

func (h *Handler) handleSource(ctx context.Context, log *slog.Logger, team github.Team, source github.Source, event github.Event) error {
	if source.Channel == "" {
		return nil
	}

	log = log.With("channel", source.Channel)

	message, err := h.handleForSource(ctx, log, team, source, event)
	if err != nil {
		return err
	}

	if message == nil {
		return nil
	}

	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}

	resp, err := h.slack.PostMessage(payload)
	if err != nil {
		log.Error("Posting message", "error", err, "channel", message.Channel, "timestamp", message.ThreadTimestamp)
		return err
	}

	if err := h.storeEvent(ctx, log, event, team, resp, payload); err != nil {
		log.Error("Storing event", "error", err, "event_id", getEventID(event), "team", team.Name)
	}

	// Update source channel name to ID if Slack returned a different channel identifier
	if message.Channel != resp.Channel {
		h.updateSourceChannelID(team, message.Channel, resp.Channel)

		if err := h.slack.JoinChannel(resp.Channel); err != nil {
			log.Error("Joining channel", "error", err, "channel", message.Channel, "channel_id", resp.Channel)
		}
	}

	return nil
}

func (h *Handler) handleForSource(ctx context.Context, log *slog.Logger, team github.Team, source github.Source, event github.Event) (*slack.Message, error) {
	eventType := event.GetEventType()

	if len(source.Config.Branches) > 0 {
		branch := eventBranch(event, eventType)
		if branch != "" && !slices.Contains(source.Config.Branches, branch) {
			return nil, nil
		}
	}

	switch eventType {
	case github.TypeCommit:
		return handleCommitEvent(ctx, log, source, event, h.db)
	case github.TypeCodeScanningAlert:
		return h.handleCodeScanningAlertEvent(ctx, log, team, source, event)
	case github.TypeDependabotAlert:
		return h.handleDependabotAlertEvent(ctx, log, team, source, event)
	case github.TypeIssue:
		return h.handleIssueEvent(ctx, log, team, source, event)
	case github.TypePullRequest:
		return h.handlePullRequestEvent(ctx, log, team, source, event)
	case github.TypePullRequestReview:
		return h.handlePullRequestReviewEvent(ctx, log, team, event)
	case github.TypeRelease:
		return h.handleReleaseEvent(ctx, log, team, source, event)
	case github.TypeRepositoryRenamed:
		return handleRenamedEvent(log, source.Channel, event), nil
	case github.TypeRepositoryPublic:
		return handlePublicizedEvent(log, source.Channel, event), nil
	case github.TypeSecurityAdvisory:
		return h.handleSecurityAdvisoryEvent(ctx, log, team, source, event)
	case github.TypeRepositoryAdvisory:
		return h.handleRepositoryAdvisoryEvent(ctx, log, team, source, event)
	case github.TypeSecretScanningAlert:
		return h.handleSecretScanningAlertEvent(ctx, log, team, source, event)
	case github.TypeTeam:
		return handleTeamEvent(log, source.Channel, event)
	case github.TypeWorkflow:
		return h.handleWorkflowEvent(ctx, log, team, source, event)
	case github.TypeUnknown:
	default:
		log.Warn("unexpected github.EventType")
	}

	return nil, nil
}

// getEventID returns the event ID based on the type of event.
// Some events are not supported, so we return an empty string for those.
func getEventID(event github.Event) string {
	if event.IsCommit() {
		return event.After
	} else if event.Issue != nil && event.Action == "opened" {
		return strconv.Itoa(event.Issue.ID)
	} else if event.PullRequest != nil && event.Action == "opened" {
		return strconv.Itoa(event.PullRequest.ID)
	} else if event.Alert != nil && event.Action == "created" {
		return event.Alert.URL
	} else if event.Workflow != nil && event.Action == "completed" && event.Workflow.Conclusion == "failure" {
		return strconv.Itoa(event.Workflow.ID)
	} else if event.Release != nil && event.Action == "published" {
		return strconv.Itoa(event.Release.ID)
	}

	return ""
}

func (h *Handler) storeEvent(ctx context.Context, log *slog.Logger, event github.Event, team github.Team, resp slack.MessageResponse, payload []byte) error {
	id := getEventID(event)
	if id == "" {
		return nil
	}

	if err := h.db.CreateSlackMessage(ctx, gensql.CreateSlackMessageParams{
		TeamSlug: team.Name,
		EventID:  id,
		ThreadTs: resp.Timestamp,
		Channel:  resp.Channel,
		Payload:  payload,
	}); err != nil {
		log.Error("Storing message", "error", err, "timestamp", resp.Timestamp)
	}

	return nil
}

// updateSourceChannelID updates the source channel from name to Slack channel ID in the teamsConfig.
func (h *Handler) updateSourceChannelID(team github.Team, oldChannel, newChannel string) {
	for name, t := range h.teamsConfig {
		if name != team.Name {
			continue
		}

		for i := range t.Sources {
			if t.Sources[i].Channel == oldChannel {
				t.Sources[i].Channel = newChannel
			}
		}

		if t.Config.ExternalContributorsChannel == oldChannel {
			t.Config.ExternalContributorsChannel = newChannel
		}

		h.teamsConfig[name] = t
		break
	}
}

// eventBranch returns the branch associated with an event for a given event type.
// Returns an empty string for event types that have no branch context.
func eventBranch(event github.Event, eventType github.EventType) string {
	switch eventType {
	case github.TypeCommit:
		return strings.TrimPrefix(event.Ref, github.RefHeadsPrefix)
	case github.TypeWorkflow:
		if event.Workflow != nil {
			return event.Workflow.HeadBranch
		}
	case github.TypePullRequest:
		if event.PullRequest != nil {
			return event.PullRequest.Base.Ref
		}
	}
	return ""
}

// recordWorkflowFailure counts a failed workflow run against the non-bot user
// that triggered it, for the personal weekly digest.
func recordWorkflowFailure(log *slog.Logger, db sql.Database, event github.Event) {
	login := event.Sender.Login
	if event.Sender.IsBot() || login == "" {
		return
	}

	exists, err := db.ExistsUserCaseInsensitive(context.Background(), login)
	if err != nil {
		log.Error("Checking if workflow triggerer exists", "login", login, "error", err)
		return
	}

	if !exists {
		log.Info("Skipping workflow triggerer not in users", "login", login, "repo", event.Repository.Name)
		return
	}

	if err := db.UpsertWorkflowFailure(context.Background(), gensql.UpsertWorkflowFailureParams{
		Login:        login,
		Repo:         event.Repository.Name,
		FailureCount: 1,
		LastFailedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}); err != nil {
		log.Error("Recording workflow failure", "login", login, "repo", event.Repository.Name, "error", err)
	}
}

// recordCommitAuthors counts the commits per unique non-bot author (including
// co-authors) for the personal weekly digest.
func recordCommitAuthors(log *slog.Logger, db sql.Database, event github.Event) {
	counts := make(map[string]int32)
	for _, commit := range event.Commits {
		// Primary author
		if !commit.Author.IsBot() && commit.Author.Username != "" {
			counts[commit.Author.Username]++
		}

		// Co-authors from commit message trailers
		for _, coAuthor := range github.FetchCoAuthors(commit.Message) {
			if coAuthor.IsBot() || coAuthor.Username == "" {
				continue
			}
			counts[coAuthor.Username]++
		}
	}

	pushedAt := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	repo := event.Repository.Name

	for login, count := range counts {
		exists, err := db.ExistsUserCaseInsensitive(context.Background(), login)
		if err != nil {
			log.Error("Checking if commit author exists", "login", login, "error", err)
			continue
		}

		if !exists {
			log.Info("Skipping commit author not in users", "login", login, "repo", repo)
			continue
		}

		if err := db.UpsertUserCommitCount(context.Background(), gensql.UpsertUserCommitCountParams{
			Login:        login,
			Repo:         repo,
			CommitCount:  count,
			LastPushedAt: pushedAt,
		}); err != nil {
			log.Error("Recording commit author", "login", login, "repo", repo, "error", err)
		}
	}
}
