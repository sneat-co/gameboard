# GameBoard Notification Fan-Out Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Complete the Stage-2 notification fan-out so that when a game transitions (live/final/scheduled), followers and group-chat bindings actually receive Telegram pings.

**Architecture:** Two-repo change: (1) gameboard/backend adds `ListFollowsByTarget` via a reverse-index record that mirrors the GroupBinding pattern, and adds `Targets []FollowTarget` to `GameNotification` so the emitter knows which targets to fan out to. (2) sneat-bots implements `NotificationEmitterAdapter.Emit` — fetching follows and bindings by target, rendering, and delivering best-effort to each handle/group.

**Tech Stack:** Go 1.25/1.26, dalgo (in-memory adapter for tests), tgbotapi (Telegram), dalgo2memory test DB.

## Global Constraints

- Do NOT touch `.github/` in gameboard/backend.
- `git pull --rebase` immediately before each push; if a push races, rebase and retry.
- All Go changes: run `go fmt ./...` before build/lint/test.
- All commits use conventional commit prefixes (`feat:`, `test:`, `chore:`).
- Keep coverage ≥ current baseline: gameboard/backend/gameboard: 86.3%, gameboard/backend/gameboard/chatdelivery: 91.7%, sneat-bots/gameboardlivebot: 25.4%, sneat-bots/cmds4gameboardlivebot: 73.8%.
- No `replace` directives in sneat-bots go.mod.
- Tag gameboard/backend as `backend/v0.4.0` after Task 2, before starting Task 3.
- `sort -V` to confirm next tag: current latest is `backend/v0.3.0`.

---

## File Map

### gameboard/backend (Tasks 1–2)

**Modified:**
- `gameboard/follow.go` — add `FollowsByTargetStore` interface + `ListFollowsByTarget` on `dalgoStore` + `Service.ListFollowsByTarget`; add reverse-index record `followByTargetDBO` at `/ext/gameboard/follow-by-target/{targetType:targetID:accountID}`; maintain on `PutFollow` + remove on `DeleteFollow` (new helper).
- `gameboard/notification.go` — add `FollowTarget` type + `Targets []FollowTarget` field to `GameNotification`; update `emitTransition` + `UpdateGameSettings` to populate targets from `GameRecord.Home.SpaceID` and `Away.SpaceID`.
- `gameboard/follow_test.go` — add tests: `TestListFollowsByTarget_*`.
- `gameboard/notification_test.go` — add test: `TestTransitionDetector_NotificationTargets` (verifies targets are populated).
- `gameboard/service.go` — update `NewService` to detect `FollowsByTargetStore`; update `emitTransition` + `UpdateGameSettings` to pass targets.

**New:**
- (none — all changes are additive to existing files)

### sneat-bots (Tasks 3–4)

**Modified:**
- `pkg/bots/botprofiles/gameboardlivebot/cmds4gameboardlivebot/deps.go` — add `ListFollowsByTarget` + `ListGroupBindings` to `GameboardService` interface.
- `pkg/bots/botprofiles/gameboardlivebot/adapter.go` — implement `NotificationEmitterAdapter.Emit`.
- `pkg/bots/botprofiles/gameboardlivebot/adapter_test.go` — add tests for Emit fan-out.

---

## Task 1: gameboard/backend — `ListFollowsByTarget` + `FollowsByTargetStore`

**Files:**
- Modify: `gameboard/backend/gameboard/follow.go`
- Modify: `gameboard/backend/gameboard/service.go` (extend `NewService` + `Follows` wiring)
- Modify: `gameboard/backend/gameboard/follow_test.go`

**Interfaces:**
- Produces: `FollowsByTargetStore` interface with `ListFollowsByTarget(ctx, targetType, targetID) ([]FollowEdge, error)` + `Service.ListFollowsByTarget(ctx, targetType, targetID) ([]FollowEdge, error)`.
- Produces: Reverse-index record stored at `/ext/gameboard/follow-by-target/{targetType:targetID:accountID}` maintained by `PutFollow`.
- Note: only edges WITH a `NotificationHandle` are needed for fan-out. Decision: return ALL edges from `ListFollowsByTarget`; the caller (Emit) skips handle-less edges. This keeps the store query simple and matches the GroupBinding pattern (which returns all bindings without filtering).

**Design: Reverse-Index (chosen over query)**

`ListGroupBindings` uses a dalgo WhereField query that works in the in-memory adapter. The same pattern could work for follows. However, the follows collection is keyed by `accountID:targetType:targetID` and the DBO has `targetType` + `targetID` fields — so a WhereField("targetType", Equal, ...) AND WhereField("targetID", Equal, ...) query is viable. BUT the dalgo in-memory adapter may not support multiple WhereField clauses reliably; GroupBinding uses two WhereField clauses (see `group_binding.go:ListGroupBindings`), which works. We'll use the SAME query approach as GroupBindings rather than a separate reverse-index collection — this is DRY and avoids maintaining a second record on every PutFollow.

- [ ] **Step 1: Write the failing tests**

In `gameboard/backend/gameboard/follow_test.go`, add after the existing tests:

