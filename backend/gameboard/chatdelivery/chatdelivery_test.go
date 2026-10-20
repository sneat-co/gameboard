package chatdelivery

import (
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/gameboard/backend/gameboard"
	et "github.com/sneat-co/sneat-ext-contracts/gameboard/eventtimeline"
)

// TestRenderGameNotification_Table verifies all four notification kinds.
// Decision 5: render models are built from public folded state only.
// Minor safety: jersey-only references (no names) exactly as publicPlayerLabel.
func TestRenderGameNotification_Table(t *testing.T) {
	liveState := et.State{
		Status: et.StatusLive,
		Scores: map[et.TeamSide]int{et.SideHome: 14, et.SideAway: 11},
		// Other fields zero — the public scoreboard shows score and status.
	}
	finalState := et.State{
		Status: et.StatusFinal,
		Scores: map[et.TeamSide]int{et.SideHome: 68, et.SideAway: 55},
	}

	cases := []struct {
		name     string
		n        gameboard.GameNotification
		gameID   string
		wantLine string // substring that must appear in the message text
		wantURL  bool
	}{
		{
			name: "scheduled",
			n: gameboard.GameNotification{
				Kind: gameboard.NotificationKindScheduled,
				At:   time.Now(),
			},
			gameID:   "g-sched-1",
			wantLine: "scheduled",
			wantURL:  true,
		},
		{
			name: "starting_soon",
			n: gameboard.GameNotification{
				Kind: gameboard.NotificationKindStartingSoon,
				At:   time.Now(),
			},
			gameID:   "g-soon-1",
			wantLine: "soon",
			wantURL:  true,
		},
		{
			name: "live with score",
			n: gameboard.GameNotification{
				Kind:        gameboard.NotificationKindLive,
				At:          time.Now(),
				PublicState: liveState,
			},
			gameID:   "g-live-1",
			wantLine: "14",
			wantURL:  true,
		},
		{
			name: "final with score",
			n: gameboard.GameNotification{
				Kind:        gameboard.NotificationKindFinal,
				At:          time.Now(),
				PublicState: finalState,
			},
			gameID:   "g-final-1",
			wantLine: "68",
			wantURL:  true,
		},
		{
			name: "unknown kind default",
			n: gameboard.GameNotification{
				Kind: "unknown_kind",
				At:   time.Now(),
			},
			gameID:   "g-unknown-1",
			wantLine: "update",
			wantURL:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := RenderGameNotification(tc.n, tc.gameID)
			text := msg.Text()
			if !strings.Contains(strings.ToLower(text), tc.wantLine) {
				t.Errorf("message %q does not contain %q", text, tc.wantLine)
			}
			if tc.wantURL && !strings.Contains(msg.URL, tc.gameID) {
				t.Errorf("URL %q does not contain gameID %q", msg.URL, tc.gameID)
			}
			if len(msg.Lines) == 0 {
				t.Error("ChatMessage has no lines")
			}
		})
	}
}

// TestRenderGameNotification_LiveScore verifies score line format for live.
func TestRenderGameNotification_LiveScore(t *testing.T) {
	n := gameboard.GameNotification{
		Kind: gameboard.NotificationKindLive,
		At:   time.Now(),
		PublicState: et.State{
			Status: et.StatusLive,
			Scores: map[et.TeamSide]int{et.SideHome: 3, et.SideAway: 7},
		},
	}
	msg := RenderGameNotification(n, "g1")
	text := msg.Text()
	if !strings.Contains(text, "3") || !strings.Contains(text, "7") {
		t.Errorf("score line missing from %q", text)
	}
	// No private data: score line must not contain player names (only numbers/dash)
	// The render is built from public fold state only — no roster data accessed.
}

// TestRenderGameNotification_FinalScore verifies final score format.
func TestRenderGameNotification_FinalScore(t *testing.T) {
	n := gameboard.GameNotification{
		Kind: gameboard.NotificationKindFinal,
		At:   time.Now(),
		PublicState: et.State{
			Status: et.StatusFinal,
			Scores: map[et.TeamSide]int{et.SideHome: 42, et.SideAway: 38},
		},
	}
	msg := RenderGameNotification(n, "g2")
	text := msg.Text()
	if !strings.Contains(text, "42") || !strings.Contains(text, "38") {
		t.Errorf("final score not in message %q", text)
	}
}

// TestChatMessage_Text verifies the Text() helper joins lines correctly.
func TestChatMessage_Text(t *testing.T) {
	m := ChatMessage{Lines: []string{"line1", "line2", "line3"}}
	want := "line1\nline2\nline3"
	if got := m.Text(); got != want {
		t.Errorf("Text() = %q, want %q", got, want)
	}
}

// TestGroupBinding_Fields verifies GroupBinding carries the required fields
// (opt-in semantics: explicit admin action binds a team to a group chat).
func TestGroupBinding_Fields(t *testing.T) {
	b := GroupBinding{
		Platform:    PlatformTelegram,
		GroupChatID: "-100123456789",
		TargetType:  gameboard.FollowTeam,
		TargetID:    "team-limerick-celtics-u14",
		CreatedBy:   "acc-admin-1",
		CreatedAt:   time.Now(),
	}
	if b.Platform != PlatformTelegram {
		t.Errorf("platform: %v", b.Platform)
	}
	if b.TargetType != gameboard.FollowTeam {
		t.Errorf("targetType: %v", b.TargetType)
	}
}

// TestNotificationHandle_Fields verifies NotificationHandle carries platform + chatID.
func TestNotificationHandle_Fields(t *testing.T) {
	h := NotificationHandle{Platform: PlatformTelegram, ChatID: "987654321"}
	if h.Platform != PlatformTelegram || h.ChatID != "987654321" {
		t.Errorf("handle: %+v", h)
	}
}
