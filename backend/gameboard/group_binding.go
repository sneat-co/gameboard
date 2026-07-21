package gameboard

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
)

// group_binding.go — GroupBinding persistence (Stage 1 bot, 2026-07-16).
//
// GroupBinding records an admin's opt-in that links a group chat to a team or
// player. The bot delivers live/final updates into the group for each bound
// target. Creating a binding is an EXPLICIT admin action (decision 4, 2026-07-16):
// the bot is added to the group and an admin runs /follow — the bot never posts
// to a group unsolicited (REQ:group-live-updates).
//
// Persisted at /ext/gameboard/group-bindings/{id} where id is the composite:
//   Platform:GroupChatID:TargetType:TargetID
// — mirrors the follow edge key convention (follow.go).
//
// Phase 1: Telegram only. WhatsApp cannot join groups (platform fact);
// WhatsApp Phase 2 = DMs + share links, same GroupBinding contract.

// ChatPlatform identifies the messaging platform.
// Kept in the gameboard package to avoid import cycles; chatdelivery.Platform
// is the user-facing alias.
type ChatPlatform string

const (
	ChatPlatformTelegram ChatPlatform = "telegram"
	ChatPlatformWhatsApp ChatPlatform = "whatsapp"
)

// GroupBinding is the opt-in record that links a group chat to a follow target.
// An admin creates this via the bot (explicit group opt-in, decision 4).
type GroupBinding struct {
	BindingID   string           `json:"bindingID"`
	Platform    ChatPlatform     `json:"platform"`
	GroupChatID string           `json:"groupChatID"`
	TargetType  FollowTargetType `json:"targetType"`
	TargetID    string           `json:"targetID"`
	CreatedBy   string           `json:"createdBy"` // accountID of the admin who bound the group
	CreatedAt   time.Time        `json:"createdAt"`
}

// GroupBindingStore persists group bindings.
type GroupBindingStore interface {
	PutGroupBinding(ctx context.Context, b GroupBinding) error
	ListGroupBindings(ctx context.Context, targetType FollowTargetType, targetID string) ([]GroupBinding, error)
	DeleteGroupBinding(ctx context.Context, bindingID string) error
}

const groupBindingsCollection = "group-bindings"

func groupBindingID(b GroupBinding) string {
	return string(b.Platform) + ":" + b.GroupChatID + ":" + string(b.TargetType) + ":" + b.TargetID
}

func groupBindingKey(id string) *record.Key {
	root := record.NewKeyWithID(extCollection, moduleID)
	return record.NewKeyWithParentAndID(root, groupBindingsCollection, id)
}

type groupBindingDBO struct {
	Platform    ChatPlatform     `json:"platform"    firestore:"platform"`
	GroupChatID string           `json:"groupChatID" firestore:"groupChatID"`
	TargetType  FollowTargetType `json:"targetType"  firestore:"targetType"`
	TargetID    string           `json:"targetID"    firestore:"targetID"`
	CreatedBy   string           `json:"createdBy"   firestore:"createdBy"`
	CreatedAt   time.Time        `json:"createdAt"   firestore:"createdAt"`
}

// PutGroupBinding writes (idempotent by composite key) a group binding.
func (s *dalgoStore) PutGroupBinding(ctx context.Context, b GroupBinding) error {
	if b.BindingID == "" {
		b.BindingID = groupBindingID(b)
	}
	dbo := groupBindingDBO{
		Platform: b.Platform, GroupChatID: b.GroupChatID,
		TargetType: b.TargetType, TargetID: b.TargetID,
		CreatedBy: b.CreatedBy, CreatedAt: b.CreatedAt,
	}
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		rec := record.NewRecordWithData(groupBindingKey(b.BindingID), &dbo)
		rec.SetError(nil)
		if err := tx.Set(ctx, rec); err != nil {
			return fmt.Errorf("failed to write group binding: %w", err)
		}
		return nil
	})
}

// ListGroupBindings returns all group bindings for a given follow target.
func (s *dalgoStore) ListGroupBindings(ctx context.Context, targetType FollowTargetType, targetID string) ([]GroupBinding, error) {
	root := record.NewKeyWithID(extCollection, moduleID)
	q := dal.From(dal.NewCollectionRef(groupBindingsCollection, "", root)).NewQuery().
		WhereField("targetType", dal.Equal, string(targetType)).
		WhereField("targetID", dal.Equal, targetID).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(groupBindingsCollection, reflect.String, new(groupBindingDBO))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, s.db)
	if err != nil {
		return nil, fmt.Errorf("failed to list group bindings: %w", err)
	}
	out := make([]GroupBinding, 0, len(records))
	for _, rec := range records {
		dbo := rec.Data().(*groupBindingDBO)
		id := ""
		if k := rec.Key(); k != nil {
			id = fmt.Sprint(k.ID)
		}
		out = append(out, GroupBinding{
			BindingID: id, Platform: dbo.Platform, GroupChatID: dbo.GroupChatID,
			TargetType: dbo.TargetType, TargetID: dbo.TargetID,
			CreatedBy: dbo.CreatedBy, CreatedAt: dbo.CreatedAt,
		})
	}
	return out, nil
}

// DeleteGroupBinding removes a group binding by its composite id.
func (s *dalgoStore) DeleteGroupBinding(ctx context.Context, bindingID string) error {
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Delete(ctx, groupBindingKey(bindingID)); err != nil {
			return fmt.Errorf("failed to delete group binding: %w", err)
		}
		return nil
	})
}

// Service methods — group bindings.

// PutGroupBinding stores an opt-in group binding. createdBy is the admin's
// accountID. Idempotent: re-binding the same platform+group+target is a no-op.
func (s *Service) PutGroupBinding(ctx context.Context, b GroupBinding) error {
	gs, ok := s.store.(GroupBindingStore)
	if !ok {
		return fmt.Errorf("gameboard: group binding store not configured")
	}
	if b.BindingID == "" {
		b.BindingID = groupBindingID(b)
	}
	if b.CreatedAt.IsZero() {
		b.CreatedAt = nowFunc()
	}
	return gs.PutGroupBinding(ctx, b)
}

// ListGroupBindings returns all group bindings for a follow target.
func (s *Service) ListGroupBindings(ctx context.Context, targetType FollowTargetType, targetID string) ([]GroupBinding, error) {
	gs, ok := s.store.(GroupBindingStore)
	if !ok {
		return nil, nil
	}
	return gs.ListGroupBindings(ctx, targetType, targetID)
}

// RemoveGroupBinding removes a group binding (admin opt-out or bot kicked).
func (s *Service) RemoveGroupBinding(ctx context.Context, bindingID string) error {
	gs, ok := s.store.(GroupBindingStore)
	if !ok {
		return fmt.Errorf("gameboard: group binding store not configured")
	}
	return gs.DeleteGroupBinding(ctx, bindingID)
}
