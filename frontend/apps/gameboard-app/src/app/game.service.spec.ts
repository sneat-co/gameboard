import { TestBed } from '@angular/core/testing';
import { Firestore } from '@angular/fire/firestore';
import { SneatApiService } from '@sneat/api';
import { of, throwError } from 'rxjs';
import { vi } from 'vitest';
import { GameService } from './game.service';

// Scoring is an authenticated organizer mutation; this suite locks the client
// to SneatApiService.post and forbids a token-less transport downgrade.

const OK = { eventID: 'e1', applied: true, status: 'ok' };
const NOT_AUTH = 'User is not authenticated yet - no Firebase ID token';

function configure(post: ReturnType<typeof vi.fn>): {
  post: ReturnType<typeof vi.fn>;
  postAsAnonymous: ReturnType<typeof vi.fn>;
} {
  const postAsAnonymous = vi.fn().mockReturnValue(of(OK));
  TestBed.configureTestingModule({
    providers: [
      GameService,
      { provide: SneatApiService, useValue: { post, postAsAnonymous } },
      // GameService eagerly injects Firestore for the "my games" list
      // (getMyGames), which these appendEvent tests never exercise. Provide a
      // stub so the DI graph resolves without a live AngularFire Firestore.
      { provide: Firestore, useValue: {} },
    ],
  });
  return { post, postAsAnonymous };
}

describe('GameService.appendEvent', () => {
  it('uses authenticated post when a session is present', async () => {
    const { post, postAsAnonymous } = configure(
      vi.fn().mockReturnValue(of(OK)),
    );
    const svc = TestBed.inject(GameService);

    const res = await svc.append('g1', 'score', { side: 'home', points: 2 });

    expect(post).toHaveBeenCalledWith(
      'api4gameboard/games/g1/events',
      expect.objectContaining({ type: 'score', side: 'home', points: 2 }),
    );
    expect(postAsAnonymous).not.toHaveBeenCalled();
    expect(res.applied).toBe(true);
  });

  it('does not downgrade an unauthenticated scoring write to anonymous transport', async () => {
    const { post, postAsAnonymous } = configure(
      vi.fn().mockReturnValue(throwError(() => NOT_AUTH)),
    );
    const svc = TestBed.inject(GameService);

    await expect(svc.append('g1', 'status', { status: 'live' })).rejects.toBe(
      NOT_AUTH,
    );
    expect(post).toHaveBeenCalled();
    expect(postAsAnonymous).not.toHaveBeenCalled();
  });

  it('rethrows non-auth errors without falling back', async () => {
    const { postAsAnonymous } = configure(
      vi.fn().mockReturnValue(throwError(() => new Error('boom'))),
    );
    const svc = TestBed.inject(GameService);

    await expect(
      svc.append('g1', 'score', { side: 'home', points: 2 }),
    ).rejects.toThrow('boom');
    expect(postAsAnonymous).not.toHaveBeenCalled();
  });
});
