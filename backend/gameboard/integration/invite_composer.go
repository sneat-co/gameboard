// Copyright 2026 Sneat
// Package integration contains Gameboard's non-bot host integration.
package integration

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sneat-co/gameboard/backend/gameboard"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/facade4calendarius"
	"github.com/strongo/logus"
)

// MembershipGate authorizes an organizer to create a game in a space.
type MembershipGate interface {
	CheckMembership(ctx context.Context, userID, spaceID string) error
}

// SpaceNotifier delivers the extension-owned game-scheduled event. The host
// adapts this narrow port to its notification system at the composition root.
type SpaceNotifier interface {
	NotifyGameScheduled(ctx context.Context, event GameScheduledEvent) error
}

// GameScheduledEvent is the portable notification payload for a scheduled game.
type GameScheduledEvent struct {
	SpaceID, GameInviteID, OrganizerUID, OrganizerName, Title, Venue string
}

// InviteComposer composes space-linked Gameboard invites through contracts and
// host ports. It deliberately depends on calendarius' contract, never its
// concrete backend, and has no bot/provider dependencies.
type InviteComposer struct {
	Membership MembershipGate
	Calendar   facade4calendarius.HappeningsFacade
	Notifier   SpaceNotifier
}

var _ gameboard.InviteComposer = (*InviteComposer)(nil)

func (c InviteComposer) ComposeGameInvite(ctx context.Context, req gameboard.ComposeInviteRequest) (result gameboard.ComposeInviteResult, err error) {
	if c.Membership != nil {
		if err = c.Membership.CheckMembership(ctx, req.OrganizerUID, req.SpaceID); err != nil {
			return result, err
		}
	}
	if c.Calendar != nil {
		result.HappeningID, err = c.Calendar.CreateHappening(ctx, req.OrganizerUID, req.SpaceID, calendariusmodels.HappeningSpec{
			Title: title(req), Start: time.UnixMilli(req.ScheduledMs).UTC(), Location: req.Venue,
		})
		if err != nil {
			return result, fmt.Errorf("create game happening: %w", err)
		}
	}
	if c.Notifier != nil {
		if notifyErr := c.Notifier.NotifyGameScheduled(ctx, GameScheduledEvent{
			SpaceID: req.SpaceID, GameInviteID: req.GameInviteID, OrganizerUID: req.OrganizerUID,
			OrganizerName: req.OrganizerName, Title: title(req), Venue: req.Venue,
		}); notifyErr != nil {
			logus.Warningf(ctx, "gameboard: notify scheduled game %q: %v", req.GameInviteID, notifyErr)
		}
	}
	return result, nil
}

func title(req gameboard.ComposeInviteRequest) string {
	sport, team, opponent := strings.TrimSpace(string(req.Sport)), strings.TrimSpace(req.TeamName), strings.TrimSpace(req.OpponentName)
	matchup := team
	if team != "" && opponent != "" {
		matchup = team + " vs " + opponent
	} else if opponent != "" {
		matchup = "vs " + opponent
	}
	if sport != "" {
		sport = strings.ToUpper(sport[:1]) + sport[1:]
	}
	if sport != "" && matchup != "" {
		return sport + ": " + matchup
	}
	if matchup != "" {
		return matchup
	}
	if sport != "" {
		return sport
	}
	return "Game"
}

// ScheduledNotificationBody is the extension-owned, channel-neutral copy for
// a game-scheduled event. Hosts only translate it to their delivery format.
func ScheduledNotificationBody(title, organizer, venue string) string {
	title, organizer, venue = strings.TrimSpace(title), strings.TrimSpace(organizer), strings.TrimSpace(venue)
	subject := title
	if subject == "" {
		subject = "A game"
	}
	var b strings.Builder
	if organizer != "" {
		b.WriteString(organizer)
		b.WriteString(" scheduled ")
		if title == "" {
			b.WriteString("a game")
		} else {
			b.WriteString(subject)
		}
	} else {
		b.WriteString(subject)
		b.WriteString(" was scheduled")
	}
	if venue != "" {
		b.WriteString(" at ")
		b.WriteString(venue)
	}
	return b.String() + "."
}

// ScheduledNotificationSubject returns email subject copy for the same event.
func ScheduledNotificationSubject(title string) string {
	if strings.TrimSpace(title) == "" {
		return "A game was scheduled"
	}
	return "Game scheduled: " + strings.TrimSpace(title)
}

// ScheduledNotificationMessage is Gameboard's delivery-neutral rendered
// notification. The host maps it to its own channel message type.
type ScheduledNotificationMessage struct {
	Subject string
	Text    string
}

// RenderScheduledNotification owns Gameboard's notification copy and channel
// policy. channel uses the host's portable string identifier ("telegram",
// "in-app", or "email") so this backend does not depend on host notifier
// packages.
func RenderScheduledNotification(channel, title, organizer, venue string) (ScheduledNotificationMessage, error) {
	message := ScheduledNotificationMessage{Text: ScheduledNotificationBody(title, organizer, venue)}
	switch channel {
	case "telegram", "in-app":
		return message, nil
	case "email":
		message.Subject = ScheduledNotificationSubject(title)
		return message, nil
	default:
		return ScheduledNotificationMessage{}, fmt.Errorf("gameboard game-scheduled notification does not support channel %q", channel)
	}
}