```go
// TestListFollowsByTarget_AppearsAfterFollow verifies that a follow edge is
// visible in the by-target query immediately after Follow is called.
func TestListFollowsByTarget_AppearsAfterFollow(t *testing.T) {
	s := NewService(NewDalgoStore(dalgo2memory.NewDB()))
	ctx := context.Background()

	// Follow team-1 from two accounts.
	if err := s.Follow(ctx, "acc-1", FollowTeam, "team-1"); err != nil {
		t.Fatalf("follow acc-1: %v", err)
	}
	if err := s.Follow(ctx, "acc-2", FollowTeam, "team-1"); err != nil {
		t.Fatalf("follow acc-2: %v", err)
	}
	// Also follow a different target — must NOT appear.
	if err := s.Follow(ctx, "acc-1", FollowPlayer, "player-99"); err != nil {
		t.Fatalf("follow player: %v", err)
	}

	edges, err := s.ListFollowsByTarget(ctx, FollowTeam, "team-1")
	if err != nil {
		t.Fatalf("ListFollowsByTarget: %v", err)
	}
	if len(edges) != 2 {
		t.Fatalf("expected 2 edges for team-1, got %d: %+v", len(edges), edges)
	}
	accounts := map[string]bool{}
	for _, e := range edges {
		accounts[e.AccountID] = true
	}
	if !accounts["acc-1"] || !accounts["acc-2"] {
		t.Errorf("missing expected accounts; got %+v", accounts)
	}
}

// TestListFollowsByTarget_GoneAfterUnfollow verifies that after an account
// unfollows, it no longer appears in by-target results.
// Note: Unfollow is not yet a Service method; we test via DeleteFollow on the
// store directly using the follow key helper.
func TestListFollowsByTarget_GoneAfterUnfollow(t *testing.T) {
	db := dalgo2memory.NewDB()
	store := NewDalgoStore(db)
	s := NewService(store)
	ctx := context.Background()

	if err := s.Follow(ctx, "acc-del", FollowTeam, "team-del"); err != nil {
		t.Fatalf("follow: %v", err)
	}
	edges, _ := s.ListFollowsByTarget(ctx, FollowTeam, "team-del")
	if len(edges) != 1 {
		t.Fatalf("expected 1 before unfollow, got %d", len(edges))
	}

	// Unfollow by overwriting PutFollow with handle = nil then... actually
	// the store has no DeleteFollow yet; we test by calling Unfollow service method.
	if err := s.Unfollow(ctx, "acc-del", FollowTeam, "team-del"); err != nil {
		t.Fatalf("Unfollow: %v", err)
	}
	edges2, err := s.ListFollowsByTarget(ctx, FollowTeam, "team-del")
	if err != nil {
		t.Fatalf("ListFollowsByTarget after unfollow: %v", err)
	}
	if len(edges2) != 0 {
		t.Errorf("expected 0 after unfollow, got %d: %+v", len(edges2), edges2)
	}
}

// TestListFollowsByTarget_HandlelessEdgesIncluded verifies that edges WITHOUT
// a NotificationHandle are still returned (caller decides to skip them).
func TestListFollowsByTarget_HandlelessEdgesIncluded(t *testing.T) {
	s := NewService(NewDalgoStore(dalgo2memory.NewDB()))
	ctx := context.Background()

	// Web-only follow (no handle).
	if err := s.Follow(ctx, "acc-web", FollowTeam, "team-2"); err != nil {
		t.Fatalf("follow: %v", err)
	}
	// Follow with handle.
	handle := &FollowNotificationHandle{Platform: "telegram", ChatID: "111"}
	if err := s.SetFollowNotificationHandle(ctx, "acc-web", FollowTeam, "team-2", handle); err != nil {
		t.Fatalf("set handle: %v", err)
	}
	if err := s.Follow(ctx, "acc-chat", FollowTeam, "team-2"); err != nil {
		t.Fatalf("follow acc-chat: %v", err)
	}
	if err := s.SetFollowNotificationHandle(ctx, "acc-chat", FollowTeam, "team-2",
		&FollowNotificationHandle{Platform: "telegram", ChatID: "222"}); err != nil {
		t.Fatalf("set handle acc-chat: %v", err)
	}

	edges, err := s.ListFollowsByTarget(ctx, FollowTeam, "team-2")
	if err != nil {
		t.Fatalf("ListFollowsByTarget: %v", err)
	}
	// Both edges (with and without handle) are returned; caller filters.
	if len(edges) != 2 {
		t.Fatalf("expected 2, got %d: %+v", len(edges), edges)
	}
}

// TestListFollowsByTarget_UnconfiguredStore verifies graceful nil return.
func TestListFollowsByTarget_UnconfiguredStore(t *testing.T) {
	s := NewService(errStore{})
	edges, err := s.ListFollowsByTarget(context.Background(), FollowTeam, "t")
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}
	if edges != nil {
		t.Errorf("expected nil edges, got %+v", edges)
	}
}
```

- [ ] **Step 2: Run the tests to confirm they fail**

```bash
cd /home/ai/projects/sneat-co/gameboard/backend
go test ./gameboard/... 2>&1 | tail -20
```
Expected: compilation error — `s.ListFollowsByTarget` undefined, `s.Unfollow` undefined.

- [ ] **Step 3: Add `FollowsByTargetStore`, `ListFollowsByTarget`, and `Unfollow` to `follow.go`**

In `/home/ai/projects/sneat-co/gameboard/backend/gameboard/follow.go`, after the existing `FollowStore` interface, add:

```go
// FollowsByTargetStore extends FollowStore with a by-target reverse query.
// The dalgoStore implements this with a WhereField query over the follows
// collection (same approach as ListGroupBindings). All edges are returned;
// callers filter handle-less edges if they only want chat-deliverable ones.
type FollowsByTargetStore interface {
	FollowStore
	ListFollowsByTarget(ctx context.Context, targetType FollowTargetType, targetID string) ([]FollowEdge, error)
	DeleteFollow(ctx context.Context, e FollowEdge) error
}
```

After the existing `ListFollows` method on `dalgoStore`, add:

```go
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
```

- [ ] **Step 4: Add `followsByTarget` field to `Service` and wire in `NewService`**

In `/home/ai/projects/sneat-co/gameboard/backend/gameboard/service.go`, in the `Service` struct, add after the `follows` field:

