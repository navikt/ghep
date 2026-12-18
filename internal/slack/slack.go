package slack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/navikt/ghep/internal/github"
)

const (
	slackApi          = "https://slack.com/api"
	neutralGithubIcon = "https://slack-imgs.com/?c=1&o1=wi32.he32.si&url=https%3A%2F%2Fslack.github.com%2Fstatic%2Fimg%2Ffavicon-neutral.png"

	ColorCritical = "#d1242f"
	ColorHigh     = "#bc4c00"
	ColorMedium   = "#9a6700"
	ColorLow      = "#34a44c"
	ColorDefault  = "#000000"
	ColorDraft    = "#eeeeee"
	ColorMerged   = "#7044c4"
	ColorOpened   = "#34a44c"
	ColorClosed   = "#d02434"
	ColorFailed   = "#d02434"
)

func getColorBySeverity(severity github.SeverityType) string {
	switch severity {
	case github.SeverityCritical:
		return ColorCritical
	case github.SeverityHigh:
		return ColorHigh
	case github.SeverityMedium:
		return ColorMedium
	case github.SeverityLow:
		return ColorLow
	default:
		return ColorDefault
	}
}

type Attachment struct {
	Text       string `json:"text"`
	Type       string `json:"type,omitempty"`
	Color      string `json:"color"`
	Footer     string `json:"footer,omitempty"`
	FooterIcon string `json:"footer_icon,omitempty"`
}

type Message struct {
	Channel         string       `json:"channel"`
	Text            string       `json:"text"`
	Attachments     []Attachment `json:"attachments,omitempty"`
	ThreadTimestamp string       `json:"thread_ts,omitempty"` // ThreadTimestamp is used to reply to a thread in Slack.
	Timestamp       string       `json:"ts,omitempty"`        // Timestamp is used to update a message in Slack.
	UnfurlLinks     bool         `json:"unfurl_links"`
	UnfurlMedia     bool         `json:"unfurl_media"`
}

type Channel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type Response struct {
	Ok       bool   `json:"ok"`
	Error    string `json:"error"`
	Warning  string `json:"warning"`
	Needed   string `json:"needed"`
	Provided string `json:"provided"`

	ResponseMetadata struct {
		NextCursor string `json:"next_cursor"`
	} `json:"response_metadata"`
}

type MessageResponse struct {
	Response

	Channel   string `json:"channel"`
	Timestamp string `json:"ts"`
}

type ReactionResponse struct {
	Response

	Message struct {
		Reactions []struct {
			Name string `json:"name"`
		} `json:"reactions"`
	} `json:"message"`
}

type ChannelResponse struct {
	Response

	Channels []Channel `json:"channels"`
}

type UserResponse struct {
	Response

	Users []struct {
		ID      string `json:"id"`
		Deleted bool   `json:"deleted"`
		Profile struct {
			Email string `json:"email"`
		} `json:"profile"`
	} `json:"members"`
}

type Slacker interface {
	EnsureChannels(teams map[string]github.Team, orgConfig *github.OrgConfig) error
	GetReactions(channel, timestamp string) ([]string, error)
	JoinChannel(channel string) error
	PostMessage(payload []byte) (MessageResponse, error)
	PostPullRequestReaction(log *slog.Logger, reactionState, channel, timestamp string) error
	PostReaction(channel, timestamp, reaction string) error
	PostUpdatedMessage(message Message) error
	PostWorkflowReaction(log *slog.Logger, event github.Event, channel, timestamp string) error
}

type Client struct {
	log        *slog.Logger
	httpClient *http.Client
	token      string
}

func New(log *slog.Logger, token string) (Client, error) {
	if token == "" {
		return Client{}, fmt.Errorf("missing Slack token")
	}

	client := Client{
		log: log,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		token: token,
	}

	return client, nil
}

func (c Client) postRequest(apiMethod string, payload []byte) (string, error) {
	req, err := http.NewRequest("POST", slackApi+"/"+apiMethod, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}

	req.Header.Add("Authorization", "Bearer "+c.token)
	req.Header.Add("Content-Type", "application/json; charset=utf-8")

	resp, err := c.httpDoWithRetry(req, 3)
	if err != nil {
		return "", fmt.Errorf("giving up after 3 retries: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.log.Error("Reading response body", "error", err)
		return "", err
	}

	return c.handleSlackResponse(resp, string(body))
}

func (c Client) getRequest(apiMethod, channel, timestamp string) (string, error) {
	req, err := http.NewRequest("GET", slackApi+"/"+apiMethod, nil)
	if err != nil {
		return "", err
	}

	req.Header.Add("Authorization", "Bearer "+c.token)
	req.Header.Add("Content-Type", "application/json; charset=utf-8")

	query := req.URL.Query()
	query.Set("channel", channel)
	query.Set("timestamp", timestamp)
	req.URL.RawQuery = query.Encode()

	resp, err := c.httpDoWithRetry(req, 3)
	if err != nil {
		return "", fmt.Errorf("giving up after 3 retries: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	return c.handleSlackResponse(resp, string(body))
}

func (c Client) handleSlackResponse(resp *http.Response, body string) (string, error) {
	var slackResp Response
	if err := json.Unmarshal([]byte(body), &slackResp); err != nil {
		c.log.Error("Unmarshalling response", "error", err, "body", body)
		return body, err
	}

	if resp.StatusCode != 200 {
		return body, fmt.Errorf("non 200 status code(%v): %v", resp.StatusCode, slackResp.Error)
	}

	if !slackResp.Ok {
		return body, fmt.Errorf("non OK: %v (needed=%s, provided=%s)", slackResp.Error, slackResp.Needed, slackResp.Provided)
	}

	if slackResp.Warning != "" {
		c.log.Info("Got a warning", "warn", slackResp.Warning)
	}

	return body, nil
}

func (c Client) httpDoWithRetry(req *http.Request, retries int) (*http.Response, error) {
	resp, err := c.httpClient.Do(req) // #nosec G704 -- URL is always the hardcoded Slack API constant, not user-controlled
	if err != nil {
		if retries == 0 {
			return nil, err
		}

		time.Sleep(1 * time.Second)

		return c.httpDoWithRetry(req, retries-1)
	}

	return resp, nil
}
