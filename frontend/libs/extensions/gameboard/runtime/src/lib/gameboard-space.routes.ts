import { Route } from '@angular/router';
import { SpaceComponentBaseParams } from '@sneat/space-components';
import { templateRoutes } from './gameboard-routing';
import { GameboardSpaceMenuComponent } from './space-menu/gameboard-space-menu.component';

export function gameboardSpaceRoutes(): Route[] {
  return [{
    path: '',
    providers: [SpaceComponentBaseParams],
    children: [
      { path: '', component: GameboardSpaceMenuComponent, outlet: 'menu' },
      { path: '', pathMatch: 'full', redirectTo: 'lists' },
      ...templateRoutes,
    ],
  }];
}