```go
	followsByTarget FollowsByTargetStore // optional; set when store implements FollowsByTargetStore
```

In `NewService`, after the `if fs, ok := store.(FollowStore); ok {` block, add:

```go
	if fbs, ok := store.(FollowsByTargetStore); ok {
		s.followsByTarget = fbs
	}
```

- [ ] **Step 5: Add `ListFollowsByTarget` and `Unfollow` to `Service` in `follow.go`**

At the bottom of `follow.go`, add:

```go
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
```

- [ ] **Step 6: Run tests**

```bash
cd /home/ai/projects/sneat-co/gameboard/backend
go fmt ./gameboard/...
go test -cover ./gameboard/... 2>&1
```
Expected output (all pass, coverage ≥ 86.3%):
```
ok  github.com/sneat-co/gameboard/backend/gameboard  coverage: XX.X% of statements
ok  github.com/sneat-co/gameboard/backend/gameboard/chatdelivery  coverage: 91.7% of statements
```

- [ ] **Step 7: Commit**

```bash
cd /home/ai/projects/sneat-co/gameboard
git add backend/gameboard/follow.go backend/gameboard/follow_test.go backend/gameboard/service.go
git commit -m "feat(follow): add ListFollowsByTarget + Unfollow to FollowStore and Service"
```

---

## Task 2: gameboard/backend — `FollowTarget` in `GameNotification` + populate from GameRecord

**Files:**
- Modify: `gameboard/backend/gameboard/notification.go`
- Modify: `gameboard/backend/gameboard/service.go`
- Modify: `gameboard/backend/gameboard/notification_test.go`

**Interfaces:**
- Produces: `FollowTarget{TargetType FollowTargetType; TargetID string}` type.
- Produces: `GameNotification.Targets []FollowTarget` field (additive, omitempty).
- `emitTransition` and `UpdateGameSettings` populate `Targets` from `GameRecord.Home.SpaceID` + `Away.SpaceID` (when non-nil) as `FollowTeam` entries. The `GameID` itself maps to `FollowGame`. All three target types are included so followers of game, home-team, or away-team all get notified.

**Design decision:** Include `FollowGame` (the game itself) + `FollowTeam` for each side whose `SpaceID` is non-nil. The notification emitter iterates `Targets` and calls `ListFollowsByTarget` once per target. Targets with no SpaceID are omitted (ad-hoc names have no followers by team).

- [ ] **Step 1: Write the failing test**

In `gameboard/backend/gameboard/notification_test.go`, add:

```go
// TestTransitionDetector_NotificationTargets verifies that when a game
// transitions to live, the emitted GameNotification contains at least one
// FollowTarget for the game itself (FollowGame).
func TestTransitionDetector_NotificationTargets(t *testing.T) {
	cap := &captureEmitter{}
	s := newSvcWithEmitter(cap)
	ctx := context.Background()

	_, err := s.Append(ctx, "g-target-test", et.Event{
		EventID: "e-live", Type: et.EventStatus, Source: et.SourceTimekeeper,
		WallClockMs: 1, Status: et.StatusLive,
	})
	if err != nil {
		t.Fatalf("append live: %v", err)
	}
	if len(cap.emitted) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(cap.emitted))
	}
	n := cap.emitted[0]
	if len(n.Targets) == 0 {
		t.Fatal("expected at least one FollowTarget in notification")
	}
	// The game target must always be included.
	foundGame := false
	for _, tgt := range n.Targets {
		if tgt.TargetType == FollowGame && tgt.TargetID == "g-target-test" {
			foundGame = true
		}
	}
	if !foundGame {
		t.Errorf("expected FollowGame target with id g-target-test in %+v", n.Targets)
	}
}

// TestUpdateGameSettings_NotificationTargets verifies that a scheduled
// notification also carries the game target.
func TestUpdateGameSettings_NotificationTargets(t *testing.T) {
	cap := &captureEmitter{}
	s := NewService(NewDalgoStore(dalgo2memory.NewDB()), WithNotificationEmitter(cap))
	ctx := context.Background()

	spaceID := "space-home-1"
	g, err := s.CreateGame(ctx, "organizer-1",
		et.Side{Name: "Home", SpaceID: &spaceID},
		et.Side{Name: "Away"},
		0,
	)
	if err != nil {
		t.Fatalf("create game: %v", err)
	}

	newMs := time.Now().Add(2 * time.Hour).UnixMilli()
	_, err = s.UpdateGameSettings(ctx, g.GameID, "organizer-1", &newMs, nil)
	if err != nil {
		t.Fatalf("update game: %v", err)
	}

	if len(cap.emitted) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(cap.emitted))
	}
	n := cap.emitted[0]
	if len(n.Targets) < 2 {
		t.Fatalf("expected at least 2 targets (game + home team), got %d: %+v", len(n.Targets), n.Targets)
	}
	foundGame, foundTeam := false, false
	for _, tgt := range n.Targets {
		if tgt.TargetType == FollowGame && tgt.TargetID == g.GameID {
			foundGame = true
		}
		if tgt.TargetType == FollowTeam && tgt.TargetID == spaceID {
			foundTeam = true
		}
	}
	if !foundGame {
		t.Errorf("FollowGame target missing in %+v", n.Targets)
	}
	if !foundTeam {
		t.Errorf("FollowTeam target for home space missing in %+v", n.Targets)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd /home/ai/projects/sneat-co/gameboard/backend
go test ./gameboard/... 2>&1 | tail -10
```
Expected: compile error — `FollowTarget` undefined, `n.Targets` undefined.

- [ ] **Step 3: Add `FollowTarget` type and `Targets` field to `notification.go`**

In `/home/ai/projects/sneat-co/gameboard/backend/gameboard/notification.go`, add after the `notificationKey` function:

