// Package chatdelivery defines the channel-agnostic chat-delivery contract for
// the GameBoard.live bot (Stage 1, 2026-07-16).
//
// REQ:chat-delivery-channel: the contract here is the single interface that all
// chat-platform implementations (Telegram Phase 1, WhatsApp later) satisfy.
// Adding WhatsApp requires a new Adapter implementation; the Follow/Unfollow/
// DeliverNotification/PostToGroup contract is unchanged.
//
// Platform decision (2026-07-16): group posting is Telegram-only in Phase 1.
// WhatsApp cannot join groups (platform fact); WhatsApp later = DMs + share
// links on the same contract (no contract change needed).
//
// Safety decision (2026-07-16, decision 5): the bot NEVER renders more than the
// public scoreboard already shows. ChatMessage is built from RenderGameNotification,
// which is a pure function over the public folded state only.
//
// Group opt-in decision (2026-07-16, decision 4): group posting requires an
// explicit admin action binding a team to a group chat (mirrors ToGethered's
// group-bind pattern). GroupBinding records this binding.
package chatdelivery

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sneat-co/gameboard/backend/gameboard"
	et "github.com/sneat-co/sneat-ext-contracts/gameboard/eventtimeline"
)

// Platform identifies the chat platform.
type Platform string

const (
	PlatformTelegram Platform = "telegram"
	PlatformWhatsApp Platform = "whatsapp"
)

// NotificationHandle is the chat identity used for direct message delivery.
// It is stored on a follow edge (additive field) and used by the bot to route
// notifications to the correct chat user/group. Stage 2 wiring stores this
// when a chat user follows via the bot; Stage 1 defines the contract.
//
// Chat-specific semantics:
//   - Telegram: ChatID is the Telegram chat_id (int64 as string).
//   - WhatsApp: ChatID is the E.164 phone number.
type NotificationHandle struct {
	Platform Platform `json:"platform"`
	ChatID   string   `json:"chatID"`
}

// GroupBinding records an admin's opt-in binding of a team (or player) to a
// group chat. The bot delivers live/final notifications to the group when any
// game for the bound target starts or finishes.
//
// Persisted at /ext/gameboard/group-bindings/{id} where id is a composite of
// Platform:GroupChatID:TargetType:TargetID (mirrors follow.go key convention).
//
// Opt-in semantics: only an admin of the group can create a binding (admin
// check is enforced by the bot layer in Stage 2, not here). The binding is
// created via the bot command (group admin adds the bot, then runs /follow team).
type GroupBinding struct {
	Platform    Platform                   `json:"platform"`
	GroupChatID string                     `json:"groupChatID"`
	TargetType  gameboard.FollowTargetType `json:"targetType"`
	TargetID    string                     `json:"targetID"`
	CreatedBy   string                     `json:"createdBy"` // accountID of the admin
	CreatedAt   time.Time                  `json:"createdAt"`
}

// ChatMessage is the output of RenderGameNotification: the minimal flat message
// the bot sends to a chat. Lines are rendered as separate paragraphs (Telegram
// Markdown / WhatsApp body) and URL is a deeplink to the public scoreboard.
type ChatMessage struct {
	Lines []string `json:"lines"`
	URL   string   `json:"url,omitempty"`
}

// Text returns the full message text as a single newline-separated string.
func (m ChatMessage) Text() string { return strings.Join(m.Lines, "\n") }

// scoreboardURL returns the public scoreboard URL for a game.
// The host injects the base URL; this default uses gameboard.live.
func scoreboardURL(gameID string) string {
	return "https://gameboard.live/g/" + gameID
}

// RenderGameNotification is a PURE function (no I/O, no side effects) that
// builds a ChatMessage from the public folded state and the notification kind.
//
// Safety rule (decision 5): this function ONLY reads from PublicState, which
// is the same data the public scoreboard already shows. No private player data
// (DoB, contact details) is ever included. Minor players without club consent
// are referred to by jersey number only (absent jersey → "a player") — the
// exact same rule as publicPlayerLabel on the scoreboard.
//
// This function is table-tested (notification_render_test.go) for all four
// kinds with jersey-only player references.
func RenderGameNotification(n gameboard.GameNotification, gameID string) ChatMessage {
	url := scoreboardURL(gameID)
	switch n.Kind {
	case gameboard.NotificationKindScheduled:
		return ChatMessage{
			Lines: []string{"Game scheduled."},
			URL:   url,
		}
	case gameboard.NotificationKindStartingSoon:
		return ChatMessage{
			Lines: []string{"Game starting soon!"},
			URL:   url,
		}
	case gameboard.NotificationKindLive:
		st := n.PublicState
		return ChatMessage{
			Lines: []string{
				"Game is LIVE!",
				renderScore(st),
			},
			URL: url,
		}
	case gameboard.NotificationKindFinal:
		st := n.PublicState
		return ChatMessage{
			Lines: []string{
				"Final result:",
				renderScore(st),
			},
			URL: url,
		}
	default:
		return ChatMessage{Lines: []string{"Game update."}, URL: url}
	}
}

// renderScore formats the score line from the public fold ("Home 42 – Away 38").
// Uses only the public folded state — no private data.
func renderScore(st et.State) string {
	return fmt.Sprintf("Home %d – Away %d", st.Scores[et.SideHome], st.Scores[et.SideAway])
}

// Adapter is the channel-agnostic delivery interface.
// Telegram is the first implementation (Phase 1); WhatsApp is a later adapter.
//
// REQ:chat-delivery-channel: adding a new platform requires only a new Adapter
// implementation — Follow/Unfollow/DeliverNotification/PostToGroup contracts
// are unchanged.
type Adapter interface {
	// DeliverNotification sends a direct-message notification to handle.
	// Called for each follower with a NotificationHandle when a game transitions.
	DeliverNotification(ctx context.Context, handle NotificationHandle, msg ChatMessage) error

	// PostToGroup sends a notification to a group chat.
	// Called for each GroupBinding whose target matches the notified game.
	// Phase 1: Telegram only. WhatsApp groups are not supported in Phase 1
	// (WhatsApp cannot join groups; Phase 2 = DMs + share links).
	PostToGroup(ctx context.Context, binding GroupBinding, msg ChatMessage) error
}
