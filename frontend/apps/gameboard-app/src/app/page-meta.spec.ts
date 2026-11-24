import { TestBed } from '@angular/core/testing';
import { Title } from '@angular/platform-browser';
import { provideRouter, Router, TitleStrategy } from '@angular/router';
import { Component } from '@angular/core';
import { GameboardTitleStrategy } from './page-meta-strategy';
import {
  BRAND_SUFFIX,
  DEFAULT_DESCRIPTION,
  DEFAULT_TITLE,
  GAME_RECAP_TITLE,
  LIVE_SCORE_DESCRIPTION,
  LIVE_SCORE_TITLE,
  PageMetaService,
  SITE,
  canonicalForPath,
  gameDocumentDescription,
  gameDocumentTitle,
  gamePageFromPath,
  titleForPath,
  withBrand,
} from './page-meta';

@Component({
  template: '<p>page</p>',
  standalone: true,
})
class StubPage {}

describe('page-meta helpers', () => {
  it('adds the brand suffix once', () => {
    expect(withBrand('New basketball scoreboard')).toBe(
      `New basketball scoreboard ${BRAND_SUFFIX}`,
    );
    expect(withBrand(`Chess ${BRAND_SUFFIX}`)).toBe(`Chess ${BRAND_SUFFIX}`);
  });

  it('builds extensionless canonicals and strips query strings', () => {
    expect(canonicalForPath('/new-game/')).toBe(`${SITE}/new-game`);
    expect(canonicalForPath('/g/abc?display=big')).toBe(`${SITE}/g/abc`);
    expect(canonicalForPath('/g/abc/recap/')).toBe(`${SITE}/g/abc/recap`);
  });

  it('uses a generic live-score title until both team names are known', () => {
    expect(gameDocumentTitle('live')).toBe(LIVE_SCORE_TITLE);
    expect(gameDocumentTitle('live', 'Lions', '')).toBe(LIVE_SCORE_TITLE);
    expect(gameDocumentTitle('live', 'Lions', 'Hawks')).toBe(
      `Lions vs Hawks — live score ${BRAND_SUFFIX}`,
    );
    expect(gameDocumentTitle('recap', 'Lions', 'Hawks')).toBe(
      `Lions vs Hawks — game recap ${BRAND_SUFFIX}`,
    );
    expect(gameDocumentTitle('recap')).toBe(GAME_RECAP_TITLE);
  });

  it('describes the live board and recap without claiming a box score or clock', () => {
    expect(gameDocumentDescription('live')).toBe(LIVE_SCORE_DESCRIPTION);
    expect(gameDocumentDescription('live', 'Lions', 'Hawks')).toBe(
      'Follow the live basketball scoreboard for Lions vs Hawks on GameBoard.live.',
    );
    expect(gameDocumentDescription('recap', 'Lions', 'Hawks')).toMatch(
      /Lions vs Hawks basketball game recap/,
    );
    expect(gameDocumentDescription('recap')).not.toMatch(/box score|clock|foul/i);
    expect(gameDocumentDescription('live')).not.toMatch(/box score|clock|foul/i);
  });

  it('parses live and recap game paths', () => {
    expect(gamePageFromPath('/g/abc?display=big')).toEqual({
      gameID: 'abc',
      kind: 'live',
      key: 'live:abc',
    });
    expect(gamePageFromPath('/g/abc/recap')).toEqual({
      gameID: 'abc',
      kind: 'recap',
      key: 'recap:abc',
    });
    expect(gamePageFromPath('/g/abc/console')).toBeNull();
    expect(gamePageFromPath('/new-game')).toBeNull();
  });

  it('gives private routes a non-generic title', () => {
    expect(titleForPath('/login')).toBe(`Sign in ${BRAND_SUFFIX}`);
    expect(titleForPath('/g/abc/console')).toBe(`Game console ${BRAND_SUFFIX}`);
    expect(titleForPath('/my/games')).toBe(`My games ${BRAND_SUFFIX}`);
    expect(titleForPath('/unknown')).toBe(DEFAULT_TITLE);
    expect(titleForPath('/login', 'Custom')).toBe(`Custom ${BRAND_SUFFIX}`);
  });
});