```go
// FollowTarget identifies a single follow target (game, team, or player) that
// a GameNotification should be fanned out to. The emitter calls
// ListFollowsByTarget once per entry and ListGroupBindings once per entry.
//
// Targets is populated by emitTransition and UpdateGameSettings from the
// GameRecord: always includes FollowGame (the game itself), plus FollowTeam
// for each side whose SpaceID is non-nil (ad-hoc sides have no team followers).
type FollowTarget struct {
	TargetType FollowTargetType `json:"targetType"`
	TargetID   string           `json:"targetID"`
}
```

Add `Targets []FollowTarget` to `GameNotification` struct, after the `PublicState` field:

```go
	// Targets are the follow targets (game + team sides) to fan out to.
	// The emitter iterates these and calls ListFollowsByTarget + ListGroupBindings
	// for each. Always includes at least FollowGame; includes FollowTeam for each
	// side whose SpaceID is non-nil.
	Targets []FollowTarget `json:"targets,omitempty"`
```

Add a helper `gameTargets` that builds the target slice from a `GameRecord`:

```go
// gameTargets builds the FollowTarget slice for a game's notification:
//   - FollowGame for the game itself (always included).
//   - FollowTeam for Home.SpaceID if non-nil.
//   - FollowTeam for Away.SpaceID if non-nil.
func gameTargets(gameID string, g GameRecord) []FollowTarget {
	targets := []FollowTarget{{TargetType: FollowGame, TargetID: gameID}}
	if g.Home.SpaceID != nil && *g.Home.SpaceID != "" {
		targets = append(targets, FollowTarget{TargetType: FollowTeam, TargetID: *g.Home.SpaceID})
	}
	if g.Away.SpaceID != nil && *g.Away.SpaceID != "" {
		targets = append(targets, FollowTarget{TargetType: FollowTeam, TargetID: *g.Away.SpaceID})
	}
	return targets
}
```

- [ ] **Step 4: Update `emitTransition` in `service.go` to accept + populate targets**

`emitTransition` currently only receives `gameID`, `priorStatus`, and `post`. It needs the `GameRecord` to compute targets. Update its signature and the call sites.

In `/home/ai/projects/sneat-co/gameboard/backend/gameboard/service.go`, change `emitTransition` signature:

```go
// emitTransition detects a lifecycle kind change and emits a notification.
// g is the GameRecord used to derive follow targets (team SpaceIDs).
// Best-effort: errors are silently discarded (mirrors composeIfMounted).
func (s *Service) emitTransition(ctx context.Context, g GameRecord, priorStatus et.GameStatus, post et.State) {
	var kind NotificationKind
	switch {
	case priorStatus != et.StatusLive && post.Status == et.StatusLive:
		kind = NotificationKindLive
	case post.Status == et.StatusFinal && priorStatus != et.StatusFinal:
		kind = NotificationKindFinal
	default:
		return
	}
	n := GameNotification{
		GameID:      g.GameID,
		Kind:        kind,
		At:          time.Now(),
		Key:         notificationKey(g.GameID, kind),
		PublicState: post,
		Targets:     gameTargets(g.GameID, g),
	}
	_ = s.notificationEmitter.Emit(ctx, n) // best-effort
}
```

