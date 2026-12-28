---
format: https://specscore.org/plan-specification
status: Implemented
---
# Plan: Verify the Hextlers reservation window

**Status:** Implemented
**Source Feature:** hextlers-test-reservations
**Date:** 2026-12-28
**Owner:** alex

## Summary

A host confirms 300 Stars for a private game. A slow database commit or lost reply must never turn a stale selection into permission to charge. Before adding any provider call, test the actual Firestore adapter with the two approved Gameboard records and a simulated Paymentus admission. Keep every result private and non-authorizing.

## Approach

Use an opt-in Go conformance test on a fresh loopback Firestore emulator and a synthetic demo project. Reuse Reserve and Lookup. The transaction creates the pending pointer, receipt and admission together. A definite abort leaves none. Discard callback outputs on any error and resolve uncertain outcomes by fresh Lookup. The pending pointer serializes two games for one owner. A retry of the same order recovers its receipt. Timeout or conflict never clears a hold. No new storage or production handler.

The callback clock can predate a stalled commit. After commit or a lost response, verify ownership and the exact reservation in a fresh read-only transaction. Then strongly read the same receipt and compare the entire decoded order and decision. The database read time bounds when the matching receipt was already visible. Require a coherent nonzero timestamp strictly before lobby expiry minus three minutes. Fail closed on errors, mismatches and late observations. The receipt update time shows when the local write landed. It validates chronology but cannot by itself establish a timely observation. The observation gate also requires the read itself to precede cutoff, so a late read never qualifies, even for a timely write. It must leave the evidence intact.

This experiment tests a necessary condition for opening checkout. It cannot authorize issuance, settle funds, prove a debit committed in time or recover a funded start. As the [feature](../features/hextlers-test-reservations/README.md) requires, activation stays blocked until a separate proof shows that spending cannot commit at or after the deadline, even if it stalls after the last callback check. No payment API, production data or changes to shared rules.

## Design review dispositions

- Timing control fixed. Use independent emulator reads of an unrelated absent game to time the committing attempt before and after the wait. Verify the resulting write timestamp. Separately observe a timely write again after cutoff.
- Commit ambiguity fixed. Exercise a definite abort and a deliberately lost acknowledgement. Only the latter should recover a reservation.
- Admission evidence fixed. Stage the simulated admission on the same transaction. Inspect both candidate keys and both receipts.
- Timestamp checks fixed. Require positive acceptance, ordered acceptance, update and read times, exact receipt equality and strict cutoff. Test one instant below, exactly on and after the boundary.
- Isolation fixed. Accept only numeric IPv4 loopback, use fresh synthetic demo projects and check emulator mode.

## Tasks

### Task 1: Reproduce a stalled commit

**Verifies:** hextlers-test-reservations#ac:authority, hextlers-test-reservations#ac:competing, hextlers-test-reservations#ac:atomicity, hextlers-test-reservations#ac:retry, hextlers-test-reservations#ac:observation
**Status:** complete

Exercise fast commit, abort, competing games, identical concurrent orders, lost replies and a callback crossing the cutoff. Hold each contender's first admission until both have read an empty pair. Let retries pass. Give the contenders separate increasing server timestamps. For identical orders, both returned receipts and the stored receipt must agree on exactly one of them, which distinguishes recovery from two independent creations. Rely on the existing hosting unit tests for the full set of authority denials and changed retries. Compare an early positive control with late, missing, changed and exact-boundary evidence. Verify fresh recovery remains possible after the cutoff.

### Task 2: Preserve private access

**Verifies:** hextlers-test-reservations#ac:privacy
**Status:** complete

Run the existing key and policy tests. They check only the local declarations in the privacy criterion. Proof that the effective rules deny clients is outstanding and required before real use. Keep the emulator experiment isolated from cloud clients and credentials.

### Task 3: Recover the private code receipt

**Verifies:** hextlers-test-reservations#ac:code-game
**Status:** complete

