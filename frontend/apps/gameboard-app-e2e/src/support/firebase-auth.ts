import type { Page } from '@playwright/test';

export const EMULATOR_API_KEY = 'emulator-does-not-need-api-key';
export const APP_NAME = '[DEFAULT]';
export const AUTH_IDB_KEY = `firebase:authUser:${EMULATOR_API_KEY}:${APP_NAME}`;

export interface SeededUser {
  uid: string;
  email: string;
  idToken: string;
  refreshToken: string;
}

let e2eUser: Promise<SeededUser> | undefined;

/** One coach account shared by ordinary E2E helpers in this Playwright worker. */
export function getE2EUser(): Promise<SeededUser> {
  e2eUser ??= mintEmulatorUser(`coach-${crypto.randomUUID()}@example.test`);
  return e2eUser;
}

/** Mint an Auth-emulator account without needing an OAuth or email-link UI. */
export async function mintEmulatorUser(
  email: string,
  authEmulatorHost = process.env['FIREBASE_AUTH_EMULATOR_HOST'] ||
    '127.0.0.1:9099',
): Promise<SeededUser> {
  const response = await fetch(
    `http://${authEmulatorHost}/identitytoolkit.googleapis.com/v1/accounts:signUp?key=any`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        email,
        password: 'test1234',
        returnSecureToken: true,
      }),
    },
  );
  if (!response.ok) {
    throw new Error(
      `mint emulator user: ${response.status} ${await response.text()}`,
    );
  }
  const body = (await response.json()) as {
    localId: string;
    idToken: string;
    refreshToken: string;
  };
  return {
    uid: body.localId,
    email,
    idToken: body.idToken,
    refreshToken: body.refreshToken,
  };
}

/** Seed Firebase's IndexedDB persistence before the next app navigation. */
export async function injectFirebaseAuth(
  page: Page,
  user: SeededUser,
): Promise<void> {
  const nowMs = Date.now();
  const value = {
    uid: user.uid,
    email: user.email,
    emailVerified: true,
    isAnonymous: false,
    displayName: null,
    photoURL: null,
    phoneNumber: null,
    tenantId: null,
    providerData: [
      {
        providerId: 'password',
        uid: user.email,
        displayName: null,
        email: user.email,
        phoneNumber: null,
        photoURL: null,
      },
    ],
    stsTokenManager: {
      refreshToken: user.refreshToken,
      accessToken: user.idToken,
      expirationTime: nowMs + 3_600_000,
    },
    createdAt: String(nowMs),
    lastLoginAt: String(nowMs),
    apiKey: EMULATOR_API_KEY,
    appName: APP_NAME,
  };
  await page.addInitScript(
    ([key, persisted]) =>
      new Promise<void>((resolve, reject) => {
        const open = indexedDB.open('firebaseLocalStorageDb', 1);
        open.onupgradeneeded = () => {
          if (!open.result.objectStoreNames.contains('firebaseLocalStorage')) {
            open.result.createObjectStore('firebaseLocalStorage', {
              keyPath: 'fbase_key',
            });
          }
        };
        open.onerror = () => reject(open.error);
        open.onsuccess = () => {
          const db = open.result;
          const transaction = db.transaction(
            'firebaseLocalStorage',
            'readwrite',
          );
          transaction.objectStore('firebaseLocalStorage').put({
            fbase_key: key,
            value: persisted,
          });
          transaction.oncomplete = () => {
            db.close();
            resolve();
          };
          transaction.onerror = () => reject(transaction.error);
        };
      }),
    [AUTH_IDB_KEY, value] as const,
  );
}
