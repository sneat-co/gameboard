// HTTP-backed client for the game-invites backend (gameboard/backend/gameboard
// game_invite.go + game_invite_service.go, served at /v0/api4gameboard/
// game-invites/*, already mounted through the wildcard route sneat-go's
// gameboard module registers — see backstage/docs/roadmaps/
// gameboard-game-invites.md §8.2 Phase 1).
//
// This REPLACES localStorage as this feature's persistence: the same-shaped
// prototype functions in game-invite-store.ts (createGameInvite,
// getGameInvite, listGameInvites, addRosterPlayer, setRsvp) are kept
// UNCHANGED in that file (never delete code) but are no longer imported by
// the organize/roster/rsvp/my-games pages — this service is. Mirrors
// GameService (../game.service.ts) for the sibling two-team scoreboard game:
// SneatApiService carries the signed-in user's Firebase ID token for every
// mutation. Only opaque-token resolution uses the public transport.
import { inject, Injectable } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import { GameInviteDoc, RsvpStatus } from './game-invite-contract';
import { CreateGameInviteInput } from './game-invite-store';

/** Body of POST .../game-invites and .../game-invites/{id}/roster — a roster
 * player before a playerId is assigned. */
interface RosterPlayerBody {
  readonly name: string;
  readonly jersey?: string;
  readonly guardianName?: string;
}

/** Body of POST .../game-invites/by-token/{token}/rsvp. */
interface SubmitRsvpBody {
  readonly playerId: string;
  readonly status: RsvpStatus;
  readonly respondedBy: string;
  readonly note?: string;
}

/** Response of GET .../game-invites/by-token/{token} — a privacy-projected
 * public read plus the one roster player the link specifically targets. */
export interface GameInviteByTokenResponse {
  readonly game: GameInviteDoc;
  readonly targetPlayerId?: string;
  /** Deliberately shareable linked-game id for Telegram follow only. */
  readonly followGameId?: string;
}

export interface RosterPlayerInviteTokenResponse {
  readonly inviteToken: string;
}

@Injectable({ providedIn: 'root' })
export class GameInviteService {
  private readonly api = inject(SneatApiService);

  /**
   * Organize a new game/practice for the caller's own team.
   * `POST /v0/api4gameboard/game-invites` — AUTHENTICATED (the backend stamps
   * organizerUID from the bearer token; an anonymous caller gets 401, so the
   * organize-game page must gate this call on sign-in — see
   * organize-game-page.component.ts's isSignedIn()/signIn(), mirroring
   * new-game-page's anon-first-then-gated-create pattern).
   */
  public createGameInvite(
    input: CreateGameInviteInput,
  ): Promise<GameInviteDoc> {
    return firstValueFrom(
      this.api.post<GameInviteDoc>('api4gameboard/game-invites', {
        sport: input.sport,
        teamName: input.teamName,
        opponentName: input.opponentName,
        scheduledMs: input.scheduledMs,
        venue: input.venue,
        playersNeeded: input.playersNeeded,
        recurring: input.recurring,
        organizerName: input.organizerName,
        roster: input.roster,
      }),
    );
  }

  /**
   * Read a game invite by id (the organizer/roster console read).
   * `GET .../game-invites/{id}` — AUTHENTICATED organizer read. Public roster
   * data would expose player and guardian details outside the RSVP capability.
   */
  public getGameInvite(gameId: string): Promise<GameInviteDoc> {
    return firstValueFrom(
      this.api.get<GameInviteDoc>(
        `api4gameboard/game-invites/${encodeURIComponent(gameId)}`,
      ),
    );
  }

  /**
   * Add one player to an existing game invite's roster.
   * `POST .../game-invites/{id}/roster` — AUTHENTICATED organizer mutation.
   */
  public addRosterPlayer(
    gameId: string,
    player: RosterPlayerBody,
  ): Promise<GameInviteDoc> {
    return firstValueFrom(
      this.api.post<GameInviteDoc>(
        `api4gameboard/game-invites/${encodeURIComponent(gameId)}/roster`,
        player,
      ),
    );
  }

  /**
   * Ensure an organizer-owned roster player has a server-minted opaque invite
   * token. This repairs pre-token roster rows on demand; ids are used only in
   * the authenticated endpoint path and are never encoded into the shared URL.
   */
  public ensureRosterPlayerInviteToken(
    gameId: string,
    playerId: string,
  ): Promise<RosterPlayerInviteTokenResponse> {
    return firstValueFrom(
      this.api.post<RosterPlayerInviteTokenResponse>(
        `api4gameboard/game-invites/${encodeURIComponent(gameId)}/roster/${encodeURIComponent(playerId)}/invite-token`,
        {},
      ),
    );
  }

  /**
   * Resolve an invite-link token to the game it points at (+ which roster
   * player, if any, it targets). `GET .../game-invites/by-token/{token}` —
   * PUBLIC/anonymous, the RSVP page's entry read.
   */
  public getGameInviteByToken(
    token: string,
  ): Promise<GameInviteByTokenResponse> {
    return firstValueFrom(
      this.api.getAsAnonymous<GameInviteByTokenResponse>(
        `api4gameboard/game-invites/by-token/${encodeURIComponent(token)}`,
      ),
    );
  }

  /**
   * Submit a parent-proxy RSVP against a link token: `respondedBy` (the
   * PARENT, the actor) is always distinct from `playerId` (the CONTACT, the
   * kid the response is about) — see parent-proxy.ts.
   *
   * `POST .../game-invites/by-token/{token}/rsvp` — AUTHENTICATED: the token
   * authorizes the target, while the account records who submitted it. The page
   * preserves its draft and signs in only when this mutation is requested.
   */
  public submitRsvpByToken(
    token: string,
    body: SubmitRsvpBody,
  ): Promise<GameInviteDoc> {
    const path = `api4gameboard/game-invites/by-token/${encodeURIComponent(token)}/rsvp`;
    return firstValueFrom(this.api.post<GameInviteDoc>(path, body));
  }

  /**
   * List the games the caller organizes + has RSVP'd to while signed in.
   * `GET /v0/api4gameboard/game-invites` — AUTHENTICATED (an anonymous
   * visitor has no stable identity to list "my games" against); callers
   * should gate this on isSignedIn() rather than let it throw
   * "not authenticated" (see game-invites-list-page.component.ts).
   */
  public listMyGameInvites(): Promise<GameInviteDoc[]> {
    return firstValueFrom(
      this.api.get<GameInviteDoc[]>('api4gameboard/game-invites'),
    );
  }
}
