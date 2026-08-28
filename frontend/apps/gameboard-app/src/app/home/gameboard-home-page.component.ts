import { Component, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { IonButton } from '@ionic/angular/ion-button';
import { IonButtons } from '@ionic/angular/ion-buttons';
import { IonCard } from '@ionic/angular/ion-card';
import { IonCardContent } from '@ionic/angular/ion-card-content';
import { IonCardHeader } from '@ionic/angular/ion-card-header';
import { IonCardTitle } from '@ionic/angular/ion-card-title';
import { IonContent } from '@ionic/angular/ion-content';
import { IonHeader } from '@ionic/angular/ion-header';
import { IonMenuButton } from '@ionic/angular/ion-menu-button';
import { IonTitle } from '@ionic/angular/ion-title';
import { IonToolbar } from '@ionic/angular/ion-toolbar';
import { SneatAuthStateService } from '@sneat/auth-core';
import { UserRequiredFieldsService } from '@sneat/auth-ui';
import { SpacesCardComponent } from '@sneat/space-components';
import { SpaceService } from '@sneat/space-services';
import { map } from 'rxjs';

// Public landing page. Anonymous visitors get a New game CTA and cross-promo
// cards for the wider Sneat ecosystem; signed-in users additionally see their
// spaces (SpacesCard, which needs auth — hence gated on isSignedIn).
@Component({
  selector: 'gameboard-home-page',
  imports: [
    IonHeader,
    IonToolbar,
    IonTitle,
    IonContent,
    IonButtons,
    IonMenuButton,
    IonButton,
    IonCard,
    IonCardHeader,
    IonCardTitle,
    IonCardContent,
    RouterLink,
    SpacesCardComponent,
  ],
  // SpaceService and UserRequiredFieldsService are @Injectable() (not
  // providedIn:'root' before @sneat 0.9.1). The embedded SpacesCard -> SpacesList
  // chain needs both, so this root-level landing page provides them.
  providers: [SpaceService, UserRequiredFieldsService],
  template: `
    <ion-header>
      <ion-toolbar>
        <ion-buttons slot="start">
          <ion-menu-button />
        </ion-buttons>
        <ion-title>GameBoard.live</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content class="ion-padding">
      <ion-button expand="block" routerLink="/new-game">New game</ion-button>

      <!-- Basketball game invites MVP: organize → invite the roster → parents
           RSVP for their kid → roster fills. Anonymous-friendly, like new-game
           and chess (see game-invites/organize-game-page.component.ts). -->
      <ion-button expand="block" fill="outline" routerLink="/game-invites/new">
        🏀 Organize a game
      </ion-button>
      <ion-button expand="block" fill="clear" routerLink="/game-invites">
        My rosters
      </ion-button>

      <!-- The chess MVP (board + clock + OTB record) — playable right away,
           anonymous-friendly like new-game. -->
      <ion-button expand="block" fill="outline" routerLink="/chess">
        ♟ Play chess
      </ion-button>

      @if (isSignedIn()) {
        <ion-button expand="block" fill="outline" routerLink="/my/games">
          My games
        </ion-button>
        <sneat-spaces-card />
      }

      <!-- Cross-promo to the wider Sneat ecosystem. External links, new tab. -->
      <ion-card
        button
        href="https://sneat.team/"
        target="_blank"
        rel="noopener noreferrer"
      >
        <ion-card-header>
          <ion-card-title>Sneat.team</ion-card-title>
        </ion-card-header>
        <ion-card-content>Sports team management</ion-card-content>
      </ion-card>

      <ion-card
        button
        href="https://sneat.app/"
        target="_blank"
        rel="noopener noreferrer"
      >
        <ion-card-header>
          <ion-card-title>Sneat.app</ion-card-title>
        </ion-card-header>
        <ion-card-content>Super app for family management</ion-card-content>
      </ion-card>
    </ion-content>
  `,
})
export class GameboardHomePageComponent {
  private readonly authStateService = inject(SneatAuthStateService);

  protected readonly isSignedIn = toSignal(
    this.authStateService.authStatus.pipe(map((s) => s === 'authenticated')),
    { initialValue: false },
  );
}