Run the `hostingtest` build against an isolated loopback emulator. Bind one code to one private game with an exact owner and frozen attempt. Test both outcomes and unchanged replay timestamps through a second client. Reject competing codes, stale transitions, malformed data and mismatched owners. Confirm an aborted transaction persists nothing. The caller must enforce code exclusivity across different games in the same transaction.

### Task 4: Recover the signed-in host's checkout and game

**Verifies:** hextlers-test-reservations#ac:hosted-pilot
**Status:** complete

A host signs in on a second device after losing a checkout response. Recover the exact pending order, membership and lobby from the existing private pointer and the exact start decision from its per-game receipt. Run the separate `hostingtest,hostedpilot` tests against synthetic identities and a local emulator. Verify that only the test harness can use that emulator, that current ownership is mandatory, and that stale attempts, substitutions and pre-grant reversals cannot create a new authorization. Check lost responses and reversal ordering on two clients. The host must separately verify signed callback, Paymentus and authoritative room behavior.

## Verification

Run the following command from the backend directory with FIRESTORE_EMULATOR_HOST set to an isolated local Firestore emulator on 127.0.0.1 and its port. The test deliberately fails if the emulator is absent. Each case creates a new synthetic demo project. Stop the disposable emulator after the run. Normal test builds omit the experiment.

    go test -mod=readonly -tags firestoretest -race -count=5 -v -run '^TestHosting(ObservationBoundary|Firestore.*)$' ./gameboard

On 2026-12-28 five initial local runs against the Firestore emulator release 1.22.0 passed. A server read after staging placed the transaction before cutoff. A second independent server read held the stalled callback through cutoff. The receipts from those stalls were written 4.552 to 8.384 ms late. Only the timely controls initially qualified. Waiting also disqualified a timely receipt. Recovery left all three records unchanged. Each initial contention run between two games for the same host left one reservation and one simulated admission. Those runs started both contenders together but did not force overlapping empty reads. They predate the barrier and are not measurements of the current contention test.

This is evidence about the local adapter and the test conditions. The observations cannot establish production latency or prevent a later write. An observation after cutoff cannot safely release or cancel a purchase.

### Private receipt evidence

On 2026-12-28 the following backend command passed three times against a temporary loopback Firestore emulator release 1.22.0. All four backend packages reported 100% statement coverage. The emulator process stopped and both loopback endpoints closed.

    go test -mod=readonly -tags hostingtest,firestoretest -race -coverprofile=coverage.out -count=3 -v ./...

The [receipt tests](../../backend/gameboard/code_game_test.go) recovered unchanged records with a second client after a committed transaction. Simultaneous conflicting holds had one winner, as did simultaneous delivery and non-delivery for one game. The race tests start both callers together without forcing an overlap. A failed game retained its terminal receipt while a new attempt used the same reference on a different game. These are isolated storage observations. The tests inject the host's decision and do not verify a payment, membership or actual game start.

### Signed-in TEST storage evidence

On 2026-12-28 the following command passed in the backend directory against a temporary loopback Firestore emulator release 1.22.0. All four backend packages reported 100% statement coverage. The emulator stopped after the run.

    go test -count=1 -tags hostingtest,hostedpilot,firestoretest -run . -race -mod=readonly -coverprofile=.pilot-cover.out ./...

Two independent clients exercised checkout contention, revocation, transaction aborts, an unchanged grant timestamp after a lost reply, and recovery after a later reversal. The private test binding uses synthetic authorization proofs. The public constructor rejected the emulator. These checks cover storage behavior only. Actual signed-in requests, provider callbacks and room outcomes require separate end-to-end verification.

## Deferred AC Coverage

- hextlers-test-reservations#ac:complimentary — The complimentary hosting effort separately verifies the new TEST product integration and its combined deadline, invitation and billing boundaries.

## Open Questions

None at this time.

---
*This document follows the https://specscore.org/plan-specification*
