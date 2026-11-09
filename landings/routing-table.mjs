/**
 * App URLs the assets-only worker must answer with an HTML shell (200).
 * Anything not listed here, and not a real file, is a 404 (`404.html`).
 *
 * `public` shells are indexable. `private` shells are login, account, and
 * other non-public app URLs: they carry `<meta name="robots" content="noindex">`.
 * robots.txt still allows those URLs.
 *
 * Auth paths are `@sneat/auth-ui` `authRoutes` (current package version):
 * `login`, `sign-in-from-email-link`, and the SSO routes (`/sso`,
 * `/sso/callback`, `/sso/setup`, `/spaces/:spaceID/settings/sso`,
 * `/space/:spaceType/:spaceID/settings/sso`). `frontend` CI re-reads the
 * installed package.
 */

export const PUBLIC_SHELL = '/app-shell';
export const PRIVATE_SHELL = '/app-private';

/** @type {{ pattern: string, shell: 'public' | 'private' }[]} */
export const appShellRoutes = [
  { pattern: '/g/:gameID/recap', shell: 'public' },
  { pattern: '/g/:gameID/console', shell: 'private' },
  { pattern: '/g/:gameID/settings', shell: 'private' },
  { pattern: '/g/:gameID', shell: 'public' },

  { pattern: '/new-game', shell: 'public' },

  { pattern: '/game-invites/new', shell: 'public' },
  { pattern: '/game-invites/rsvp/:token', shell: 'private' },
  { pattern: '/game-invites/:gameId', shell: 'private' },
  { pattern: '/game-invites', shell: 'private' },

  { pattern: '/chess/games', shell: 'public' },
  { pattern: '/chess/play/:gameId', shell: 'public' },
  { pattern: '/chess', shell: 'public' },

  { pattern: '/space/:spaceType/:spaceID/lists', shell: 'private' },
  { pattern: '/space/:spaceType/:spaceID/list/:listType/:listID', shell: 'private' },
  { pattern: '/space/:spaceType/:spaceID', shell: 'private' },

  { pattern: '/my/games', shell: 'private' },
  { pattern: '/my', shell: 'private' },

  { pattern: '/sso', shell: 'private' },
  { pattern: '/sso/callback', shell: 'private' },
  { pattern: '/sso/setup', shell: 'private' },
  { pattern: '/spaces/:spaceID/settings/sso', shell: 'private' },
  { pattern: '/space/:spaceType/:spaceID/settings/sso', shell: 'private' },

  { pattern: '/login', shell: 'private' },
  { pattern: '/sign-in-from-email-link', shell: 'private' },
];

/** Angular redirects this to login; the edge 301s so it is not a second URL. */
export const redirectToLogin = ['/signed-out'];

export const shellFor = {
  public: PUBLIC_SHELL,
  private: PRIVATE_SHELL,
};
