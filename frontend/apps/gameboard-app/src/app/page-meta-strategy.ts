import { inject, Injectable } from '@angular/core';
import {
  ActivatedRouteSnapshot,
  RouterStateSnapshot,
  TitleStrategy,
} from '@angular/router';
import { PageMetaService } from './page-meta';

/**
 * Applies a unique document title, meta description, and (on public routes)
 * a self-canonical from the route `title` / `data.description` on every
 * navigation. Private routes stay noindex (robots-policy is unchanged).
 */
@Injectable()
export class GameboardTitleStrategy extends TitleStrategy {
  private readonly pageMeta = inject(PageMetaService);

  public override updateTitle(snapshot: RouterStateSnapshot): void {
    const leaf = deepest(snapshot.root);
    const description =
      typeof leaf.data['description'] === 'string'
        ? leaf.data['description']
        : undefined;
    this.pageMeta.applyRoute(
      snapshot.url,
      this.buildTitle(snapshot),
      description,
    );
  }
}

function deepest(node: ActivatedRouteSnapshot): ActivatedRouteSnapshot {
  let current = node;
  while (current.firstChild) current = current.firstChild;
  return current;
}