describe('PageMetaService', () => {
  let service: PageMetaService;
  let title: Title;

  beforeEach(() => {
    TestBed.configureTestingModule({});
    service = TestBed.inject(PageMetaService);
    title = TestBed.inject(Title);
    document.head.querySelector('meta[name="description"]')?.remove();
    document.head.querySelector('link[rel="canonical"]')?.remove();
    document.head.querySelector('meta[name="robots"]')?.remove();
  });

  afterEach(() => {
    document.head.querySelector('meta[name="description"]')?.remove();
    document.head.querySelector('link[rel="canonical"]')?.remove();
    document.head.querySelector('meta[name="robots"]')?.remove();
  });

  it('sets title, description and canonical on a public route', () => {
    service.applyRoute(
      '/new-game',
      'New basketball scoreboard',
      'Start a live scoreboard: create a new basketball scoreboard with team names and colours, then get a public link spectators can follow.',
    );
    expect(title.getTitle()).toBe(`New basketball scoreboard ${BRAND_SUFFIX}`);
    expect(
      document.head
        .querySelector('meta[name="description"]')
        ?.getAttribute('content'),
    ).toContain('new basketball scoreboard');
    expect(
      document.head.querySelector('link[rel="canonical"]')?.getAttribute('href'),
    ).toBe(`${SITE}/new-game`);
  });

  it('does not add a canonical or drop noindex on a private route', () => {
    const robots = document.createElement('meta');
    robots.setAttribute('name', 'robots');
    robots.setAttribute('content', 'noindex');
    document.head.appendChild(robots);

    service.applyRoute('/login');
    expect(title.getTitle()).toBe(`Sign in ${BRAND_SUFFIX}`);
    expect(document.head.querySelector('link[rel="canonical"]')).toBeNull();
    expect(
      document.head.querySelector('meta[name="robots"]')?.getAttribute('content'),
    ).toBe('noindex');
  });

  it('upgrades a live-score fallback once team names load, and keeps them across a query change', () => {
    service.applyRoute('/g/abc', 'Live basketball scoreboard', LIVE_SCORE_DESCRIPTION);
    expect(title.getTitle()).toBe(LIVE_SCORE_TITLE);

    service.setGameNames('abc', 'live', 'Lions', 'Hawks');
    expect(title.getTitle()).toBe(`Lions vs Hawks — live score ${BRAND_SUFFIX}`);
    expect(
      document.head.querySelector('link[rel="canonical"]')?.getAttribute('href'),
    ).toBe(`${SITE}/g/abc`);

    service.applyRoute(
      '/g/abc?display=big',
      'Live basketball scoreboard',
      LIVE_SCORE_DESCRIPTION,
    );
    expect(title.getTitle()).toBe(`Lions vs Hawks — live score ${BRAND_SUFFIX}`);
    expect(
      document.head.querySelector('link[rel="canonical"]')?.getAttribute('href'),
    ).toBe(`${SITE}/g/abc`);
  });

  it('clears team names when navigating to a different game', () => {
    service.setGameNames('abc', 'live', 'Lions', 'Hawks');
    service.applyRoute('/g/xyz', 'Live basketball scoreboard', LIVE_SCORE_DESCRIPTION);
    expect(title.getTitle()).toBe(LIVE_SCORE_TITLE);
  });
});

describe('GameboardTitleStrategy', () => {
  let router: Router;
  let title: Title;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          {
            path: 'new-game',
            title: 'New basketball scoreboard',
            data: {
              description:
                'Start a live scoreboard: create a new basketball scoreboard with team names and colours, then get a public link spectators can follow.',
            },
            component: StubPage,
          },
          {
            path: 'g/:gameID',
            title: 'Live basketball scoreboard',
            data: { description: LIVE_SCORE_DESCRIPTION },
            component: StubPage,
          },
          {
            path: 'login',
            title: 'Sign in',
            component: StubPage,
          },
        ]),
        { provide: TitleStrategy, useClass: GameboardTitleStrategy },
      ],
    });
    router = TestBed.inject(Router);
    title = TestBed.inject(Title);
    document.head.querySelector('meta[name="description"]')?.remove();
    document.head.querySelector('link[rel="canonical"]')?.remove();
    await router.navigateByUrl('/');
  });

  afterEach(() => {
    document.head.querySelector('meta[name="description"]')?.remove();
    document.head.querySelector('link[rel="canonical"]')?.remove();
  });

  it('applies route title, description and canonical on navigation', async () => {
    await router.navigateByUrl('/new-game');
    expect(title.getTitle()).toBe(`New basketball scoreboard ${BRAND_SUFFIX}`);
    expect(
      document.head
        .querySelector('meta[name="description"]')
        ?.getAttribute('content'),
    ).toContain('Start a live scoreboard');
    expect(
      document.head.querySelector('link[rel="canonical"]')?.getAttribute('href'),
    ).toBe(`${SITE}/new-game`);
  });

  it('uses the generic live-score title before team names load', async () => {
    await router.navigateByUrl('/g/abc');
    expect(title.getTitle()).toBe(LIVE_SCORE_TITLE);
    expect(
      document.head.querySelector('link[rel="canonical"]')?.getAttribute('href'),
    ).toBe(`${SITE}/g/abc`);
  });

  it('titles a private route without adding a canonical', async () => {
    await router.navigateByUrl('/login');
    expect(title.getTitle()).toBe(`Sign in ${BRAND_SUFFIX}`);
    expect(document.head.querySelector('link[rel="canonical"]')).toBeNull();
  });
});

describe('default fallback copy', () => {
  it('does not mention a game clock, fouls, player stats, brackets or offline mode', () => {
    const text = `${DEFAULT_TITLE} ${DEFAULT_DESCRIPTION} ${LIVE_SCORE_DESCRIPTION}`;
    expect(text).not.toMatch(/game clock|shot clock|foul|player stats|bracket|offline/i);
  });
});