In `Append`, the `emitTransition` call currently passes `gameID string`. The `Append` method does not load the `GameRecord`; to avoid a new DB read in the hot path, pass a minimal `GameRecord` with just `GameID` (teams have no SpaceID in the Append path because Append doesn't know team context). Instead, load the game record only when `s.games != nil`. Update the call in `Append`:

```go
	// Transition detection: only status events can change lifecycle kind.
	if e.Type == et.EventStatus {
		raw, err := s.store.List(ctx, gameID)
		if err == nil {
			postFold := et.Fold(raw)
			// Load the game record to populate team targets (best-effort; if not available,
			// use a minimal record with only GameID so FollowGame target is still included).
			gr := GameRecord{GameID: gameID}
			if s.games != nil {
				if loaded, loadErr := s.games.GetGame(ctx, gameID); loadErr == nil {
					gr = loaded
				}
			}
			s.emitTransition(ctx, gr, preFold.Status, postFold)
		}
	}
```

In `UpdateGameSettings`, update the `emitTransition` call:

```go
	if scheduleChanged && g.Status == et.StatusScheduled {
		n := GameNotification{
			GameID:  gameID,
			Kind:    NotificationKindScheduled,
			At:      time.Now(),
			Key:     notificationKey(gameID, NotificationKindScheduled),
			Targets: gameTargets(gameID, g),
		}
		_ = s.notificationEmitter.Emit(ctx, n) // best-effort
	}
```

- [ ] **Step 5: Run tests**

```bash
cd /home/ai/projects/sneat-co/gameboard/backend
go fmt ./gameboard/...
go test -cover ./gameboard/... 2>&1
```
Expected: all pass, coverage ≥ 86.3%.

- [ ] **Step 6: Build check**

```bash
cd /home/ai/projects/sneat-co/gameboard/backend
go build ./... 2>&1
```
Expected: no errors.

- [ ] **Step 7: Commit**

```bash
cd /home/ai/projects/sneat-co/gameboard
git add backend/gameboard/notification.go backend/gameboard/notification_test.go backend/gameboard/service.go
git commit -m "feat(notification): add FollowTarget + Targets slice to GameNotification; populate from GameRecord"
```

- [ ] **Step 8: Pull + Tag + Push**

```bash
cd /home/ai/projects/sneat-co/gameboard
git pull --rebase origin main
git tag backend/v0.4.0
git push origin main
git push origin backend/v0.4.0
```

---

## Task 3: sneat-bots — Extend `GameboardService` interface with `ListFollowsByTarget`

**Files:**
- Modify: `pkg/bots/botprofiles/gameboardlivebot/cmds4gameboardlivebot/deps.go`

**Interfaces:**
- Produces: `GameboardService` gains `ListFollowsByTarget(ctx, targetType, targetID) ([]gameboard.FollowEdge, error)`.

Note: `ListGroupBindings` already exists on `GameboardService`. No change needed for that.

- [ ] **Step 1: Write the failing test**

This is an interface-only change; the failure will appear when `adapter_test.go` uses a `fakeGameboardService` that doesn't implement the new method. We write the fake first, then the test in the next task. For this task, just add the method to the interface.

- [ ] **Step 2: Add `ListFollowsByTarget` to `GameboardService` interface**

In `/home/ai/projects/sneat-co/sneat-bots/pkg/bots/botprofiles/gameboardlivebot/cmds4gameboardlivebot/deps.go`, add after `RemoveGroupBinding`:

```go
	// ListFollowsByTarget returns all follow edges for a given target across
	// all accounts. Returns nil, nil when the by-target store is not configured.
	// Edges without a NotificationHandle are included; the caller skips them.
	ListFollowsByTarget(ctx context.Context, targetType gameboard.FollowTargetType, targetID string) ([]gameboard.FollowEdge, error)
```

- [ ] **Step 3: Bump gameboard/backend dep to v0.4.0 in go.mod**

```bash
cd /home/ai/projects/sneat-co/sneat-bots
go get github.com/sneat-co/gameboard/backend@v0.4.0
go mod tidy
```

- [ ] **Step 4: Build check**

```bash
cd /home/ai/projects/sneat-co/sneat-bots
go fmt ./pkg/bots/botprofiles/gameboardlivebot/...
go build ./pkg/bots/botprofiles/gameboardlivebot/... 2>&1
```

If any existing test fake (`fakeGameboardService` or similar) breaks because it doesn't implement the new interface method, add the stub `ListFollowsByTarget` to that fake returning `nil, nil`.

- [ ] **Step 5: Run tests**

```bash
cd /home/ai/projects/sneat-co/sneat-bots
go test ./pkg/bots/botprofiles/gameboardlivebot/... 2>&1
```
Expected: all pass.

- [ ] **Step 6: Commit**

```bash
cd /home/ai/projects/sneat-co/sneat-bots
git add pkg/bots/botprofiles/gameboardlivebot/cmds4gameboardlivebot/deps.go go.mod go.sum
git commit -m "feat(gameboardlivebot): add ListFollowsByTarget to GameboardService; bump gameboard dep to v0.4.0"
```

---

## Task 4: sneat-bots — Implement `NotificationEmitterAdapter.Emit`

**Files:**
- Modify: `pkg/bots/botprofiles/gameboardlivebot/adapter.go`
- Modify: `pkg/bots/botprofiles/gameboardlivebot/adapter_test.go`

**Interfaces:**
- Consumes: `gameboard.GameNotification.Targets []gameboard.FollowTarget` (from Task 2).
- Consumes: `cmds4gameboardlivebot.GameboardService.ListFollowsByTarget` (from Task 3).
- Consumes: `cmds4gameboardlivebot.GameboardService.ListGroupBindings`.
- Consumes: `chatdelivery.RenderGameNotification(n, gameID) ChatMessage`.
- Consumes: `TelegramAdapter.DeliverNotification` and `TelegramAdapter.PostToGroup`.

**Fan-out strategy:**
1. `msg := chatdelivery.RenderGameNotification(n, n.GameID)` — render once.
2. Per-dedup map `delivered := map[string]bool{}` keyed by `handle.Platform + ":" + handle.ChatID` to prevent double-delivery within one call (same follower reachable via multiple targets).
3. For each `target` in `n.Targets`:
   a. `edges, err := e.service.ListFollowsByTarget(ctx, target.TargetType, target.TargetID)` — skip handle-less edges.
   b. For each edge with `NotificationHandle` not nil AND not already delivered: call `e.adapter.DeliverNotification`; record in `delivered`; collect error.
   c. `bindings, err := e.service.ListGroupBindings(ctx, target.TargetType, target.TargetID)` — for each binding: call `e.adapter.PostToGroup`; collect error.
4. Return the first collected error (or a joined error using `errors.Join` if available in Go 1.25; otherwise return the first non-nil).

**Note on cross-call dedup:** The notification `Key` exists for cross-call dedup (e.g. replay), but that is the platform notificator's job. Within a single `Emit` call we dedup only to handle the same follower appearing via multiple targets.

- [ ] **Step 1: Write the failing tests**

In `/home/ai/projects/sneat-co/sneat-bots/pkg/bots/botprofiles/gameboardlivebot/adapter_test.go`, add after existing tests:

```go
// fakeGameboardService implements cmds4gameboardlivebot.GameboardService for
// tests. All unneeded methods return zero values.
type fakeGameboardService struct {
	followsByTarget map[string][]gameboard.FollowEdge      // key: "targetType:targetID"
	groupBindings   map[string][]gameboard.GroupBinding     // key: "targetType:targetID"
	followErr       error
	bindingErr      error
}

func (f *fakeGameboardService) Follow(_ context.Context, _ string, _ gameboard.FollowTargetType, _ string) error {
	return nil
}
func (f *fakeGameboardService) SetFollowNotificationHandle(_ context.Context, _ string, _ gameboard.FollowTargetType, _ string, _ *gameboard.FollowNotificationHandle) error {
	return nil
}
func (f *fakeGameboardService) Follows(_ context.Context, _ string) ([]gameboard.FollowEdge, error) {
	return nil, nil
}
func (f *fakeGameboardService) PutGroupBinding(_ context.Context, _ gameboard.GroupBinding) error {
	return nil
}
func (f *fakeGameboardService) RemoveGroupBinding(_ context.Context, _ string) error {
	return nil
}
func (f *fakeGameboardService) ListFollowsByTarget(_ context.Context, targetType gameboard.FollowTargetType, targetID string) ([]gameboard.FollowEdge, error) {
	if f.followErr != nil {
		return nil, f.followErr
	}
	key := string(targetType) + ":" + targetID
	return f.followsByTarget[key], nil
}
func (f *fakeGameboardService) ListGroupBindings(_ context.Context, targetType gameboard.FollowTargetType, targetID string) ([]gameboard.GroupBinding, error) {
	if f.bindingErr != nil {
		return nil, f.bindingErr
	}
	key := string(targetType) + ":" + targetID
	return f.groupBindings[key], nil
}

func makeEmitterAdapter(sender *fakeMessageSender, svc *fakeGameboardService) *NotificationEmitterAdapter {
	adapter := NewTelegramAdapter(sender)
	return NewNotificationEmitterAdapter(adapter, svc)
}

func liveNotification(gameID string) gameboard.GameNotification {
	return gameboard.GameNotification{
		GameID: gameID,
		Kind:   gameboard.NotificationKindLive,
		Key:    gameID + ":live",
		Targets: []gameboard.FollowTarget{
			{TargetType: gameboard.FollowGame, TargetID: gameID},
		},
	}
}

// TestEmit_MultiplFollowersFanOut verifies that Emit delivers to all followers
// with a NotificationHandle for the notification's targets.
func TestEmit_MultiFollowersFanOut(t *testing.T) {
	sender := &fakeMessageSender{}
	svc := &fakeGameboardService{
		followsByTarget: map[string][]gameboard.FollowEdge{
			"game:g1": {
				{AccountID: "acc-1", TargetType: gameboard.FollowGame, TargetID: "g1",
					NotificationHandle: &gameboard.FollowNotificationHandle{Platform: "telegram", ChatID: "111"}},
				{AccountID: "acc-2", TargetType: gameboard.FollowGame, TargetID: "g1",
					NotificationHandle: &gameboard.FollowNotificationHandle{Platform: "telegram", ChatID: "222"}},
			},
		},
		groupBindings: map[string][]gameboard.GroupBinding{},
	}
	emitter := makeEmitterAdapter(sender, svc)

	if err := emitter.Emit(context.Background(), liveNotification("g1")); err != nil {
		t.Fatalf("Emit returned error: %v", err)
	}
	if len(sender.sends) != 2 {
		t.Errorf("expected 2 sends (one per follower), got %d", len(sender.sends))
	}
}

// TestEmit_HandlelessFollowersSkipped verifies that followers without a
// NotificationHandle are silently skipped (web-only followers).
func TestEmit_HandlelessFollowersSkipped(t *testing.T) {
	sender := &fakeMessageSender{}
	svc := &fakeGameboardService{
		followsByTarget: map[string][]gameboard.FollowEdge{
			"game:g2": {
				{AccountID: "acc-web", TargetType: gameboard.FollowGame, TargetID: "g2",
					NotificationHandle: nil}, // web-only, no chat handle
				{AccountID: "acc-chat", TargetType: gameboard.FollowGame, TargetID: "g2",
					NotificationHandle: &gameboard.FollowNotificationHandle{Platform: "telegram", ChatID: "333"}},
			},
		},
		groupBindings: map[string][]gameboard.GroupBinding{},
	}
	emitter := makeEmitterAdapter(sender, svc)

	if err := emitter.Emit(context.Background(), liveNotification("g2")); err != nil {
		t.Fatalf("Emit: %v", err)
	}
	if len(sender.sends) != 1 {
		t.Errorf("expected 1 send (chat follower only), got %d", len(sender.sends))
	}
}

// TestEmit_PartialFailureIsolation verifies that a failed send to one follower
// does not stop delivery to subsequent followers.
func TestEmit_PartialFailureIsolation(t *testing.T) {
	callCount := 0
	sender := &fakeMessageSender{}
	// Override SendText to fail on chatID 111, succeed on 222.
	realSends := sender.sends
	_ = realSends
	failSender := &partialFailSender{failChatID: 111}

	svc := &fakeGameboardService{
		followsByTarget: map[string][]gameboard.FollowEdge{
			"game:g3": {
				{AccountID: "acc-fail", TargetType: gameboard.FollowGame, TargetID: "g3",
					NotificationHandle: &gameboard.FollowNotificationHandle{Platform: "telegram", ChatID: "111"}},
				{AccountID: "acc-ok", TargetType: gameboard.FollowGame, TargetID: "g3",
					NotificationHandle: &gameboard.FollowNotificationHandle{Platform: "telegram", ChatID: "222"}},
			},
		},
		groupBindings: map[string][]gameboard.GroupBinding{},
	}
	adapter := NewTelegramAdapter(failSender)
	emitter := NewNotificationEmitterAdapter(adapter, svc)

	// Emit must return an error (from the failed send) but still deliver to acc-ok.
	err := emitter.Emit(context.Background(), liveNotification("g3"))
	// Error is expected because chatID 111 failed.
	if err == nil {
		t.Error("expected non-nil error from partial failure")
	}
	// acc-ok must still receive the notification.
	if failSender.successCount != 1 {
		t.Errorf("expected 1 successful send (to 222), got %d; callCount=%d", failSender.successCount, callCount)
	}
}

// TestEmit_GroupPosting verifies that group bindings receive notifications.
func TestEmit_GroupPosting(t *testing.T) {
	sender := &fakeMessageSender{}
	svc := &fakeGameboardService{
		followsByTarget: map[string][]gameboard.FollowEdge{},
		groupBindings: map[string][]gameboard.GroupBinding{
			"game:g4": {
				{Platform: gameboard.ChatPlatformTelegram, GroupChatID: "-1001111222333",
					TargetType: gameboard.FollowGame, TargetID: "g4"},
			},
		},
	}
	emitter := makeEmitterAdapter(sender, svc)

	if err := emitter.Emit(context.Background(), liveNotification("g4")); err != nil {
		t.Fatalf("Emit: %v", err)
	}
	if len(sender.sends) != 1 {
		t.Errorf("expected 1 group send, got %d", len(sender.sends))
	}
	if sender.sends[0].chatID != -1001111222333 {
		t.Errorf("group chatID: got %d", sender.sends[0].chatID)
	}
}

// TestEmit_DeduplicatesAcrossTargets verifies that the same follower appearing
// via multiple targets (e.g. FollowGame + FollowTeam) is delivered to only once.
func TestEmit_DeduplicatesAcrossTargets(t *testing.T) {
	sender := &fakeMessageSender{}
	svc := &fakeGameboardService{
		followsByTarget: map[string][]gameboard.FollowEdge{
			"game:g5": {
				{AccountID: "acc-dup", TargetType: gameboard.FollowGame, TargetID: "g5",
					NotificationHandle: &gameboard.FollowNotificationHandle{Platform: "telegram", ChatID: "999"}},
			},
			"team:team-home": {
				{AccountID: "acc-dup", TargetType: gameboard.FollowTeam, TargetID: "team-home",
					NotificationHandle: &gameboard.FollowNotificationHandle{Platform: "telegram", ChatID: "999"}},
			},
		},
		groupBindings: map[string][]gameboard.GroupBinding{},
	}
	emitter := makeEmitterAdapter(sender, svc)

	n := gameboard.GameNotification{
		GameID: "g5",
		Kind:   gameboard.NotificationKindLive,
		Key:    "g5:live",
		Targets: []gameboard.FollowTarget{
			{TargetType: gameboard.FollowGame, TargetID: "g5"},
			{TargetType: gameboard.FollowTeam, TargetID: "team-home"},
		},
	}
	if err := emitter.Emit(context.Background(), n); err != nil {
		t.Fatalf("Emit: %v", err)
	}
	if len(sender.sends) != 1 {
		t.Errorf("expected 1 send (dedup should prevent double delivery), got %d", len(sender.sends))
	}
}

// TestEmit_NoTargets verifies that an empty Targets list results in no sends.
func TestEmit_NoTargets(t *testing.T) {
	sender := &fakeMessageSender{}
	svc := &fakeGameboardService{
		followsByTarget: map[string][]gameboard.FollowEdge{},
		groupBindings:   map[string][]gameboard.GroupBinding{},
	}
	emitter := makeEmitterAdapter(sender, svc)

	n := gameboard.GameNotification{
		GameID:  "g6",
		Kind:    gameboard.NotificationKindLive,
		Key:     "g6:live",
		Targets: nil, // no targets
	}
	if err := emitter.Emit(context.Background(), n); err != nil {
		t.Fatalf("Emit with no targets should return nil: %v", err)
	}
	if len(sender.sends) != 0 {
		t.Errorf("expected 0 sends for empty targets, got %d", len(sender.sends))
	}
}

// partialFailSender succeeds on all chatIDs except failChatID.
type partialFailSender struct {
	failChatID   int64
	successCount int
}

func (p *partialFailSender) SendText(_ context.Context, chatID int64, _, _ string) error {
	if chatID == p.failChatID {
		return fmt.Errorf("simulated send failure for chatID %d", chatID)
	}
	p.successCount++
	return nil
}
```

- [ ] **Step 2: Run tests to confirm they fail**

```bash
cd /home/ai/projects/sneat-co/sneat-bots
go test ./pkg/bots/botprofiles/gameboardlivebot/... 2>&1 | tail -20
```
Expected: compile errors (missing types, `FollowTarget` not in gameboard package yet if dep not bumped) OR test failures from `Emit` returning nil instead of fanning out.

- [ ] **Step 3: Implement `NotificationEmitterAdapter.Emit`**

Replace the `Emit` stub in `/home/ai/projects/sneat-co/sneat-bots/pkg/bots/botprofiles/gameboardlivebot/adapter.go`:

```go
// Emit implements gameboard.NotificationEmitter. It fans out a GameNotification
// to all followers and group bindings for each FollowTarget in n.Targets.
//
// Fan-out:
//   - For each target: ListFollowsByTarget → DeliverNotification per handle.
//   - For each target: ListGroupBindings → PostToGroup per binding.
//
// Best-effort per handle/group: one failure does not stop the rest. All errors
// are aggregated and returned (the gameboard service treats Emit errors as non-fatal).
//
// Within-call dedup: a follower reached via multiple targets (e.g. FollowGame +
// FollowTeam) is delivered to only once. The dedup key is "platform:chatID".
// Cross-call dedup is the platform notificator's job (n.Key exists for that).
func (e *NotificationEmitterAdapter) Emit(ctx context.Context, n gameboard.GameNotification) error {
	if len(n.Targets) == 0 {
		return nil
	}
	msg := chatdelivery.RenderGameNotification(n, n.GameID)
	delivered := make(map[string]bool) // dedup key: platform:chatID
	var errs []error

	for _, target := range n.Targets {
		// Fan out to direct-message followers.
		edges, err := e.service.ListFollowsByTarget(ctx, target.TargetType, target.TargetID)
		if err != nil {
			errs = append(errs, fmt.Errorf("ListFollowsByTarget(%s/%s): %w", target.TargetType, target.TargetID, err))
		}
		for _, edge := range edges {
			if edge.NotificationHandle == nil {
				continue // web-only follower — no chat delivery
			}
			h := edge.NotificationHandle
			dedupKey := h.Platform + ":" + h.ChatID
			if delivered[dedupKey] {
				continue // same handle already delivered via another target
			}
			handle := chatdelivery.NotificationHandle{
				Platform: chatdelivery.Platform(h.Platform),
				ChatID:   h.ChatID,
			}
			if deliverErr := e.adapter.DeliverNotification(ctx, handle, msg); deliverErr != nil {
				errs = append(errs, fmt.Errorf("DeliverNotification(chatID=%s): %w", h.ChatID, deliverErr))
			} else {
				delivered[dedupKey] = true
			}
		}

		// Fan out to group bindings.
		bindings, err := e.service.ListGroupBindings(ctx, target.TargetType, target.TargetID)
		if err != nil {
			errs = append(errs, fmt.Errorf("ListGroupBindings(%s/%s): %w", target.TargetType, target.TargetID, err))
		}
		for _, b := range bindings {
			binding := chatdelivery.GroupBinding{
				Platform:    chatdelivery.Platform(b.Platform),
				GroupChatID: b.GroupChatID,
				TargetType:  b.TargetType,
				TargetID:    b.TargetID,
				CreatedBy:   b.CreatedBy,
				CreatedAt:   b.CreatedAt,
			}
			if postErr := e.adapter.PostToGroup(ctx, binding, msg); postErr != nil {
				errs = append(errs, fmt.Errorf("PostToGroup(groupChatID=%s): %w", b.GroupChatID, postErr))
			}
		}
	}
	return errors.Join(errs...)
}
```

Also add `"errors"` to the import block in `adapter.go` if not already present.

- [ ] **Step 4: Run tests**

```bash
cd /home/ai/projects/sneat-co/sneat-bots
go fmt ./pkg/bots/botprofiles/gameboardlivebot/...
go test -cover ./pkg/bots/botprofiles/gameboardlivebot/... 2>&1
```
Expected: all pass, coverage significantly higher than 25.4%.

- [ ] **Step 5: Build check**

```bash
cd /home/ai/projects/sneat-co/sneat-bots
go build ./... 2>&1
```

- [ ] **Step 6: Lint check**

```bash
cd /home/ai/projects/sneat-co/sneat-bots
golangci-lint run ./pkg/bots/botprofiles/gameboardlivebot/... 2>&1 | head -30
```
Fix any lint issues.

- [ ] **Step 7: Commit**

```bash
cd /home/ai/projects/sneat-co/sneat-bots
git add pkg/bots/botprofiles/gameboardlivebot/adapter.go pkg/bots/botprofiles/gameboardlivebot/adapter_test.go
git commit -m "feat(gameboardlivebot): implement NotificationEmitterAdapter.Emit fan-out"
```

- [ ] **Step 8: Pull + Push**

```bash
cd /home/ai/projects/sneat-co/sneat-bots
git pull --rebase origin main
git push origin main
```
If push races, rebase and retry.

---

## Self-Review

**Spec coverage check:**

| Requirement | Task |
|---|---|
| `ListFollowsByTarget(ctx, targetType, targetID) ([]FollowEdge, error)` | Task 1 |
| follow→appears in by-target; unfollow→gone | Task 1 (TestListFollowsByTarget_AppearsAfterFollow, TestListFollowsByTarget_GoneAfterUnfollow) |
| handle-less follows: returned from store, filtered in caller | Task 1 + Task 4 (TestEmit_HandlelessFollowersSkipped) |
| `GameNotification` carries followed-target identity | Task 2 (Targets field + gameTargets helper) |
| `NotificationEmitterAdapter.Emit` implements fan-out | Task 4 |
| Multi-follower fan-out | Task 4 (TestEmit_MultiFollowersFanOut) |
| Partial failure isolation | Task 4 (TestEmit_PartialFailureIsolation) |
| Group posting | Task 4 (TestEmit_GroupPosting) |
| Handle-less follows skipped | Task 4 (TestEmit_HandlelessFollowersSkipped) |
| Dedup per (Key, handle) within call | Task 4 (TestEmit_DeduplicatesAcrossTargets) |
| Bump gameboard dep to v0.4.0 (no replaces) | Task 3 |
| fmt/vet/build/lint green | All tasks |
| Tag backend/v0.4.0 | Task 2 Step 8 |
| Do not touch .github/ | Global constraint |

**Placeholder scan:** No TBDs, all test code is explicit.

**Type consistency:**
- `FollowTarget.TargetType` is `FollowTargetType` (same type used everywhere).
- `FollowTarget.TargetID` is `string` (same as all other target ID fields).
- `gameboard.GameNotification.Targets []FollowTarget` — matches what `Emit` iterates.
- `GameboardService.ListFollowsByTarget` returns `[]gameboard.FollowEdge` — matches what `Emit` iterates.
- `FollowsByTargetStore` embedded `FollowStore` — `NewService` casts to `FollowsByTargetStore` (superset of `FollowStore`); existing `follows` field still set separately because `FollowStore` is the base interface.

**Gap: `FollowsByTargetStore` vs `FollowStore` in `NewService`**

The `dalgoStore` implements both `FollowStore` and `FollowsByTargetStore` (the latter embeds the former). In `NewService`, both `fs, ok := store.(FollowStore)` and `fbs, ok := store.(FollowsByTargetStore)` will succeed for `dalgoStore`. That's correct — `s.follows` and `s.followsByTarget` will both be set. The `Unfollow` service method checks `s.followsByTarget`; `Follow` checks `s.follows`. This is intentional because `errStore{}` in tests implements only `EventStore`, so neither cast succeeds — graceful nil returns verified by `TestListFollowsByTarget_UnconfiguredStore`.
