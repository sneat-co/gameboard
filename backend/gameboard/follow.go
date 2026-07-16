package gameboard

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"github.com/dal-go/dalgo/dal"
)

// ErrAnonymousFollow is returned when an anonymous (no-account) viewer tries to
// follow — anonymous viewers may read/share but cannot follow.
var ErrAnonymousFollow = errors.New("gameboard: follow requires an account")

// FollowTargetType is what is being followed.
type FollowTargetType string

const (
	FollowGame   FollowTargetType = "game"
	FollowTeam   FollowTargetType = "team"
	FollowPlayer FollowTargetType = "player"
)

// FollowNotificationHandle is the chat identity stored on a follow edge so the
// bot knows where to deliver direct-message notifications for this follower.
// It is ADDITIVE — absence means the follower has no chat handle (web-only
// follow). Stage 2 bot wiring sets this when a chat user follows via the bot.
//
// Platform + ChatID semantics:
//   - Telegram: ChatID is the Telegram chat_id (int64 as string).
//   - WhatsApp: ChatID is the E.164 phone number.
type FollowNotificationHandle struct {
	Platform string `json:"platform,omitempty"` // "telegram" | "whatsapp"
	ChatID   string `json:"chatID,omitempty"`
}

// FollowEdge is an account → target follow relationship. In production this is
// written via the linkage facade behind account-gate; here it is stored as a
// dalgo edge at /ext/gameboard/follows/{accountID:targetType:targetID} so the
// account-gate semantics (anonymous cannot follow) are testable now.
//
// NotificationHandle is ADDITIVE (optional): when set, the bot uses it to
// deliver direct-message notifications to this follower's chat. Absent for
// web-only followers. Set by Stage 2 bot wiring when a chat user follows.
type FollowEdge struct {
	AccountID          string                    `json:"accountID"`
	TargetType         FollowTargetType          `json:"targetType"`
	TargetID           string                    `json:"targetID"`
	NotificationHandle *FollowNotificationHandle `json:"notificationHandle,omitempty"`
}

// FollowStore persists follow edges.
type FollowStore interface {
	PutFollow(ctx context.Context, e FollowEdge) error
	ListFollows(ctx context.Context, accountID string) ([]FollowEdge, error)
}

// FollowsByTargetStore extends FollowStore with a by-target reverse query.
// The dalgoStore implements this with a WhereField query over the follows
// collection (same approach as ListGroupBindings). All edges are returned;
// callers filter handle-less edges if they only want chat-deliverable ones.
type FollowsByTargetStore interface {
	FollowStore
	ListFollowsByTarget(ctx context.Context, targetType FollowTargetType, targetID string) ([]FollowEdge, error)
	DeleteFollow(ctx context.Context, e FollowEdge) error
}

const followsCollection = "follows"

func followKey(e FollowEdge) *dal.Key {
	root := dal.NewKeyWithID(extCollection, moduleID)
	id := e.AccountID + ":" + string(e.TargetType) + ":" + e.TargetID
	return dal.NewKeyWithParentAndID(root, followsCollection, id)
}

type followDBO struct {
	// firestore tags mirror the json tags so the ListFollows WhereField query
	// matches the stored field names on Firestore (see eventDBO).
	AccountID          string                    `json:"accountID"              firestore:"accountID"`
	TargetType         FollowTargetType          `json:"targetType"             firestore:"targetType"`
	TargetID           string                    `json:"targetID"               firestore:"targetID"`
	NotificationHandle *FollowNotificationHandle `json:"notificationHandle,omitempty" firestore:"notificationHandle,omitempty"`
}

// PutFollow writes (idempotently — the composite id is the key) a follow edge.
// NotificationHandle is stored when present (additive field; absent for web-only
// follows). A re-follow with an updated handle overwrites the previous handle.
func (s *dalgoStore) PutFollow(ctx context.Context, e FollowEdge) error {
	dbo := followDBO{AccountID: e.AccountID, TargetType: e.TargetType, TargetID: e.TargetID, NotificationHandle: e.NotificationHandle}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		rec := dal.NewRecordWithData(followKey(e), &dbo)
		rec.SetError(nil) // mark data valid for write (dalgo2firestore reads record.Data())
		if err := tx.Set(ctx, rec); err != nil {
			return fmt.Errorf("failed to write follow: %w", err)
		}
		return nil
	})
}

