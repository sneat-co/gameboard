---
format: https://specscore.org/plan-specification
status: Draft
---
# Plan: Verify the Hextlers reservation window

**Status:** Draft
**Source Feature:** hextlers-test-reservations
**Date:** 2026-12-28
**Owner:** alex

## Summary

A host confirms 300 Stars for a private game. A slow database commit or lost reply must never turn a stale selection into permission to charge. Before adding any provider call, test the actual Firestore adapter with the two approved Gameboard records and a simulated Paymentus admission. Keep every result private and non-authorizing.

## Approach

Use an opt-in Go conformance test on a fresh loopback Firestore emulator and a synthetic demo project. Reuse Reserve and Lookup. The transaction creates the pending pointer, receipt and admission together. A failed commit leaves none. The pending pointer serializes two games for one owner. A retry of the same order recovers its receipt. Timeout or conflict never clears a hold. No new storage or production handler.

The callback clock can predate a stalled commit. After commit or a lost response, verify ownership and the exact reservation in a fresh read-only transaction. Then strongly read the same receipt and compare the entire decoded order and decision. The database read time bounds when the matching receipt was already visible. Require a coherent nonzero timestamp strictly before lobby expiry minus three minutes. Fail closed on errors, mismatches and late observations. An observation after cutoff cannot tell whether a commit was timely. It must leave the evidence intact.

This experiment tests a necessary condition for opening checkout. It cannot authorize issuance, settle funds, prove a debit committed in time or recover a funded start. A separate atomic deadline guarantee is still required for spending. No payment API, production data or changes to shared rules.

## Tasks

### Task 1: Reproduce a stalled commit

**Verifies:** hextlers-test-reservations#ac:authority, hextlers-test-reservations#ac:competing, hextlers-test-reservations#ac:atomicity, hextlers-test-reservations#ac:retry
**Status:** in_progress

Exercise fast commit, abort, competing games, lost replies and a callback crossing the cutoff. Compare an early positive control with late, missing, changed and exact-boundary evidence. Verify fresh recovery remains possible after the cutoff.

### Task 2: Preserve private access

**Verifies:** hextlers-test-reservations#ac:privacy
**Status:** in_progress

Run the existing key and policy tests. Keep the emulator experiment isolated from cloud clients and credentials.


## Open Questions

How can the eventual spending transaction enforce an exclusive commit deadline even if it stalls after the last callback check?

---
*This document follows the https://specscore.org/plan-specification*
