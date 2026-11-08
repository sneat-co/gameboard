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

export function normalizeAppPath(url: string): string {
  const withoutHash = url.split('#')[0] ?? '';
  const path = withoutHash.split('?')[0] || '/';
  if (path.length > 1 && path.endsWith('/')) return path.slice(0, -1);
  return path || '/';
}

/** `noindex` for private and unknown app URLs; null when the URL may be indexed. */
export function robotsContentForPath(url: string): 'noindex' | null {
  const path = normalizeAppPath(url);
  return PUBLIC_PATTERNS.some((pattern) => pattern.test(path)) ? null : 'noindex';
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
