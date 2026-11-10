import { expect, test } from '@playwright/test';
import {
  getE2EUser,
  injectFirebaseAuth,
  mintEmulatorUser,
} from './support/firebase-auth';

type Invite = {
  gameId: string;
  liveGameId: string;
  roster: Array<{ playerId: string; inviteToken: string }>;
};

type FirestoreInviteDocument = {
  fields: {
    roster: {
      arrayValue: {
        values: Array<{
          mapValue: { fields: Record<string, unknown> };
        }>;
      };
    };
  };
};

// This uses the actual gameboardd + Auth/Firestore emulator stack. gameboardd's
// development identity creates the coach record; the browser begins signed out
// and is then seeded with an Auth-emulator parent account for the return.
test('real-stack: targeted RSVP stays private, resumes once after auth, and hands parent to Telegram follow', async ({
  browser,
  page,
  request,
}) => {
  const coach = await getE2EUser();
  const create = await request.post('/v0/api4gameboard/game-invites', {
    data: {
      sport: 'basketball',
      teamName: 'U14 Girls',
      scheduledMs: 1_700_000_000_000,
      playersNeeded: 2,
      organizerName: 'Coach Alex',
      roster: [
        { name: 'Ann', guardianName: "Ann's mom" },
        { name: 'Bo', guardianName: "Bo's dad" },
      ],
    },
    headers: { Authorization: `Bearer ${coach.idToken}` },
  });
  expect(create.status(), await create.text()).toBe(201);
  const invite = (await create.json()) as Invite;
  const ann = invite.roster[0];
  const bo = invite.roster[1];
  const heldLegacyToken = Buffer.from(
    JSON.stringify({ gameId: invite.gameId, playerId: ann.playerId }),
  ).toString('base64url');

  // Model an invite persisted before server-minted roster tokens existed by
  // removing Ann's token from the aggregate only. Its old opaque mapping stays
  // intact, exactly like an already-held parent URL during the cutover.
  const firestoreHost =
    process.env['FIRESTORE_EMULATOR_HOST'] || '127.0.0.1:8080';
  const firestoreURL = `http://${firestoreHost}/v1/projects/demo-gameboard/databases/(default)/documents/ext/gameboard/gameInvites/${invite.gameId}`;
  const storedResponse = await request.get(firestoreURL);
  expect(storedResponse.status(), await storedResponse.text()).toBe(200);
  const stored = (await storedResponse.json()) as FirestoreInviteDocument;
  delete stored.fields.roster.arrayValue.values[0].mapValue.fields[
    'inviteToken'
  ];
  const removeToken = await request.patch(
    `${firestoreURL}?updateMask.fieldPaths=roster`,
    { data: { fields: { roster: stored.fields.roster } } },
  );
  expect(removeToken.status(), await removeToken.text()).toBe(200);

  // A coach opening that legacy roster can still use the visible Copy invite
  // action. The browser calls the authenticated ensure endpoint, receives only
  // a new opaque token, and shows the copied-link output.
  const appBaseURL =
    process.env['BASE_URL'] ||
    `http://localhost:${process.env['GAMEBOARD_E2E_PORT'] || '4200'}`;
  const coachContext = await browser.newContext();
  const coachPage = await coachContext.newPage();
  await injectFirebaseAuth(coachPage, coach);
  await coachPage.goto(`${appBaseURL}/game-invites/${invite.gameId}`);
  const copyButton = coachPage.getByTestId(`copy-invite-${ann.playerId}`);
  await expect(copyButton).toBeVisible({ timeout: 20_000 });
  const [mintResponse] = await Promise.all([
    coachPage.waitForResponse(
      (response) =>
        response.request().method() === 'POST' &&
        response
          .url()
          .endsWith(
            `/game-invites/${invite.gameId}/roster/${ann.playerId}/invite-token`,
          ),
    ),
    copyButton.click(),
  ]);
  expect(mintResponse.status(), await mintResponse.text()).toBe(200);
  const minted = (await mintResponse.json()) as { inviteToken: string };
  expect(Object.keys(minted)).toEqual(['inviteToken']);
  expect(minted.inviteToken).not.toBe(ann.inviteToken);
  expect(minted.inviteToken).not.toBe(heldLegacyToken);
  expect(minted.inviteToken).not.toContain(invite.gameId);
  expect(minted.inviteToken).not.toContain(ann.playerId);
  await expect(coachPage.locator('ion-toast[color="success"]')).toContainText(
    `/game-invites/rsvp/${minted.inviteToken}`,
  );
  const mintedRead = await request.get(
    `/v0/api4gameboard/game-invites/by-token/${minted.inviteToken}`,
  );
  expect(mintedRead.status(), await mintedRead.text()).toBe(200);
  expect((await mintedRead.json()).targetPlayerId).toBe(ann.playerId);
  await coachContext.close();

  const parent = await mintEmulatorUser(
    `parent-${Date.now()}@example.test`,
    process.env['FIREBASE_AUTH_EMULATOR_HOST'] || '127.0.0.1:9099',
  );
  // The login page now waits for a matching Sneat user record before it
  // returns to the RSVP. Give this Auth-emulator identity its record in the
  // Firestore emulator, as a real completed account would have.
  const userRecord = await request.patch(
    `http://${firestoreHost}/v1/projects/demo-sneat-app/databases/(default)/documents/users/${parent.uid}`,
    { data: { fields: { title: { stringValue: "Ann's mom" } } } },
  );
  expect(userRecord.status(), await userRecord.text()).toBe(200);

  // Distinct Auth-emulator identities prove the server—not the event source—
  // controls scoring: parent is forbidden, creating coach is allowed.
  const liveEvent = {
    eventID: `live-${Date.now()}`,
    type: 'status',
    source: 'timekeeper',
    status: 'live',
    wallClockMs: Date.now(),
  };
  const parentScore = await request.post(
    `/v0/api4gameboard/games/${invite.liveGameId}/events`,
    { data: liveEvent, headers: { Authorization: `Bearer ${parent.idToken}` } },
  );
  expect(parentScore.status(), await parentScore.text()).toBe(403);
  const coachScore = await request.post(
    `/v0/api4gameboard/games/${invite.liveGameId}/events`,
    { data: liveEvent, headers: { Authorization: `Bearer ${coach.idToken}` } },
  );
  expect(coachScore.status(), await coachScore.text()).toBe(201);

  // The parent's already-held legacy URL still resolves publicly after the
  // coach minted a replacement, but exposes no scoring id, guardian, other
  // minor, or capability token in its payload.
  const tokenRead = await request.get(
    `/v0/api4gameboard/game-invites/by-token/${encodeURIComponent(heldLegacyToken)}`,
  );
  expect(tokenRead.status(), await tokenRead.text()).toBe(200);
  const publicPayload = await tokenRead.json();
  expect(publicPayload.targetPlayerId).toBe(ann.playerId);
  expect(publicPayload.game.liveGameId).toBeUndefined();
  expect(publicPayload.followGameId).toBe(invite.liveGameId);
  expect(publicPayload.game.roster).toHaveLength(1);
  expect(publicPayload.game.roster[0].playerId).toBe(ann.playerId);
  expect(JSON.stringify(publicPayload)).not.toContain("Ann's mom");
  expect(JSON.stringify(publicPayload)).not.toContain("Bo's dad");
  expect(JSON.stringify(publicPayload)).not.toContain(bo.playerId);
  expect(JSON.stringify(publicPayload)).not.toContain(bo.inviteToken);
  expect(JSON.stringify(publicPayload.game)).not.toContain(invite.liveGameId);

  const link = `/game-invites/rsvp/${encodeURIComponent(heldLegacyToken)}`;
  await page.goto(link);
  await expect(page.locator('gameboard-rsvp-page')).toBeVisible({
    timeout: 20_000,
  });
  await expect(page.getByText('RSVPing for Ann')).toBeVisible();
  await page
    .locator('ion-input[label="Your name (parent/guardian)"] input')
    .fill("Ann's mom");
  await page.locator('ion-chip', { hasText: 'Maybe' }).click();
  await page
    .locator('ion-textarea[label="Note (optional)"] textarea')
    .fill('School pickup first');
  await page.getByTestId('submit-rsvp').click();

  // No account is needed to fill, but the mutation routes through login with
  // this exact held token and stores the draft only under that token key.
  await page.waitForURL(/\/login/, { timeout: 20_000 });
  expect(page.url()).toContain(heldLegacyToken);
  const saved = await page.evaluate(
    (token) => localStorage.getItem(`gameboard.rsvp-draft.${token}`),
    heldLegacyToken,
  );
  expect(saved).toContain(ann.playerId);
  expect(saved).toContain('School pickup first');

  // Sign in through the real form so the login page sees a fresh sign-in and
  // follows its return path after the user record is ready. Injecting an
  // already-authenticated session here would correctly keep the user on login.
  await page.getByRole('textbox', { name: 'Email' }).fill(parent.email);
  await page.getByRole('textbox', { name: 'Password' }).fill('test1234');
  await page.getByRole('button', { name: 'Sign in with password' }).click();
  await expect(page.getByTestId('confirmation')).toBeVisible({
    timeout: 20_000,
  });
  await expect(page.getByTestId('confirmation')).toContainText('Ann');
  await expect(page.getByTestId('confirmation')).toContainText('Maybe');
  const telegram = page.getByTestId('telegram-follow');
  await expect(telegram).toHaveJSProperty(
    'href',
    `https://t.me/GameBoardLiveBot?start=f_game_${invite.liveGameId}`,
  );

  // The resumed POST wrote exactly one response, and clearing the draft means a
  // reload cannot automatically repeat it.
  const roster = await request.get(
    `/v0/api4gameboard/game-invites/${invite.gameId}`,
    { headers: { Authorization: `Bearer ${coach.idToken}` } },
  );
  expect(roster.status(), await roster.text()).toBe(200);
  const organizerView = await roster.json();
  expect(organizerView.responses[ann.playerId]).toMatchObject({
    status: 'maybe',
    respondedBy: "Ann's mom",
    note: 'School pickup first',
  });
  expect(Object.keys(organizerView.responses)).toHaveLength(1);
  await page.reload();
  await expect(page.getByTestId('confirmation')).not.toBeVisible();
  const afterReload = await request.get(
    `/v0/api4gameboard/game-invites/${invite.gameId}`,
    { headers: { Authorization: `Bearer ${coach.idToken}` } },
  );
  expect(Object.keys((await afterReload.json()).responses)).toHaveLength(1);
});
