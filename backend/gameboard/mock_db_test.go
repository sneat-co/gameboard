package gameboard

import (
	"context"
	"errors"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	et "github.com/sneat-co/sneat-ext-contracts/gameboard/eventtimeline"
)

type mockTx struct {
	dal.ReadwriteTransaction
	setErr         error
	getErr         error
	deleteErr      error
	setCallCount   int
	failOnSetCall  int
	getTokenMapErr error
}

func (m *mockTx) Set(ctx context.Context, rec record.Record) error {
	m.setCallCount++
	if m.failOnSetCall > 0 && m.setCallCount == m.failOnSetCall {
		return errors.New("mockTx set failure on call")
	}
	if m.setErr != nil {
		return m.setErr
	}
	return m.ReadwriteTransaction.Set(ctx, rec)
}

func (m *mockTx) Get(ctx context.Context, rec record.Record) error {
	if m.getTokenMapErr != nil && rec.Key() != nil && rec.Key().Collection() == gameInviteTokensCollection {
		return m.getTokenMapErr
	}
	if m.getErr != nil {
		return m.getErr
	}
	return m.ReadwriteTransaction.Get(ctx, rec)
}

func (m mockTx) Delete(ctx context.Context, key *record.Key) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	return m.ReadwriteTransaction.Delete(ctx, key)
}

type mockReadTx struct {
	dal.ReadTransaction
	getErr error
}

func (m mockReadTx) Get(ctx context.Context, rec record.Record) error {
	if m.getErr != nil {
		return m.getErr
	}
	return m.ReadTransaction.Get(ctx, rec)
}

type mockDB struct {
	dal.DB
	runReadwriteTxErr error
	runReadonlyTxErr  error
	mockTx            *mockTx
	mockReadTx        *mockReadTx
	queryErr          error
}

func (m *mockDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	if m.runReadwriteTxErr != nil {
		return m.runReadwriteTxErr
	}
	return m.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if m.mockTx != nil {
			m.mockTx.ReadwriteTransaction = tx
			return f(ctx, m.mockTx)
		}
		return f(ctx, tx)
	}, options...)
}

func (m *mockDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	if m.runReadonlyTxErr != nil {
		return m.runReadonlyTxErr
	}
	return m.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		if m.mockReadTx != nil {
			m.mockReadTx.ReadTransaction = tx
			return f(ctx, m.mockReadTx)
		}
		return f(ctx, tx)
	}, options...)
}

func (m *mockDB) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if m.queryErr != nil {
		return nil, m.queryErr
	}
	return m.DB.ExecuteQueryToRecordsReader(ctx, query)
}

type mockStore struct {
	appendFunc                        func(ctx context.Context, gameID string, e et.Event) (bool, error)
	listFunc                          func(ctx context.Context, gameID string) ([]et.Event, error)
	createGameFunc                    func(ctx context.Context, g GameRecord) error
	updateGameFunc                    func(ctx context.Context, g GameRecord) error
	getGameFunc                       func(ctx context.Context, gameID string) (GameRecord, error)
	putFollowFunc                     func(ctx context.Context, e FollowEdge) error
	listFollowsFunc                   func(ctx context.Context, accountID string) ([]FollowEdge, error)
	listFollowsByTargetFunc           func(ctx context.Context, targetType FollowTargetType, targetID string) ([]FollowEdge, error)
	deleteFollowFunc                  func(ctx context.Context, e FollowEdge) error
	putGroupBindingFunc               func(ctx context.Context, b GroupBinding) error
	listGroupBindingsFunc             func(ctx context.Context, targetType FollowTargetType, targetID string) ([]GroupBinding, error)
	deleteGroupBindingFunc            func(ctx context.Context, bindingID string) error
	createGameInviteFunc              func(ctx context.Context, g GameInviteRecord) error
	createLinkedGameInviteFunc        func(ctx context.Context, invite GameInviteRecord, live GameRecord) error
	getGameInviteFunc                 func(ctx context.Context, gameInviteID string) (GameInviteRecord, error)
	addRosterPlayerFunc               func(ctx context.Context, gameInviteID string, player RosterPlayer) (GameInviteRecord, error)
	getGameInviteTokenFunc            func(ctx context.Context, token string) (GameInviteToken, error)
	ensureRosterPlayerInviteTokenFunc func(ctx context.Context, gameInviteID, playerID, organizerUID, candidateToken string) (string, error)
	submitRsvpFunc                    func(ctx context.Context, gameInviteID string, rsvp RsvpRecord) (GameInviteRecord, error)
	listGameInvitesByOrganizerFunc    func(ctx context.Context, organizerUID string) ([]GameInviteRecord, error)
	putGameInviteParticipantFunc      func(ctx context.Context, accountID, gameInviteID string) error
	listGameInvitesByParticipantFunc  func(ctx context.Context, accountID string) ([]GameInviteRecord, error)
}

func (m mockStore) Append(ctx context.Context, gameID string, e et.Event) (bool, error) {
	if m.appendFunc != nil {
		return m.appendFunc(ctx, gameID, e)
	}
	return false, nil
}

func (m mockStore) List(ctx context.Context, gameID string) ([]et.Event, error) {
	if m.listFunc != nil {
		return m.listFunc(ctx, gameID)
	}
	return nil, nil
}

