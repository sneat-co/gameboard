/**
 * Static metadata for indexable app routes that have a fixed URL.
 * Used when assembling per-route public shells and in routing tests.
 * Runtime titles for dynamic routes (/g/:gameID, recap, /chess/play/:id)
 * live in frontend/apps/gameboard-app/src/app/page-meta.ts.
 */
export const SITE = 'https://gameboard.live';

export const BRAND_SUFFIX = '— GameBoard.live';

export const DEFAULT_TITLE = `Online basketball scoreboard ${BRAND_SUFFIX}`;

export const DEFAULT_DESCRIPTION =
  'An online basketball scoreboard you run from a phone, show on a gym screen, and share with spectators at clubs, schools and community games.';

/**
 * Fixed public app routes that get their own assembled shell (unique title,
 * description and self-canonical) and a 200 rewrite from the live URL.
 * Dynamic public routes keep the shared /app-shell fallback.
 *
 * @type {readonly { path: string, shell: string, title: string, description: string }[]}
 */
export const staticPublicRouteMeta = [
  {
    path: '/new-game',
    shell: '/app-shell-new-game',
    title: `New basketball scoreboard ${BRAND_SUFFIX}`,
    description:
      'Start a live scoreboard: create a new basketball scoreboard with team names and colours, then get a public link spectators can follow.',
  },
  {
    path: '/game-invites/new',
    shell: '/app-shell-game-invites-new',
    title: `Organize a basketball game ${BRAND_SUFFIX}`,
    description:
      'Organize a basketball game and send a basketball game invite so parents can RSVP and help fill the roster.',
  },
  {
    path: '/chess',
    shell: '/app-shell-chess',
    title: `Chess ${BRAND_SUFFIX}`,
    description:
      'Play chess in GameBoard.live: pass-and-play, play against the computer, or use an over-the-board clock. Games stay in this browser.',
  },
  {
    path: '/chess/games',
    shell: '/app-shell-chess-games',
    title: `Chess games ${BRAND_SUFFIX}`,
    description:
      'Open a chess game saved in this browser, or start a new pass-and-play, computer, or over-the-board game.',
  },
];

export function canonicalForPath(path) {
  if (!path || path === '/') return `${SITE}/`;
  const trimmed = path.length > 1 && path.endsWith('/') ? path.slice(0, -1) : path;
  return `${SITE}${trimmed}`;
}
