package slack

import (
	"log/slog"
	"testing"
)

func TestResolveChannelID(t *testing.T) {
	joined := map[string]string{
		"ghep-værsågod": "C06HK9752KA",
	}

	tests := []struct {
		name    string
		channel string
		want    string
	}{
		{
			name:    "channel ID passes through untouched",
			channel: "C06HK9752KA",
			want:    "C06HK9752KA",
		},
		{
			name:    "private channel ID passes through untouched",
			channel: "G01ABCDEF12",
			want:    "G01ABCDEF12",
		},
		{
			name:    "prefixed name resolves to ID",
			channel: "#ghep-værsågod",
			want:    "C06HK9752KA",
		},
		{
			name:    "bare name resolves to ID",
			channel: "ghep-værsågod",
			want:    "C06HK9752KA",
		},
		{
			name:    "unknown name passes through",
			channel: "#not-a-channel",
			want:    "not-a-channel",
		},
		{
			name:    "DM-looking value is treated as a name",
			channel: "D01ABCDEF12",
			want:    "D01ABCDEF12",
		},
		{
			name:    "empty stays empty",
			channel: "",
			want:    "",
		},
	}

	c := Client{log: slog.Default()}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.resolveChannelID(tt.channel, joined); got != tt.want {
				t.Errorf("resolveChannelID(%q) = %q, want %q", tt.channel, got, tt.want)
			}
		})
	}
}
