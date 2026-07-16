import { GAMEBOARD_SERVICE } from '@sneat/extension-gameboard-contract';
import { ListService } from './impl-services';
import { provideGameboard } from './provide-gameboard';

describe('provideGameboard', () => {
  it('provides ListService and binds it to GAMEBOARD_SERVICE', () => {
    const providers = provideGameboard();
    expect(providers).toContain(ListService);
    expect(providers).toContainEqual({
      provide: GAMEBOARD_SERVICE,
      useExisting: ListService,
    });
  });
});
