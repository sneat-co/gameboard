/** Marketing copy used in <title>, meta description, and home JSON-LD. */

export const SITE = 'https://gameboard.live';

export const HOME_TITLE =
  'Online basketball scoreboard from a phone — GameBoard.live';

export const HOME_DESCRIPTION =
  'An online basketball scoreboard you run from a phone, show on a TV or projector, and share a spectator link. A scoreboard online for clubs and schools.';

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
    title: 'Basketball scoreboard: clubs, schools, gyms — GameBoard.live',
    description:
      "A basketball scoreboard shows both teams' scores, the period and the game clock. Clubs, schools and gyms run one on GameBoard.live from a phone.",
  },
  phoneControlledScoreboard: {
    title: 'Control a scoreboard from your phone — GameBoard.live',
    description:
      'How to run a phone controlled basketball scoreboard: set up a game, open the controller, show the board on a gym TV and share a spectator link.',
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
  notFound: {
    title: 'Basketball scoreboard page not found — GameBoard.live',
    description:
      'This address is not a GameBoard.live page. Visit the home page for the online basketball scoreboard built for clubs, schools and community games.',
  },
} as const;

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
    {
      '@type': 'Organization',
      '@id': `${SITE}/#organization`,
      name: 'GameBoard.live',
      url: `${SITE}/`,
      logo: `${SITE}/favicon.svg`,
      email: 'hello@gameboard.live',
    },
    {
      '@type': 'WebSite',
      '@id': `${SITE}/#website`,
      name: 'GameBoard.live',
      url: `${SITE}/`,
      description: HOME_DESCRIPTION,
      publisher: { '@id': `${SITE}/#organization` },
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
      publisher: { '@id': `${SITE}/#organization` },
    },
  ],
};
