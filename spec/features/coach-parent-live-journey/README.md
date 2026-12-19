---
format: https://specscore.org/feature-specification
status: Stable
---

# Feature: Coach parent live journey

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/coach-parent-live-journey?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/coach-parent-live-journey?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/coach-parent-live-journey?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/gameboard/spec/features/coach-parent-live-journey?op=request-change) |
**Status:** Stable
**Source Ideas:** —

## Summary

Coach-created team game to targeted parent RSVP, Telegram follow, and linked live/final scoring.

## Problem

A coach needs one launchable path from organizing a team fixture to a parent
response and its live result. Separate invite and scoring records previously
made Telegram followers miss the live/final updates, while broad public roster
payloads exposed information a targeted family link must not reveal.

## Behavior

1. A coach enters from GameBoard.live's organize CTA, fills a pre-rostered
   game, and signs in only when saving. Save atomically creates the invite and
   its linked scoring game, then replaces history with the authenticated roster.
2. The roster supplies an opaque, player-specific RSVP URL and a
   `f_game_<linked-id>` Telegram handoff plus a route to the linked scoring
   console. For a roster row persisted before tokens existed, Copy invite
   atomically mints and stores an opaque token as the organizer; it never
   reconstructs an id-bearing URL in the browser. Older invitations without a
   linked scoring id say so and offer no broken Telegram target.
3. A cold parent link exposes only that player, an identity-free attendance
   aggregate, and a deliberately named follow id. The page remains fillable
   without an account; submit saves a token-scoped draft, goes through sign-in,
   and resumes exactly once with the verified parent account.
4. Organizer reads remain full. Parent/token and participant-list views omit
   other roster identities, guardians, notes, response attribution, capability
   tokens, organizer identity, and scoring-control metadata.
5. The linked GameRecord is the Telegram follow target and the only record
   scored. HTTP scoring requires the persisted game and its organizer account;
   declared event source never grants actor authority. Live and final events
   use the existing follower/group notification emitter.

## Acceptance Criteria

- [ ] Coach CTA opens the organize form; a saved draft creates a roster route
  with `replaceUrl` and survives a cold refresh.
- [ ] Each copied player link is a server-minted opaque token. A cold read has
  only the target player and aggregate counts; JSON contains no unrelated
  child/guardian identity, notes, response actor, invite token, or raw scoring
  metadata.
- [ ] Copy invite on a legacy roster row without a token performs one
  organizer-only, atomic/idempotent server backfill and copies the resulting
  opaque URL; anonymous and non-organizer callers cannot mint or inspect it.
- [ ] RSVP POST without a verified account is `401`; after the login return,
  the locally saved draft for that exact token submits once and the organizer
  roster reflects the response.
- [ ] Every newly created invite has one atomically persisted linked scoring
  game. The coach route and Telegram deep link use its id; legacy invitations
  without that id render an intentional unavailable state.
- [ ] A Telegram `f_game_<linked-id>` follow receives the existing live and
  final notification transitions. A parent cannot append scoring events;
  the creating coach can.
- [ ] Participant `MyGameInvites` entries are teasers while organizer entries
  retain their full roster; a user who is both organizer and participant sees
  one full organizer entry.

## Open Questions

- Production Telegram delivery requires the existing GameBoardLiveBot consumer
  to be deployed with its bot token and webhook/configuration. The GameBoard
  web worker generates the locked `f_game_<linked-id>` handoff; host secret and
  webhook ownership remain with the Sneat-Go/Sneat-Bots deployment lane.

---
*This document follows the https://specscore.org/feature-specification*