func (m mockStore) CreateGame(ctx context.Context, g GameRecord) error {
	if m.createGameFunc != nil {
		return m.createGameFunc(ctx, g)
	}
	return nil
}

func (m mockStore) UpdateGame(ctx context.Context, g GameRecord) error {
	if m.updateGameFunc != nil {
		return m.updateGameFunc(ctx, g)
	}
	return nil
}

func (m mockStore) GetGame(ctx context.Context, gameID string) (GameRecord, error) {
	if m.getGameFunc != nil {
		return m.getGameFunc(ctx, gameID)
	}
	return GameRecord{}, nil
}

func (m mockStore) PutFollow(ctx context.Context, e FollowEdge) error {
	if m.putFollowFunc != nil {
		return m.putFollowFunc(ctx, e)
	}
	return nil
}

func (m mockStore) ListFollows(ctx context.Context, accountID string) ([]FollowEdge, error) {
	if m.listFollowsFunc != nil {
		return m.listFollowsFunc(ctx, accountID)
	}
	return nil, nil
}

func (m mockStore) ListFollowsByTarget(ctx context.Context, targetType FollowTargetType, targetID string) ([]FollowEdge, error) {
	if m.listFollowsByTargetFunc != nil {
		return m.listFollowsByTargetFunc(ctx, targetType, targetID)
	}
	return nil, nil
}

func (m mockStore) DeleteFollow(ctx context.Context, e FollowEdge) error {
	if m.deleteFollowFunc != nil {
		return m.deleteFollowFunc(ctx, e)
	}
	return nil
}

func (m mockStore) PutGroupBinding(ctx context.Context, b GroupBinding) error {
	if m.putGroupBindingFunc != nil {
		return m.putGroupBindingFunc(ctx, b)
	}
	return nil
}

func (m mockStore) ListGroupBindings(ctx context.Context, targetType FollowTargetType, targetID string) ([]GroupBinding, error) {
	if m.listGroupBindingsFunc != nil {
		return m.listGroupBindingsFunc(ctx, targetType, targetID)
	}
	return nil, nil
}

func (m mockStore) DeleteGroupBinding(ctx context.Context, bindingID string) error {
	if m.deleteGroupBindingFunc != nil {
		return m.deleteGroupBindingFunc(ctx, bindingID)
	}
	return nil
}

func (m mockStore) CreateGameInvite(ctx context.Context, g GameInviteRecord) error {
	if m.createGameInviteFunc != nil {
		return m.createGameInviteFunc(ctx, g)
	}
	return nil
}

func (m mockStore) CreateLinkedGameInvite(ctx context.Context, invite GameInviteRecord, live GameRecord) error {
	if m.createLinkedGameInviteFunc != nil {
		return m.createLinkedGameInviteFunc(ctx, invite, live)
	}
	return nil
}

func (m mockStore) GetGameInvite(ctx context.Context, gameInviteID string) (GameInviteRecord, error) {
	if m.getGameInviteFunc != nil {
		return m.getGameInviteFunc(ctx, gameInviteID)
	}
	return GameInviteRecord{}, nil
}

func (m mockStore) AddRosterPlayer(ctx context.Context, gameInviteID string, player RosterPlayer) (GameInviteRecord, error) {
	if m.addRosterPlayerFunc != nil {
		return m.addRosterPlayerFunc(ctx, gameInviteID, player)
	}
	return GameInviteRecord{}, nil
}

func (m mockStore) GetGameInviteToken(ctx context.Context, token string) (GameInviteToken, error) {
	if m.getGameInviteTokenFunc != nil {
		return m.getGameInviteTokenFunc(ctx, token)
	}
	return GameInviteToken{}, nil
}

func (m mockStore) EnsureRosterPlayerInviteToken(ctx context.Context, gameInviteID, playerID, organizerUID, candidateToken string) (string, error) {
	if m.ensureRosterPlayerInviteTokenFunc != nil {
		return m.ensureRosterPlayerInviteTokenFunc(ctx, gameInviteID, playerID, organizerUID, candidateToken)
	}
	return "", nil
}

func (m mockStore) SubmitRsvp(ctx context.Context, gameInviteID string, rsvp RsvpRecord) (GameInviteRecord, error) {
	if m.submitRsvpFunc != nil {
		return m.submitRsvpFunc(ctx, gameInviteID, rsvp)
	}
	return GameInviteRecord{}, nil
}

func (m mockStore) ListGameInvitesByOrganizer(ctx context.Context, organizerUID string) ([]GameInviteRecord, error) {
	if m.listGameInvitesByOrganizerFunc != nil {
		return m.listGameInvitesByOrganizerFunc(ctx, organizerUID)
	}
	return nil, nil
}

func (m mockStore) PutGameInviteParticipant(ctx context.Context, accountID, gameInviteID string) error {
	if m.putGameInviteParticipantFunc != nil {
		return m.putGameInviteParticipantFunc(ctx, accountID, gameInviteID)
	}
	return nil
}

func (m mockStore) ListGameInvitesByParticipant(ctx context.Context, accountID string) ([]GameInviteRecord, error) {
	if m.listGameInvitesByParticipantFunc != nil {
		return m.listGameInvitesByParticipantFunc(ctx, accountID)
	}
	return nil, nil
}
