import { inject, Injectable } from '@angular/core';
import { Meta, Title } from '@angular/platform-browser';
import { normalizeAppPath, robotsContentForPath } from './robots-policy';

/** Marketing-site origin; canonicals are extensionless https://gameboard.live/... URLs. */
export const SITE = 'https://gameboard.live';

export const BRAND_SUFFIX = '— GameBoard.live';

export const DEFAULT_TITLE = `Online basketball scoreboard ${BRAND_SUFFIX}`;

export const DEFAULT_DESCRIPTION =
  'An online basketball scoreboard you run from a phone, show on a gym screen, and share with spectators at clubs, schools and community games.';

export const LIVE_SCORE_TITLE = `Live basketball scoreboard ${BRAND_SUFFIX}`;

export const GAME_RECAP_TITLE = `Basketball game recap ${BRAND_SUFFIX}`;

export const LIVE_SCORE_DESCRIPTION =
  'Follow this live basketball scoreboard on GameBoard.live. The score updates for everyone watching.';

export const GAME_RECAP_DESCRIPTION =
  'See the final score of this basketball game recap on GameBoard.live.';

/** Document titles for private (noindex) routes that have no route `title`. */
const PRIVATE_TITLES: readonly { pattern: RegExp; title: string }[] = [
  { pattern: /^\/login$/, title: 'Sign in' },
  { pattern: /^\/sign-in-from-email-link$/, title: 'Sign in from email link' },
  { pattern: /^\/sso(?:\/|$)/, title: 'Sign in' },
  { pattern: /^\/spaces\/[^/]+\/settings\/sso$/, title: 'Sign in' },
  { pattern: /^\/space\/[^/]+\/[^/]+\/settings\/sso$/, title: 'Sign in' },
  { pattern: /^\/g\/[^/]+\/console$/, title: 'Game console' },
  { pattern: /^\/g\/[^/]+\/settings$/, title: 'Game settings' },
  { pattern: /^\/game-invites\/rsvp\/[^/]+$/, title: 'Game invite' },
  { pattern: /^\/game-invites\/(?!new$)[^/]+$/, title: 'Roster' },
  { pattern: /^\/game-invites$/, title: 'My rosters' },
  { pattern: /^\/my\/games$/, title: 'My games' },
  { pattern: /^\/my$/, title: 'My profile' },
  { pattern: /^\/space\//, title: 'Space' },
];

export type GamePageKind = 'live' | 'recap';

/** Append the brand suffix unless the title already ends with it. */
export function withBrand(title: string): string {
  const trimmed = title.trim();
  if (!trimmed) return DEFAULT_TITLE;
  if (trimmed.endsWith(BRAND_SUFFIX) || trimmed === 'GameBoard.live') {
    return trimmed;
  }
  return `${trimmed} ${BRAND_SUFFIX}`;
}

export function canonicalForPath(path: string): string {
  const normalized = normalizeAppPath(path);
  if (normalized === '/') return `${SITE}/`;
  return `${SITE}${normalized}`;
}

/** Fallback or named title for a public scoreboard or recap. */
export function gameDocumentTitle(
  kind: GamePageKind,
  home?: string,
  away?: string,
): string {
  const homeName = home?.trim() ?? '';
  const awayName = away?.trim() ?? '';
  if (homeName && awayName) {
    return kind === 'live'
      ? `${homeName} vs ${awayName} — live score ${BRAND_SUFFIX}`
      : `${homeName} vs ${awayName} — game recap ${BRAND_SUFFIX}`;
  }
  return kind === 'live' ? LIVE_SCORE_TITLE : GAME_RECAP_TITLE;
}

export function gameDocumentDescription(
  kind: GamePageKind,
  home?: string,
  away?: string,
): string {
  const homeName = home?.trim() ?? '';
  const awayName = away?.trim() ?? '';
  if (homeName && awayName) {
    return kind === 'live'
      ? `Follow the live basketball scoreboard for ${homeName} vs ${awayName} on GameBoard.live.`
      : `See the final score of the ${homeName} vs ${awayName} basketball game recap on GameBoard.live.`;
  }
  return kind === 'live' ? LIVE_SCORE_DESCRIPTION : GAME_RECAP_DESCRIPTION;
}

/** A public live-score or recap path, or null. */
export function gamePageFromPath(
  path: string,
): { gameID: string; kind: GamePageKind; key: string } | null {
  const normalized = normalizeAppPath(path);
  const recap = normalized.match(/^\/g\/([^/]+)\/recap$/);
  if (recap?.[1]) {
    return { gameID: recap[1], kind: 'recap', key: `recap:${recap[1]}` };
  }
  const live = normalized.match(/^\/g\/([^/]+)$/);
  if (live?.[1]) {
    return { gameID: live[1], kind: 'live', key: `live:${live[1]}` };
  }
  return null;
}

export function titleForPath(path: string, routeTitle?: string): string {
  if (routeTitle?.trim()) return withBrand(routeTitle);
  const normalized = normalizeAppPath(path);
  for (const entry of PRIVATE_TITLES) {
    if (entry.pattern.test(normalized)) return withBrand(entry.title);
  }
  return DEFAULT_TITLE;
}

/**
 * Writes <title>, meta description, and (on indexable public routes) a
 * self-referencing canonical. Does not change robots meta.
 */
@Injectable({ providedIn: 'root' })
export class PageMetaService {
  private readonly title = inject(Title);
  private readonly meta = inject(Meta);

  private gameKey: string | null = null;
  private homeName: string | null = null;
  private awayName: string | null = null;

  /**
   * Apply route-level fallback metadata. Reuses team names already loaded for
   * the same game (so a query-string navigation does not drop them).
   */
  public applyRoute(
    url: string,
    routeTitle?: string,
    description?: string,
  ): void {
    const path = normalizeAppPath(url);
    const game = gamePageFromPath(path);
    if (!game || game.key !== this.gameKey) {
      this.clearGame();
    }
    if (game && this.gameKey === game.key && this.homeName && this.awayName) {
      this.write(
        gameDocumentTitle(game.kind, this.homeName, this.awayName),
        gameDocumentDescription(game.kind, this.homeName, this.awayName),
        path,
      );
      return;
    }
    this.write(
      titleForPath(path, routeTitle),
      description?.trim() || DEFAULT_DESCRIPTION,
      path,
    );
  }

  /** Upgrade the scoreboard/recap title once team names have loaded. */
  public setGameNames(
    gameID: string,
    kind: GamePageKind,
    home: string,
    away: string,
  ): void {
    const homeName = home.trim();
    const awayName = away.trim();
    if (!gameID || !homeName || !awayName) return;
    this.gameKey = `${kind}:${gameID}`;
    this.homeName = homeName;
    this.awayName = awayName;
    const path = kind === 'recap' ? `/g/${gameID}/recap` : `/g/${gameID}`;
    this.write(
      gameDocumentTitle(kind, homeName, awayName),
      gameDocumentDescription(kind, homeName, awayName),
      path,
    );
  }

  public clearGame(): void {
    this.gameKey = null;
    this.homeName = null;
    this.awayName = null;
  }

  private write(title: string, description: string, path: string): void {
    this.title.setTitle(title);
    this.meta.updateTag({ name: 'description', content: description });
    if (robotsContentForPath(path) === null) {
      this.upsertCanonical(canonicalForPath(path));
    } else {
      this.removeCanonical();
    }
  }

  private upsertCanonical(href: string): void {
    if (typeof document === 'undefined') return;
    const existing = document.head.querySelector('link[rel="canonical"]');
    const link = existing ?? document.createElement('link');
    link.setAttribute('rel', 'canonical');
    link.setAttribute('href', href);
    if (!existing) document.head.appendChild(link);
  }

  private removeCanonical(): void {
    if (typeof document === 'undefined') return;
    document.head.querySelector('link[rel="canonical"]')?.remove();
  }
}
