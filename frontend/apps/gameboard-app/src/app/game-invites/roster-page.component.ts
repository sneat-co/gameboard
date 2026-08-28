import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { map } from 'rxjs';
import { IonBackButton } from '@ionic/angular/ion-back-button';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonCardHeader } from '@ionic/angular/ion-card-header';
import { IonCardSubtitle } from '@ionic/angular/ion-card-subtitle';
import { IonCardTitle } from '@ionic/angular/ion-card-title';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonInput } from '@ionic/angular/ion-input';
import { IonItem } from '@ionic/angular/ion-item';
import { IonLabel } from '@ionic/angular/ion-label';
import { IonList } from '@ionic/angular/ion-list';
import { IonNote } from '@ionic/angular/ion-note';
import { IonSpinner } from '@ionic/angular/ion-spinner';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { ToastController } from '@ionic/angular/toast-controller';
import { GameInviteDoc, SPORTS } from './game-invite-contract';
import { buildInviteLink, buildTelegramFollowLink } from './invite-token';
import { GameInviteService } from './game-invite.service';
import {
  computeRosterFill,
  computeRosterFillForDoc,
  RosterFillRow,
} from './roster-fill';

/**
 * Roster / coach console — `game-invites/:gameId`. The organizer's view after
 * creating a game: player-specific invite links, the fill count, and the
 * roster grouped going/maybe/out/no-reply (the roadmap doc MVP item 4).
 *
 * Reads/writes go through GameInviteService (the real HTTP backend) with no
 * live listener, so a "Refresh" action re-fetches — standing in for what
 * would be a real-time rsvp-express/eventius subscription once that
 * write-back is wired for real.
 */
