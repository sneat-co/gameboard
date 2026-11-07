import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { authRoutes } from '@sneat/auth-ui';
import { applyRobotsMeta, robotsContentForPath } from './robots-policy';

const redirects = readFileSync(
  resolve(
    dirname(fileURLToPath(import.meta.url)),
    '../../../../../landings/public/_redirects',
  ),
  'utf8',
);

describe('robotsContentForPath', () => {
  it.each([
    '/g/abc',
    '/g/abc/',
    '/g/abc/recap',
    '/g/abc?display=big',
    '/new-game',
    '/new-game/',
    '/game-invites/new',
    '/chess',
    '/chess/games',
    '/chess/play/abc',
  ])('leaves %s indexable', (path) => {
    expect(robotsContentForPath(path)).toBeNull();
  });

  it.each([
    '/',
    '/login',
    '/login/',
    '/sign-in-from-email-link',
    '/signed-out',
    '/my',
    '/my/games',
    '/my/games?tab=past',
    '/game-invites',
    '/game-invites/rsvp/tok',
    '/game-invites/game-1',
    '/g/abc/console',
    '/g/abc/settings',
    '/space/club/sp1',
    '/space/club/sp1/lists',
    '/space/club/sp1/list/todo/li1',
    '/missing',
    '/chess/missing',
    '/g/abc/missing',
  ])('noindexes %s', (path) => {
    expect(robotsContentForPath(path)).toBe('noindex');
  });

  it('noindexes every installed auth route and the edge proxies it to the private shell', () => {
    expect(authRoutes.length).toBeGreaterThan(0);
    for (const route of authRoutes) {
      expect(route.path, 'auth route is missing a path').toBeTruthy();
      const path = `/${route.path}`;
      expect(robotsContentForPath(path)).toBe('noindex');
      expect(redirects).toMatch(
        new RegExp(`^${path}\\s+/app-private\\s+200$`, 'm'),
      );
    }
  });
});

describe('applyRobotsMeta', () => {
  afterEach(() => {
    document.head.querySelector('meta[name="robots"]')?.remove();
  });

  it('adds, updates, and removes the robots meta', () => {
    applyRobotsMeta('noindex');
    const meta = document.head.querySelector('meta[name="robots"]');
    expect(meta?.getAttribute('content')).toBe('noindex');

    applyRobotsMeta('noindex');
    expect(document.head.querySelectorAll('meta[name="robots"]')).toHaveLength(1);

    applyRobotsMeta(null);
    expect(document.head.querySelector('meta[name="robots"]')).toBeNull();
  });
});
