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

The callback clock can predate a stalled commit. After commit or a lost response, verify ownership and the exact reservation in a fresh read-only transaction. Then strongly read the same receipt and compare the entire decoded order and decision. The database read time bounds when the matching receipt was already visible. Require a coherent nonzero timestamp strictly before lobby expiry minus three minutes. Fail closed on errors, mismatches and late observations. An observation after cutoff cannot tell whether a commit was timely. It must leave the evidence intact.

This experiment tests a necessary condition for opening checkout. It cannot authorize issuance, settle funds, prove a debit committed in time or recover a funded start. A separate atomic deadline guarantee is still required for spending. No payment API, production data or changes to shared rules.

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

Exercise fast commit, abort, competing games, lost replies and a callback crossing the cutoff. Compare an early positive control with late, missing, changed and exact-boundary evidence. Verify fresh recovery remains possible after the cutoff.

### Task 2: Preserve private access

**Verifies:** hextlers-test-reservations#ac:privacy
**Status:** complete

Run the existing key and policy tests. Keep the emulator experiment isolated from cloud clients and credentials.

## Verification

Run the following command from the backend directory with FIRESTORE_EMULATOR_HOST set to an isolated local Firestore emulator on 127.0.0.1 and its port. The test deliberately fails if the emulator is absent. Each case creates a new synthetic demo project. Stop the disposable emulator after the run. Normal test builds omit the experiment.

    go test -mod=readonly -tags firestoretest -race -count=5 -v -run '^TestHosting(ObservationBoundary|Firestore.*)$' ./gameboard

On 2026-12-28 five local runs against the Firestore emulator release 1.22.0 passed. A server read after staging placed the transaction before cutoff. A second independent server read held the stalled callback through cutoff. The receipts from those stalls were written 4.552 to 8.384 ms late. Only the timely controls initially qualified. Waiting also disqualified a timely receipt. Recovery left all three records unchanged. Each race between two games for the same host left one reservation and one simulated admission.

This is evidence about the local adapter and the test conditions. The observations cannot establish production latency or prevent a later write. An observation after cutoff cannot safely release or cancel a purchase.

## Open Questions

How can the eventual spending transaction enforce an exclusive commit deadline even if it stalls after the last callback check?

---
*This document follows the https://specscore.org/plan-specification*
