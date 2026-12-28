---
format: https://specscore.org/feature-specification
status: Draft
---

# Feature: Hextlers TEST game reservations

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/hextlers-test-reservations?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/hextlers-test-reservations?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/hextlers-test-reservations?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/hextlers-test-reservations?op=request-change) |
**Status:** Draft
**Source Ideas:** —

## Summary

A verified host can recover the same private game after a lost reply. Simultaneous attempts share a single pending choice across channels.

## Problem

A host can confirm from two devices or lose a reply after admission. The server must distinguish an exact retry from a different game or price. A lost reply must never allow a replacement purchase.

## Behavior

#### REQ: reserve

The host verifies a registered Sneat account, its Telegram payer and bot, the original Personal Space, seat one and the frozen ready roster. It supplies the trusted deployment, snapshot time and room evidence. Only the server can call this adapter. Require explicit TEST configuration. Keep it disconnected from HTTP and production startup.

On 2026-12-27 the owner said “Approve the full TEST storage design”. The [shared design](https://github.com/sneat-games/hextlers/blob/50947210803b10366c5a5d9944642ddfb1ceb888/spec/plans/paid-hosting/README.md) applies to new TEST orders only. Under `spaces/{personalSpaceID}/ext/gameboard/` use two private records.

| Record | Purpose |
| --- | --- |
| `gameboardHostingProducts/hextlers-test` | One unresolved game ID per payer's Personal Space across channels, bots and deployments. |
| `gameboardHostedGames/{gameID}` | Immutable order, acceptance time in Unix milliseconds, opaque Paymentus invoice ID and reserved decision. The game ID is also the order reference. Store the buyer, linked Telegram payer, bot, deployment, host binding, frozen roster digest and revision, human count, expiry, SKU, amount, XTR currency and consent version. Keep credentials and provider links out. |

Verify current Personal Space ownership in the caller's serializable transaction. Read the pointer and game by key before staging writes. An empty pair permits creation only with more than three minutes before expiry at the snapshot. Hextlers must validate the current selection, consent and verified room evidence. Stage the matching invoice admission through the injected [Paymentus](https://github.com/sneat-co/paymentus/blob/main/spec/features/wallet-money-movements/README.md) adapter, then the pointer and game in that same transaction. Propagate every error to abort the transaction. Discard its result on any commit error. Keep external effects outside retryable callbacks.

#### REQ: recovery

On restart read the same pair under the original verified buyer and Space. Require both records to agree. Reject changed inputs, a partial pair or a different pending game. An exact retry returns the original reservation even after expiry or repricing. Never reissue, clear a pointer or authorize play from this result.

Creation costs two Gameboard reads and two writes, plus identity and Paymentus operations. Recovery costs two Gameboard reads and no writes. Keep one bounded pointer and retain the separate decisions pending a reviewed cleanup decision. The shared target of 2 KiB per game is about 195 MiB for 100,000 attempts. No scans, new indexes, migration or automatic deletion.

#### REQ: privacy

Keep both collections server-only, including descendants. The [policy input](../../../firebase/policy.json) must be pinned in the shared Firebase rules and client denial proven before real writes. Use simulated actors and admissions. The opt-in storage test uses the local Firestore emulator. Issuance, charging, granting, release, deployment and activation remain disabled. A snapshot check cannot prove the exclusive commit deadline under stalls. Activation requires that separate proof.

#### REQ: observation

In the local rehearsal, use fresh ownership and pair checks before reading the matching receipt. Count an observation only if the accepted time is positive and no later than its update, the update is no later than the server read and that read precedes expiry by more than three minutes. Keep the original reservation on ambiguity or lateness. The TEST checkout gate requires that observation, the authenticated payer, the verified Space and a fresh selection check. Return the exclusive deadline only on success. A receiver must enforce that deadline at acceptance and the caller must check again before releasing a response. These checks do not authorize any irreversible effect. Never infer payment, authorize checkout or start play from it.

#### REQ: code-game

On 2026-12-28 the owner said “Approve storing reusable game codes on existing Paymentus purchase records. Proceed autonomously with the full payment and hosting flow in TEST, including Telegram Stars.”

In the `hostingtest` build, the verified server can pair a code with one game in the buyer's private `gameboardHostedGames/{gameID}` record under the same Personal Space. This variant uses a distinct TEST discriminator. The earlier order and pointer remain separate. Keep the owner, Space, scope, game ID, opaque binding to the frozen room and attempt, code reference, selected item, number of humans and exclusive cutoff immutable. The receipt is private recovery evidence. It confers no rights. Paymentus owns the purchase and serializes competing uses of a code across games.

Use only the loopback Firestore emulator and a single caller transaction for the receipt and purchase. The trusted TEST harness must validate the canonical `127.0.0.1` endpoint immediately before constructing its client, keep the environment unchanged during construction, and supply only that client's transaction. Gameboard checks the current environment, emulator mode and project path. It cannot detect a client dialed elsewhere or a transaction from another client. Supply the cutoff in canonical UTC form with microsecond precision and no monotonic reading. The host verifies identity, Space ownership and matching authority before each operation. Read the receipt before staging writes. An absent game may enter `held` only. Advance through `staged` and `granted` in order. Record `delivered` from `granted` only after the host verifies the authoritative start. Record `not-delivered` from any nonterminal state only after the host verifies definitive non-start. An expired deadline or lost reply proves neither outcome. Both decisions are final. Propagate errors to abort, and discard uncommitted results.

Each transaction attempt uses one Gameboard read and at most one Gameboard write. Recovery and exact same-state retries use one read and no writes. Keep one bounded receipt per game within the existing per-game budget, with no attempt array, new collection, index or migration.

#### REQ: hosted-pilot

On 2026-12-28 the owner said “Approve hosted TEST records and isolated room database”. For the signed-in Stripe TEST pilot, use a separate server binding built with both `hostingtest` and `hostedpilot`. Keep the preceding reservation rehearsal and `CodeGame.Transition` emulator-only. Before admitting the pilot, verify the server-only rules and configure the trusted default Firestore client, shared callback scope and TEST-only Paymentus binding. Reject emulator bindings. Verify the signed-in, registered account and resolve its Personal Space on the server. Prove current ownership in every Firestore transaction. Keep identity tokens, invitation secrets and provider credentials out of these records and logs.

Use the same two private paths with distinct record types. Refuse incompatible records. Keep one product pointer with an exact revision, original pending order, SKU, acceptance time in Unix seconds, consent revision and invoice reference. Preserve the current membership invoice and SKU separately. Retain one server-issued room creation key, selected code reference, game locator and at most 16 KiB of private lobby recovery data. Match the observed revision before changing anything. A trusted server clears an exact checkout only after a confirmed outcome, activates the matching paid membership or ends coverage only on verified evidence, and closes a lobby only on a definitive room outcome. An unresolved game receipt blocks closure. An ambiguous response requires recovery of the original attempt.

A code game uses the same immutable binding and transition order as the emulator rehearsal. Paymentus must run the receipt transition and purchase change on the same client and transaction and abort both on any failure. A member game uses the same per-game key and a distinct receipt. Stage the frozen room and paid interval, then recheck the pointer revision, matching plan, paid interval and reversal evidence in the grant transaction. Both transaction snapshots and the stage commit must fall inside coverage and strictly before the room cutoff. Recover the exact committed authorization stamp after a lost reply. A later reversal prevents a new grant. Resolve only from trusted room evidence. Paymentus owns all purchase and reversal decisions.

Each pointer operation reads one record and writes at most once. Closing a known game also reads its receipt. A code transition or either member authorization step reads the pointer and receipt and writes at most one receipt. Reading a game or resolving a member game reads only the receipt, with at most one update on resolution. Owner and Paymentus reads are additional. Retain one bounded receipt per game for recovery. No new collection, index, migration or buyer scan.

#### REQ: complimentary

On 2026-12-28 the owner said “Approve this Invitus and Premium layout for implementation” and “Approve these private recovery fields”. The server may apply complimentary TEST hosting to the registered claimant's verified Personal Space. Use only the existing private `gameboardHostingProducts/hextlers-test` document. Store `entitlementUID`, `complimentaryFrom`, `complimentaryUntil`, `lastInviteRef`, `issuer`, and `revokedAt` when applicable. Store dates as Firestore timestamps. `lastInviteRef` and temporary `pendingClaimHash` contain only scoped digests. Preserve all fields of either existing paid pointer shape, including `gameID`. Preserve complimentary state when changing a paid pointer. No new records, indexes, migration, live grants or monetary operations.

Read the current registered owner and exact product in the caller's transaction before staging any write. The claim authority must also read and match the original invitation and account evidence. A pending claim blocks new competing paid and complimentary attempts. Recover the same pending claim without a write. Grant or release only the exact pending attempt after the internal claim authority verifies the original stable grant proof or a definitive nonqualification or fence. Commit its corresponding invitation transition with the product write. A pending claim confers no new access. Recover accepted claim receipts through the invitation authority. Existing paid reservation recovery and authorized settlement keep their original binding. Legacy paid reservation and checkout both check coverage at the same persisted snapshot in Unix milliseconds. If a gift expires within that millisecond, permit the next millisecond before staging an invoice admission.

Use the original qualified grant start and exclusive end. Two contiguous, unexpired complimentary intervals form one combined interval in the product. If a later confirmed paid end creates a gap after an earlier unexpired gift, report a retryable gap and preserve the original interval and unclaimed invitation. Once earlier coverage expires, a new claim can schedule a later period. Keep individual invitation dates in the claim receipt. The paid acceptance receiver must prove the combined eligibility and exact evidence at commit before releasing a paid checkout. The Gameboard fences alone do not enable that acceptance path.

Each attempt reads one product and writes at most once, plus account, invitation and paid authority reads. Keep server-only rules and require physical deadline proof and cross-adapter contention verification in TEST before enabling the combined flow.

## Acceptance Criteria

### AC: authority

**Given** missing TEST wiring, an unregistered payer, a revoked or wrong owner, a different bot, an invalid binding, stale terms or insufficient time, **when** a new reservation is attempted, **then** write nothing.

### AC: competing

**Given** two transactions reading an empty pair, **when** both try to reserve, **then** only one game and invoice commit. Identical retries converge. Different orders conflict.

### AC: atomicity

**Given** a failed read, admission, write or final abort, **when** the transaction ends, **then** no partial result persists. Refuse an inconsistent pair on recovery.

### AC: retry

**Given** a lost reply after commit, **when** the same host retries after restart, expiry or repricing, **then** return the agreed decision without another admission. Reject a changed binding, roster, amount or consent.

### AC: privacy

**Given** the Gameboard policy input, **when** compared with the storage keys, **then** both private collections are declared under the Space and no index is added. Before use, verify that the effective rules deny client reads, lists and writes for members and anonymous users, even with membership fields.

### AC: observation

**Given** a fresh local emulator and a synthetic TEST order, **when** a write stalls across cutoff or an earlier write is first checked again after cutoff, **then** neither late observation qualifies. A timely reading of the exact order passes. A definite abort leaves no records and losing a reply preserves one recoverable reservation. Exercise exact equality, changed evidence and failed owner verification.

**Given** a committed reservation, **when** the checkout gate runs, **then** the server supplies the current account, registration, Telegram link and Personal Space separately from the stored order. Refuse missing wiring, a deployment other than TEST, a different bot or scope, an unregistered, unlinked or relinked payer, a different Space or malformed terms before any database access. Refuse a revoked owner, a failed selection check, changed evidence, a failed read or cancellation. Return the exclusive deadline only on success and no deadline on any refusal.

The gate reads ownership and the pointer in an earlier snapshot than the receipt, so its success is not an atomic proof. Before activation, the receiver must recheck registration, the Telegram link, ownership, the pointer, the receipt and the deadline atomically in its accepting transaction. This gate does not implement that recheck.

### AC: code-game

**Given** a fresh local emulator and a verified host, **when** two callers attempt to bind different codes to one game, **then** only one binding commits. Recover it from a second client. Reject a changed identity, selection, cutoff or binding, a legacy or malformed record, skipped stages and terminal rewrites. A transaction abort leaves no new receipt. Check both outcomes, verify that replay preserves the update time, and ensure the private binding stays out of JSON and formatted output.

The opt-in `TestCodeGame` tests in `backend/gameboard/code_game_test.go` exercise these checks. A separate caller must verify the combined purchase and delivery effects.

### AC: hosted-pilot

**Given** two local clients with synthetic owner and payment proofs, **when** they compete for the same revision, **then** only one new checkout commits. Reject a revoked owner, changed terms, substituted invoice, incompatible record, unresolved replacement or unsupported binding. The hosted constructor must reject the emulator.

**Given** an approved lobby, **when** the joint code transaction aborts or a membership changes before grant, **then** no new authorization survives. Refuse cutoff equality, stale revisions and terminal rewrites. A second client must recover the same grant stamp after a lost reply, even after a later reversal. Keep the existing emulator adapter isolated. Exercise these checks with `TestPilot` and `TestCodeGame` in the tagged build. Verify the combined Paymentus and room flow separately before activation.

### AC: complimentary

**Given** a verified owner and a private TEST product, **when** two distinct attempts contend for the same product, **then** only one pending claim can qualify. An exact pending replay preserves the product. A different attempt or an unproved release leaves the original fence intact. Abort the invitation and product together on any failure.

**Given** existing paid and complimentary state, **when** a verified claim grants or an expired complimentary period permits a new paid reservation, **then** preserve the other state. Block paid admission while a gift is pending, active or scheduled when the receiver cannot prove the acceptance cutoff. Exact paid reservation recovery keeps its original order. Check inclusive start and exclusive end, two contiguous gifts, and an unrepresentable gap without consuming the next invitation or changing earlier access.

## Open Questions

None at this time.

---
*This document follows the https://specscore.org/feature-specification*
