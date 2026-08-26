package integration

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/gameboard/backend/gameboard"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
)

type fakeMembershipGate struct {
	calls      int
	gotUserID  string
	gotSpaceID string
	err        error
}

func (f *fakeMembershipGate) CheckMembership(_ context.Context, userID, spaceID string) error {
	f.calls++
	f.gotUserID, f.gotSpaceID = userID, spaceID
	return f.err
}

type fakeHappeningsFacade struct {
	calls       int
	gotUserID   string
	gotSpaceID  string
	gotSpec     calendariusmodels.HappeningSpec
	happeningID string
	err         error
}

func (f *fakeHappeningsFacade) CreateHappening(_ context.Context, userID, spaceID string, spec calendariusmodels.HappeningSpec) (string, error) {
	f.calls++
	f.gotUserID, f.gotSpaceID, f.gotSpec = userID, spaceID, spec
	return f.happeningID, f.err
}

type fakeSpaceNotifier struct {
	calls int
	got   GameScheduledEvent
	err   error
}

func (f *fakeSpaceNotifier) NotifyGameScheduled(_ context.Context, event GameScheduledEvent) error {
	f.calls++
	f.got = event
	return f.err
}

func composeRequest() gameboard.ComposeInviteRequest {
	return gameboard.ComposeInviteRequest{
		SpaceID: "space-1", GameInviteID: "invite-1", OrganizerUID: "user-1", OrganizerName: "Coach Alex",
		Sport: "basketball", TeamName: "U14 Girls", OpponentName: "Rivals", ScheduledMs: 1_750_000_000_123, Venue: "Main court",
	}
}

func TestInviteComposer_ComposesCalendarAndNotifies(t *testing.T) {
	membership := &fakeMembershipGate{}
	calendar := &fakeHappeningsFacade{happeningID: "happening-1"}
	notifier := &fakeSpaceNotifier{err: errors.New("notification service unavailable")}
	req := composeRequest()

	result, err := (InviteComposer{Membership: membership, Calendar: calendar, Notifier: notifier}).ComposeGameInvite(context.Background(), req)
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	if result.HappeningID != "happening-1" {
		t.Fatalf("HappeningID = %q", result.HappeningID)
	}
	if membership.calls != 1 || membership.gotUserID != req.OrganizerUID || membership.gotSpaceID != req.SpaceID {
		t.Fatalf("membership call = %+v", membership)
	}
	if calendar.calls != 1 || calendar.gotUserID != req.OrganizerUID || calendar.gotSpaceID != req.SpaceID {
		t.Fatalf("calendar call = %+v", calendar)
	}
	if got, want := calendar.gotSpec, (calendariusmodels.HappeningSpec{
		Title: "Basketball: U14 Girls vs Rivals", Start: time.UnixMilli(req.ScheduledMs).UTC(), Location: req.Venue,
	}); got != want {
		t.Fatalf("happening spec = %+v, want %+v", got, want)
	}
	if notifier.calls != 1 {
		t.Fatalf("notifier calls = %d, want 1", notifier.calls)
	}
	if got, want := notifier.got, (GameScheduledEvent{
		SpaceID: req.SpaceID, GameInviteID: req.GameInviteID, OrganizerUID: req.OrganizerUID, OrganizerName: req.OrganizerName,
		Title: "Basketball: U14 Girls vs Rivals", Venue: req.Venue,
	}); got != want {
		t.Fatalf("notification = %+v, want %+v", got, want)
	}
}

func TestInviteComposer_StopsOnMembershipFailure(t *testing.T) {
	membership := &fakeMembershipGate{err: errors.New("not a member")}
	calendar := &fakeHappeningsFacade{}
	notifier := &fakeSpaceNotifier{}

	_, err := (InviteComposer{Membership: membership, Calendar: calendar, Notifier: notifier}).ComposeGameInvite(context.Background(), composeRequest())
	if !errors.Is(err, membership.err) {
		t.Fatalf("error = %v, want membership error", err)
	}
	if calendar.calls != 0 || notifier.calls != 0 {
		t.Fatalf("calendar/notifier must not run after membership failure: %d/%d", calendar.calls, notifier.calls)
	}
}

