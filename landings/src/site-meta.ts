/** Marketing copy used in <title>, meta description, and home JSON-LD. */

export const SITE = 'https://gameboard.live';

export const HOME_TITLE =
  'Online basketball scoreboard from a phone — GameBoard.live';

export const HOME_DESCRIPTION =
  'An online basketball scoreboard you run from your phone, show on a gym screen, and share with spectators at clubs, schools and community games.';

export const OG_IMAGE = '/og.png';

export const OG_IMAGE_ALT =
  'GameBoard.live scoreboard with a live clock and two team scores';

export const PAGE_META = {
  features: {
    title: 'Phone-controlled scoreboard features — GameBoard.live',
    description:
      'A phone-controlled scoreboard: live score, game clock, team names and colours, a big-screen display, and a spectator link for basketball clubs and schools.',
  },
  about: {
    title: 'Basketball scoreboard for clubs — GameBoard.live',
    description:
      'GameBoard.live is a basketball scoreboard for clubs, schools and community games. Keep score from a phone and share it on any screen you already have.',
  },
  pricing: {
    title: 'School basketball scoreboard pricing — GameBoard.live',
    description:
      'Compare plans for a basketball scoreboard for schools, clubs and tournaments. Free is listed at $0. Club and Tournament prices stay marked TBC.',
  },
  contact: {
    title: 'Contact the basketball scoreboard team — GameBoard.live',
    description:
      'Ask GameBoard.live about a phone-controlled scoreboard for a basketball club, school or community game, or email hello@gameboard.live for a reply.',
  },
  basketballScoreboard: {
    title: 'Basketball scoreboard for a basketball game — GameBoard.live',
    description:
      'A basketball scoreboard shows team scores, the period, game clock, fouls and timeouts in a basketball game. Clubs, schools and gyms can run one from a phone.',
  },
  onlineScoreboard: {
    title: 'Online scoreboard you open in a web browser — GameBoard.live',
    description:
      'An online scoreboard for a game: run it from a phone, show it on a TV or projector, and share a spectator link. Basketball scoring is live today.',
  },
  phoneControlledScoreboard: {
    title: 'Phone scoreboard controller for basketball — GameBoard.live',
    description:
      'Use your phone as a wireless scoreboard controller for basketball: show the board on a gym TV or projector and share a live link with spectators.',
  },
  guides: {
    title: 'Basketball scoreboard guides — GameBoard.live',
    description:
      'Guides to running a basketball scoreboard with GameBoard.live: keep score from a phone, show the live board on a gym screen, and share it with spectators.',
  },
  resources: {
    title: 'Basketball scorekeeper resources — GameBoard.live',
    description:
      "Printable basketball scorekeeper resources: a game-day checklist and a basketball score sheet for the scorer's table, to use with a GameBoard.live scoreboard.",
  },
  schools: {
    title: 'Classroom scoreboard for school basketball — GameBoard.live',
    description:
      'A school basketball scoreboard and classroom scoreboard for PE lessons and school games: an interactive scoreboard on a TV or projector. Share a spectator link.',
  },
  compareKeepTheScore: {
    title: 'GameBoard.live vs KeepTheScore: online basketball scoreboard',
    description:
      'GameBoard.live vs KeepTheScore compared for an online basketball scoreboard: phone control, gym TV display, spectator links, livestream overlays and pricing.',
  },
  notFound: {
    title: 'Basketball scoreboard page not found — GameBoard.live',
    description:
      'This address is not a GameBoard.live page. Visit the home page for the online basketball scoreboard built for clubs, schools and community games.',
  },
} as const;

/** Publisher node shared by every page that names the organization. */
export const ORGANIZATION_ID = `${SITE}/#organization`;

export const WEBSITE_ID = `${SITE}/#website`;

export const organizationJsonLd = {
  '@type': 'Organization',
  '@id': ORGANIZATION_ID,
  name: 'Sneat Co.',
  url: `${SITE}/`,
  logo: `${SITE}/favicon.svg`,
  email: 'hello@gameboard.live',
};

/**
 * Features that are implemented in the app today. Season stats, brackets and
 * tournament tools are labelled Future on the marketing pages and stay off
 * this list.
 */
const featureList = [
  'Live scoreboard controlled from a phone',
  'Big-screen display for a TV or projector',
  'Score and key game events recorded from a phone',
  'Team names when creating a game',
  'Shareable spectator link',
  'Public post-game recap',
  'Organizer console (sign-in required)',
  'Basketball game invites and parent RSVP',
  'Chess board (pass-and-play, computer, over-the-board clock)',
];

export const homeJsonLd = {
  '@context': 'https://schema.org',
  '@graph': [
    organizationJsonLd,
    {
      '@type': 'WebSite',
      '@id': WEBSITE_ID,
      name: 'GameBoard.live',
      url: `${SITE}/`,
      description: HOME_DESCRIPTION,
      publisher: { '@id': ORGANIZATION_ID },
    },
    {
      '@type': 'SoftwareApplication',
      '@id': `${SITE}/#app`,
      name: 'GameBoard.live',
      applicationCategory: 'SportsApplication',
      operatingSystem: 'Web',
      url: `${SITE}/`,
      image: `${SITE}/og.png`,
      description:
        'An online basketball scoreboard for clubs, schools and community games. Run the score from a phone, show it on a big screen, and share a live link.',
      featureList,
      // /pricing lists Free at $0, and the app has no paid gate. Club and
      // Tournament stay marked TBC, so they are not offers.
      offers: {
        '@type': 'Offer',
        price: '0',
        priceCurrency: 'USD',
      },
      publisher: { '@id': ORGANIZATION_ID },
    },
  ],
};

export function breadcrumbListJsonLd(crumbs: readonly { name: string; item: string }[]) {
  return {
    '@type': 'BreadcrumbList',
    itemListElement: crumbs.map((crumb, index) => ({
      '@type': 'ListItem',
      position: index + 1,
      name: crumb.name,
      item: crumb.item,
    })),
  };
}

/** One marketing page, a Home breadcrumb, and the shared organization when asked. */
export function marketingPageJsonLd(options: {
  type: 'WebPage' | 'AboutPage' | 'ContactPage';
  name: string;
  description: string;
  /** Extensionless site path, e.g. "/features". */
  path: string;
  breadcrumbName: string;
  includeOrganization?: boolean;
}) {
  const url = `${SITE}${options.path}`;
  const page = {
    '@type': options.type,
    '@id': `${url}#webpage`,
    name: options.name,
    description: options.description,
    url,
    isPartOf: { '@id': WEBSITE_ID },
    publisher: { '@id': ORGANIZATION_ID },
  };
  return {
    '@context': 'https://schema.org',
    '@graph': [
      page,
      ...(options.includeOrganization ? [organizationJsonLd] : []),
      breadcrumbListJsonLd([
        { name: 'Home', item: `${SITE}/` },
        { name: options.breadcrumbName, item: url },
      ]),
    ],
  };
}
