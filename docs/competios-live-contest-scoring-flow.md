# Competios-linked GameBoard.live scoring flow

This map governs the linked basketball scorer journey before component changes.

```text
Competios contest (confirmed schedule + frozen two-slot lineup)
  -- “Launch GameBoard.live scoring” -->
GameBoard `g/:gameID` (cold deep link reloads by gameID; public board)
  -- “Open scorer console” [current Competios organiser / series manager only] -->
GameBoard `g/:gameID/console` (pre-populated sides and Competios association)
  -- “Go live” / score -->
live console + public board (linked/live status)
  -- “Final” -->
final console (ready to submit; retryable delivery status; Competios unchanged)
  -- “Submit result to Competios” -->
GameBoard `g/:gameID/recap` (sealed snapshot and synced result)
  -- “View bracket” --> Competios public contest/result projection
  -- “Share recap” --> same public recap / bracket, no mutation
  -- “Leave” --> later reload of the same recap / bracket, identical history
```

| Screen | Entry and cold-load | Guard / action state | Success and exits |
|---|---|---|---|
| Public board | Competios receipt link or a shared `g/:gameID`; fetch by URL id on every load. | No control authority is serialized; read errors stay visible and retryable. | Scorer enters the existing console; spectators share or leave without mutation. |
| Scorer console | Existing `g/:gameID/console` link from the public board; refresh reloads game/link association by id. | Server authorizes every mutation against current Competios organiser/series-manager authority; disabled controls/spinner prevent duplicate dispatch. | Live remains in place; final routes to/substitutes a ready-to-submit panel; Back returns to board. |
| Ready to submit | Only from a final linked game; reload obtains sealed/submission status by id. | Final alone has no result action. Submit is disabled in flight; errors retain the final snapshot and offer retry. | A successful submit opens the recap; a repeated click reports the replayed sync outcome. |
| Recap | `g/:gameID/recap`, shared link, or post-submit navigation; reload reads public final state and viewer-safe sync status. | No scorer capability or callback/outbox data. | “View bracket” reaches the viewer-safe Competios result; share copies this stable recap; leave has no effect. |

Error/retry, cancel/back, cold deep-link, share and leave are therefore explicit arrows. No visible control may be added unless it has these entry, authority, in-progress, success and failure behaviours.
