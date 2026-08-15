import { RsvpStatus } from './game-invite-contract';

interface RsvpDraft {
  readonly playerId: string;
  readonly guardianName: string;
  readonly status: RsvpStatus;
  readonly note: string;
}

const keyFor = (token: string) => `gameboard.rsvp-draft.${token}`;

export function loadRsvpDraft(token: string): RsvpDraft | null {
  if (!token || typeof localStorage === 'undefined') return null;
  try {
    const value = JSON.parse(
      localStorage.getItem(keyFor(token)) ?? '',
    ) as RsvpDraft;
    return value && typeof value.playerId === 'string' ? value : null;
  } catch {
    return null;
  }
}

export function saveRsvpDraft(token: string, draft: RsvpDraft): void {
  if (!token || typeof localStorage === 'undefined') return;
  localStorage.setItem(keyFor(token), JSON.stringify(draft));
}

export function clearRsvpDraft(token: string): void {
  if (token && typeof localStorage !== 'undefined')
    localStorage.removeItem(keyFor(token));
}