@Component({
  selector: 'gameboard-roster-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    RouterLink,
    IonHeader,
    IonToolbar,
    IonTitle,
    IonButtons,
    IonBackButton,
    IonContent,
    IonCard,
    IonCardHeader,
    IonCardTitle,
    IonCardSubtitle,
    IonCardContent,
    IonItem,
    IonInput,
    IonLabel,
    IonList,
    IonNote,
    IonButton,
    IonSpinner,
  ],
  template: `
    @if (loading()) {
      <ion-content class="ion-padding">
        <ion-spinner name="dots" data-testid="loading" />
      </ion-content>
    } @else if (doc(); as doc) {
      <ion-header>
        <ion-toolbar>
          <ion-buttons slot="start">
            <ion-back-button defaultHref="/game-invites"></ion-back-button>
          </ion-buttons>
          <ion-title>{{ doc.teamName }}</ion-title>
          <ion-buttons slot="end">
            <ion-button routerLink="/game-invites">All games</ion-button>
          </ion-buttons>
        </ion-toolbar>
      </ion-header>

      <ion-content class="ion-padding">
        <ion-card>
          <ion-card-header>
            <ion-card-title>{{ teaser() }}</ion-card-title>
            @if (doc.recurring.enabled) {
              <ion-card-subtitle
                >Repeats every {{ doc.recurring.weekday }} at
                {{ doc.recurring.time }}</ion-card-subtitle
              >
            }
          </ion-card-header>
          <ion-card-content>
            <p class="fill-label" data-testid="fill-label">
              {{ fill().fillLabel }}
            </p>

            @if (doc.liveGameId) {
              <ion-button
                expand="block"
                fill="outline"
                [href]="telegramFollowLink()"
                target="_blank"
                rel="noopener noreferrer"
                data-testid="telegram-follow"
              >
                Follow this game in Telegram
              </ion-button>
              <ion-note class="hint"
                >Telegram opens GameBoardLiveBot for this game. Follow there to
                receive live and final updates.</ion-note
              >
              <ion-button
                expand="block"
                fill="outline"
                [routerLink]="['/g', doc.liveGameId, 'console']"
                data-testid="open-live-console"
                >Open live scoring console</ion-button
              >
            } @else {
              <ion-note class="hint" data-testid="live-game-pending"
                >Live scoring is not available for this older invite
                yet.</ion-note
              >
            }
          </ion-card-content>
        </ion-card>

        <h3 class="section-title">
          Roster ({{ fill().total }})
          <ion-button
            fill="clear"
            size="small"
            (click)="refresh()"
            data-testid="refresh"
            >↻ Refresh</ion-button
          >
        </h3>

        @if (fill().total === 0) {
          <ion-note class="hint" data-testid="empty-roster"
            >No players on the roster yet — add one below to create that
            player's private RSVP link.</ion-note
          >
        } @else {
          @for (group of groups(); track group.key) {
            @if (group.rows.length > 0) {
              <ion-note class="group-title">{{ group.label }}</ion-note>
              <ion-list [attr.data-testid]="'group-' + group.key">
                @for (row of group.rows; track row.player.playerId) {
                  <ion-item>
                    <ion-label>
                      <h2>
                        {{ row.player.name
                        }}{{
                          row.player.jersey ? ' #' + row.player.jersey : ''
                        }}
                      </h2>
                      @if (row.response) {
                        <ion-note
                          >{{ row.response.respondedBy }}
                          @if (row.response.note) {
                            — "{{ row.response.note }}"
                          }
                        </ion-note>
                      } @else if (row.player.guardianName) {
                        <ion-note
                          >Parent: {{ row.player.guardianName }}</ion-note
                        >
                      }
                    </ion-label>
                    <ion-button
                      slot="end"
                      fill="outline"
                      size="small"
                      [disabled]="copyingPlayerId() === row.player.playerId"
                      (click)="copyPlayerLink(row.player.playerId)"
                      [attr.data-testid]="'copy-invite-' + row.player.playerId"
                      >{{
                        copyingPlayerId() === row.player.playerId
                          ? 'Preparing link…'
                          : 'Copy invite'
                      }}</ion-button
                    >
                  </ion-item>
                }
              </ion-list>
            }
          }
        }

        <h3 class="section-title">Add a player</h3>
        <ion-item>
          <ion-input
            label="Player name"
            labelPlacement="stacked"
            placeholder="e.g. Lily"
            [ngModel]="draftName()"
            (ngModelChange)="draftName.set($event)"
          />
          <ion-input
            label="Jersey #"
            labelPlacement="stacked"
            class="jersey-input"
            [ngModel]="draftJersey()"
            (ngModelChange)="draftJersey.set($event)"
          />
        </ion-item>
        <ion-item>
          <ion-input
            label="Parent name (optional)"
            labelPlacement="stacked"
            placeholder="e.g. Maria (mom)"
            [ngModel]="draftGuardian()"
            (ngModelChange)="draftGuardian.set($event)"
          />
        </ion-item>
        <ion-button
          fill="outline"
          expand="block"
          size="small"
          [disabled]="!draftName().trim()"
          (click)="addPlayer()"
          data-testid="add-player"
        >
          + Add to roster
        </ion-button>
      </ion-content>
    } @else {
      <ion-header>
        <ion-toolbar>
          <ion-buttons slot="start">
            <ion-back-button defaultHref="/game-invites"></ion-back-button>
          </ion-buttons>
          <ion-title>Game not found</ion-title>
        </ion-toolbar>
      </ion-header>
      <ion-content class="ion-padding">
        <ion-note data-testid="not-found"
          >This game could not be found on this device.</ion-note
        >
      </ion-content>
    }
  `,
  styles: `
    .fill-label {
      font-size: 1.1rem;
      font-weight: 600;
      margin: 0 0 0.75rem;
    }
    .hint {
      display: block;
      margin: 0.5rem 0 0;
      font-size: 0.8rem;
    }
    .section-title {
      margin: 1.25rem 1rem 0.25rem;
      font-size: 1rem;
      display: flex;
      align-items: center;
      justify-content: space-between;
    }
    .group-title {
      display: block;
      margin: 0.75rem 1rem 0.25rem;
      font-weight: 600;
      text-transform: uppercase;
      font-size: 0.7rem;
      letter-spacing: 0.04em;
    }
    .jersey-input {
      max-width: 6rem;
    }
  `,
})
export class RosterPageComponent {
  private readonly route = inject(ActivatedRoute);
  private readonly toasts = inject(ToastController);
  private readonly gameInviteService = inject(GameInviteService);

  private readonly gameId = toSignal(
    this.route.paramMap.pipe(map((p) => p.get('gameId') ?? '')),
    { initialValue: this.route.snapshot.paramMap.get('gameId') ?? '' },
  );

  // Bumped on every mutating action to force a re-fetch from the backend —
  // stands in for a real-time subscription (see class doc).
  private readonly version = signal(0);

  protected readonly doc = signal<GameInviteDoc | null>(null);
  protected readonly loading = signal(true);

  constructor() {
    effect(() => {
      const id = this.gameId();
      this.version(); // re-run on every refresh()/mutation, not just navigation
      if (!id) {
        this.doc.set(null);
        this.loading.set(false);
        return;
      }
      this.loading.set(true);
      this.gameInviteService.getGameInvite(id).then(
        (d) => {
          this.doc.set(d);
          this.loading.set(false);
        },
        () => {
          // 404 (removed/never existed) or a network error — either way the
          // template's "not found" branch covers it (states.md's not-found
          // state doubles as the offline/error state here, same as the
          // localStorage-era "not found on this device" copy it replaces).
          this.doc.set(null);
          this.loading.set(false);
        },
      );
    });
  }

