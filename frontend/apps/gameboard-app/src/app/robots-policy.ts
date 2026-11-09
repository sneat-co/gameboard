/**
 * Which app URLs may be indexed. Public scoreboards, the recap, the create
 * flows and chess stay indexable. Every other URL the shell can show
 * (login, account, organizer tools, invite tokens, unknown paths) is noindex.
 *
 * The edge copies this split: public routes proxy to /app-shell and the rest
 * of the known app routes proxy to /app-private (meta robots in the HTML).
 * robots.txt does not disallow either set. Keep the patterns aligned with
 * landings/routing-table.mjs — landings/scripts/check-routing.test.mjs reads
 * the regex literals below.
 */

const PUBLIC_PATTERNS: readonly RegExp[] = [
  /^\/g\/[^/]+$/,
  /^\/g\/[^/]+\/recap$/,
  /^\/new-game$/,
  /^\/game-invites\/new$/,
  /^\/chess$/,
  /^\/chess\/games$/,
  /^\/chess\/play\/[^/]+$/,
];

const AUTH_PATHS: readonly string[] = [
  '/sso',
  '/sso/callback',
  '/sso/setup',
  '/spaces/:spaceID/settings/sso',
  '/space/:spaceType/:spaceID/settings/sso',
  '/login',
  '/sign-in-from-email-link',
];

export function normalizeAppPath(url: string): string {
  const withoutHash = url.split('#')[0] ?? '';
  const path = withoutHash.split('?')[0] || '/';
  if (path.length > 1 && path.endsWith('/')) return path.slice(0, -1);
  return path || '/';
}

/** `noindex` for private and unknown app URLs; null when the URL may be indexed. */
export function robotsContentForPath(url: string): 'noindex' | null {
  const path = normalizeAppPath(url);
  if (PUBLIC_PATTERNS.some((pattern) => pattern.test(path))) return null;

  return AUTH_PATHS.some((authPath) => {
    if (authPath.includes(':')) {
      const pattern = new RegExp(`^${authPath.replace(/:[A-Za-z0-9_]+/g, '[^/]+')}$`);
      return pattern.test(path);
    }
    return path === authPath || path === `${authPath}/`;
  })
    ? 'noindex'
    : 'noindex';
}

export function applyRobotsMeta(content: 'noindex' | null): void {
  if (typeof document === 'undefined') return;
  const existing = document.head.querySelector('meta[name="robots"]');
  if (!content) {
    existing?.remove();
    return;
  }
  const meta = existing ?? document.createElement('meta');
  meta.setAttribute('name', 'robots');
  meta.setAttribute('content', content);
  if (!existing) document.head.appendChild(meta);
}
