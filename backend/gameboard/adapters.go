package gameboard

import "context"

// adapters.go holds the STANDALONE (no-op) implementations of the composition
// ports defined in ports.go. The real, facade-backed adapters live in the host
// (sneat-go/pkg/modules/gameboard), exactly as eventius's real adapters live in
// sneat-go/pkg/modules/eventius while its no-op TODO adapters live in
// eventius/backend/eventius/adapters.go.

// noopInviteComposer is the standalone InviteComposer: it composes nothing and
// returns the zero result with no error. It is the default wired by NewService
// (and by the standalone gameboardd binary), so a game invite created without a
// space context — or with a SpaceID but no host adapter wired — keeps its
// lightweight, self-contained invite-link token path fully functional. This is
// the "do not lose functionality" guarantee: the no-op degrades to the exact
// pre-Phase-2 behaviour rather than failing the create.
type noopInviteComposer struct{}

func (noopInviteComposer) ComposeGameInvite(_ context.Context, _ ComposeInviteRequest) (ComposeInviteResult, error) {
	return ComposeInviteResult{}, nil
}

// NewInviteComposerTODO returns the standalone no-op InviteComposer. The host
// (sneat-go) supplies the real one via WithInviteComposer(...); until then, and
// in the standalone gameboardd scaffold, composition is a no-op.
func NewInviteComposerTODO() InviteComposer { return noopInviteComposer{} }

// noopNotificationEmitter is the standalone NotificationEmitter: it drops all
// notifications and returns nil. Wired by default in NewService; the host
// (sneat-go + bot wiring) injects the real emitter via WithNotificationEmitter.
type noopNotificationEmitter struct{}

func (noopNotificationEmitter) Emit(_ context.Context, _ GameNotification) error { return nil }

// NewNoopNotificationEmitter returns the standalone no-op NotificationEmitter.
func NewNoopNotificationEmitter() NotificationEmitter { return noopNotificationEmitter{} }