  protected readonly fill = computed(() => {
    const doc = this.doc();
    return doc ? computeRosterFillForDoc(doc) : computeRosterFill([], {}, 0);
  });

  protected readonly teaser = computed(() => {
    const doc = this.doc();
    if (!doc) return '';
    const sport = SPORTS.find((s) => s.id === doc.sport);
    const when = doc.scheduledMs
      ? new Date(doc.scheduledMs).toLocaleString(undefined, {
          weekday: 'short',
          month: 'short',
          day: 'numeric',
          hour: 'numeric',
          minute: '2-digit',
        })
      : 'TBD';
    const where = doc.venue ? ` at ${doc.venue}` : '';
    const vs = doc.opponentName ? ` vs ${doc.opponentName}` : '';
    return `${sport?.emoji ?? '🎮'} ${doc.teamName}${vs} — ${when}${where}`;
  });

  protected readonly groups = computed(() => {
    const f = this.fill();
    return [
      {
        key: 'going',
        label: 'Going',
        rows: f.going as readonly RosterFillRow[],
      },
      {
        key: 'maybe',
        label: 'Maybe',
        rows: f.maybe as readonly RosterFillRow[],
      },
      { key: 'out', label: 'Out', rows: f.out as readonly RosterFillRow[] },
      {
        key: 'no-reply',
        label: 'No reply yet',
        rows: f.noReply as readonly RosterFillRow[],
      },
    ];
  });

  protected readonly draftName = signal('');
  protected readonly draftJersey = signal('');
  protected readonly draftGuardian = signal('');
  protected readonly copyingPlayerId = signal('');

  protected refresh(): void {
    this.version.update((v) => v + 1);
  }

  protected async addPlayer(): Promise<void> {
    const name = this.draftName().trim();
    const id = this.gameId();
    if (!name || !id) return;
    try {
      await this.gameInviteService.addRosterPlayer(id, {
        name,
        jersey: this.draftJersey().trim() || undefined,
        guardianName: this.draftGuardian().trim() || undefined,
      });
      this.draftName.set('');
      this.draftJersey.set('');
      this.draftGuardian.set('');
      this.refresh();
    } catch {
      // Never fail silently on a user-initiated add (states.md "surface
      // failures").
      const toast = await this.toasts.create({
        message: 'Could not add the player. Please try again.',
        duration: 4000,
        color: 'danger',
      });
      await toast.present();
    }
  }

  protected telegramFollowLink(): string {
    return buildTelegramFollowLink(this.doc()?.liveGameId ?? '');
  }

  protected async copyPlayerLink(playerId: string): Promise<void> {
    const gameId = this.gameId();
    const player = this.doc()?.roster.find((p) => p.playerId === playerId);
    if (!gameId || !player) {
      await this.showCopyError();
      return;
    }

    this.copyingPlayerId.set(playerId);
    try {
      let token = player.inviteToken;
      if (!token) {
        const provisioned =
          await this.gameInviteService.ensureRosterPlayerInviteToken(
            gameId,
            playerId,
          );
        token = provisioned.inviteToken;
        if (!token) throw new Error('invite token response was empty');
        this.doc.update((doc) =>
          doc
            ? {
                ...doc,
                roster: doc.roster.map((row) =>
                  row.playerId === playerId
                    ? { ...row, inviteToken: token }
                    : row,
                ),
              }
            : doc,
        );
      }
      await this.copy(buildInviteLink(this.origin(), token));
    } catch {
      await this.showCopyError();
    } finally {
      if (this.copyingPlayerId() === playerId) {
        this.copyingPlayerId.set('');
      }
    }
  }

  private async showCopyError(): Promise<void> {
    const toast = await this.toasts.create({
      message: 'Could not prepare the invite link. Please try again.',
      duration: 4000,
      color: 'danger',
    });
    await toast.present();
  }

  // The root-mounted Worker serves this app on the whole gameboard.live zone.
  // document.baseURI keeps the link correct for local preview too.
  private origin(): string {
    if (typeof document === 'undefined') return '';
    return document.baseURI.replace(/\/+$/, '');
  }

  private async copy(link: string): Promise<void> {
    try {
      await navigator.clipboard?.writeText(link);
    } catch {
      // Clipboard API can be unavailable (older browsers / permissions); the
      // toast below still shows the link so the organizer can select it.
    }
    const toast = await this.toasts.create({
      message: `Invite link copied: ${link}`,
      duration: 4000,
      color: 'success',
    });
    await toast.present();
  }
}