func TestInviteComposer_WrapsCalendarFailure(t *testing.T) {
	calendar := &fakeHappeningsFacade{err: errors.New("calendar unavailable")}
	notifier := &fakeSpaceNotifier{}

	_, err := (InviteComposer{Calendar: calendar, Notifier: notifier}).ComposeGameInvite(context.Background(), composeRequest())
	if !errors.Is(err, calendar.err) || !strings.Contains(err.Error(), "create game happening") {
		t.Fatalf("error = %v, want wrapped calendar error", err)
	}
	if notifier.calls != 0 {
		t.Fatalf("notifier must not run after calendar failure, calls = %d", notifier.calls)
	}
}

func TestInviteComposer_AllDependenciesOptional(t *testing.T) {
	result, err := (InviteComposer{}).ComposeGameInvite(context.Background(), composeRequest())
	if err != nil {
		t.Fatalf("compose without host adapters: %v", err)
	}
	if result.HappeningID != "" || len(result.InviteRefs) != 0 {
		t.Fatalf("result = %+v, want empty optional back-links", result)
	}
}

func TestTitle(t *testing.T) {
	for _, tc := range []struct {
		name string
		req  gameboard.ComposeInviteRequest
		want string
	}{
		{name: "sport and matchup", req: gameboard.ComposeInviteRequest{Sport: "basketball", TeamName: "U14", OpponentName: "Rivals"}, want: "Basketball: U14 vs Rivals"},
		{name: "opponent only", req: gameboard.ComposeInviteRequest{OpponentName: "Rivals"}, want: "vs Rivals"},
		{name: "team only", req: gameboard.ComposeInviteRequest{TeamName: "U14"}, want: "U14"},
		{name: "sport only", req: gameboard.ComposeInviteRequest{Sport: "tennis"}, want: "Tennis"},
		{name: "empty", req: gameboard.ComposeInviteRequest{}, want: "Game"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := title(tc.req); got != tc.want {
				t.Fatalf("title() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScheduledNotificationCopy(t *testing.T) {
	for _, tc := range []struct {
		name, title, organizer, venue, body, subject string
	}{
		{name: "complete", title: "U14 game", organizer: "Coach Alex", venue: "Main court", body: "Coach Alex scheduled U14 game at Main court.", subject: "Game scheduled: U14 game"},
		{name: "no title", organizer: "Coach Alex", body: "Coach Alex scheduled a game.", subject: "A game was scheduled"},
		{name: "no organizer", title: "U14 game", body: "U14 game was scheduled.", subject: "Game scheduled: U14 game"},
		{name: "empty", body: "A game was scheduled.", subject: "A game was scheduled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ScheduledNotificationBody("  "+tc.title+"  ", " "+tc.organizer+" ", " "+tc.venue+" "); got != tc.body {
				t.Fatalf("body = %q, want %q", got, tc.body)
			}
			if got := ScheduledNotificationSubject("  " + tc.title + "  "); got != tc.subject {
				t.Fatalf("subject = %q, want %q", got, tc.subject)
			}
		})
	}
}

func TestRenderScheduledNotification(t *testing.T) {
	for _, tc := range []struct {
		channel     string
		wantSubject string
		wantErr     bool
	}{
		{channel: "telegram"},
		{channel: "in-app"},
		{channel: "email", wantSubject: "Game scheduled: U14 game"},
		{channel: "push", wantErr: true},
	} {
		t.Run(tc.channel, func(t *testing.T) {
			message, err := RenderScheduledNotification(tc.channel, "U14 game", "Coach Alex", "Main court")
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected unsupported-channel error")
				}
				return
			}
			if err != nil {
				t.Fatalf("RenderScheduledNotification: %v", err)
			}
			if message.Text != "Coach Alex scheduled U14 game at Main court." {
				t.Errorf("text = %q", message.Text)
			}
			if message.Subject != tc.wantSubject {
				t.Errorf("subject = %q, want %q", message.Subject, tc.wantSubject)
			}
		})
	}
}