// ListFollows returns an account's follow edges.
func (s *dalgoStore) ListFollows(ctx context.Context, accountID string) ([]FollowEdge, error) {
	root := dal.NewKeyWithID(extCollection, moduleID)
	q := dal.From(dal.NewCollectionRef(followsCollection, "", root)).NewQuery().
		WhereField("accountID", dal.Equal, accountID).
		SelectIntoRecord(func() dal.Record {
			return dal.NewRecordWithIncompleteKey(followsCollection, reflect.String, new(followDBO))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, s.db)
	if err != nil {
		return nil, fmt.Errorf("failed to list follows: %w", err)
	}
	out := make([]FollowEdge, 0, len(records))
	for _, rec := range records {
		dbo := rec.Data().(*followDBO)
		out = append(out, FollowEdge{
			AccountID: dbo.AccountID, TargetType: dbo.TargetType, TargetID: dbo.TargetID,
			NotificationHandle: dbo.NotificationHandle,
		})
	}
	return out, nil
}

// ListFollowsByTarget returns all follow edges for a given target across all
// accounts. Uses a WhereField query on targetType + targetID (same pattern as
// ListGroupBindings). All edges are returned; caller filters handle-less ones.
func (s *dalgoStore) ListFollowsByTarget(ctx context.Context, targetType FollowTargetType, targetID string) ([]FollowEdge, error) {
	root := dal.NewKeyWithID(extCollection, moduleID)
	q := dal.From(dal.NewCollectionRef(followsCollection, "", root)).NewQuery().
		WhereField("targetType", dal.Equal, string(targetType)).
		WhereField("targetID", dal.Equal, targetID).
		SelectIntoRecord(func() dal.Record {
			return dal.NewRecordWithIncompleteKey(followsCollection, reflect.String, new(followDBO))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, s.db)
	if err != nil {
		return nil, fmt.Errorf("failed to list follows by target: %w", err)
	}
	out := make([]FollowEdge, 0, len(records))
	for _, rec := range records {
		dbo := rec.Data().(*followDBO)
		out = append(out, FollowEdge{
			AccountID: dbo.AccountID, TargetType: dbo.TargetType, TargetID: dbo.TargetID,
			NotificationHandle: dbo.NotificationHandle,
		})
	}
	return out, nil
}

// DeleteFollow removes a follow edge by its composite key.
func (s *dalgoStore) DeleteFollow(ctx context.Context, e FollowEdge) error {
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Delete(ctx, followKey(e)); err != nil {
			return fmt.Errorf("failed to delete follow: %w", err)
		}
		return nil
	})
}

// Follow records that accountID follows a target. An empty accountID is an
// anonymous viewer and is rejected (account-gate). Verifies follow-requires-
// account + account-follow-records-edge.
func (s *Service) Follow(ctx context.Context, accountID string, t FollowTargetType, targetID string) error {
	if accountID == "" {
		return ErrAnonymousFollow
	}
	if s.follows == nil {
		return errors.New("gameboard: follow store not configured")
	}
	return s.follows.PutFollow(ctx, FollowEdge{AccountID: accountID, TargetType: t, TargetID: targetID})
}

// Follows lists an account's follow edges.
func (s *Service) Follows(ctx context.Context, accountID string) ([]FollowEdge, error) {
	if s.follows == nil {
		return nil, nil
	}
	return s.follows.ListFollows(ctx, accountID)
}

// ListFollowsByTarget returns all follow edges for a given target across all
// accounts. Returns nil, nil when the by-target store is not configured.
// All edges are returned; callers filter handle-less edges for chat delivery.
func (s *Service) ListFollowsByTarget(ctx context.Context, targetType FollowTargetType, targetID string) ([]FollowEdge, error) {
	if s.followsByTarget == nil {
		return nil, nil
	}
	return s.followsByTarget.ListFollowsByTarget(ctx, targetType, targetID)
}

// Unfollow removes an account's follow edge for a target.
// Returns ErrAnonymousFollow if accountID is empty.
func (s *Service) Unfollow(ctx context.Context, accountID string, t FollowTargetType, targetID string) error {
	if accountID == "" {
		return ErrAnonymousFollow
	}
	if s.followsByTarget == nil {
		return errors.New("gameboard: follow store not configured")
	}
	return s.followsByTarget.DeleteFollow(ctx, FollowEdge{AccountID: accountID, TargetType: t, TargetID: targetID})
}

// SetFollowNotificationHandle sets or clears the chat notification handle on a
// follow edge. Pass nil to clear (unlink the chat handle without unfollowing).
// Used by Stage 2 bot wiring when a chat user follows via the bot, and when
// a user unlinks their chat account.
//
// The handle is stored additively: absent for web-only followers, set when a
// chat user follows via the bot (Stage 2). This method is provided now so the
// contract is in place for Stage 2 without blocking Stage 1.
func (s *Service) SetFollowNotificationHandle(ctx context.Context, accountID string, t FollowTargetType, targetID string, handle *FollowNotificationHandle) error {
	if accountID == "" {
		return ErrAnonymousFollow
	}
	if s.follows == nil {
		return errors.New("gameboard: follow store not configured")
	}
	return s.follows.PutFollow(ctx, FollowEdge{
		AccountID:          accountID,
		TargetType:         t,
		TargetID:           targetID,
		NotificationHandle: handle,
	})
}
