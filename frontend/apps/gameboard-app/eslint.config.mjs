import nx from '@nx/eslint-plugin';
import baseConfig from '../../eslint.config.mjs';

export default [
  ...nx.configs['flat/angular'],
  ...nx.configs['flat/angular-template'],
  ...baseConfig,
  {
    // Vendored Stockfish WASM worker build (public/stockfish/*.js, copied
    // verbatim from node_modules/stockfish/bin/ — see stockfish.service.ts) —
    // it's a served static asset, not app source, so it isn't linted.
    ignores: ['**/public/stockfish/**'],
  },
  {
    files: ['**/*.ts'],
    rules: {
      '@angular-eslint/directive-selector': [
        'error',
        {
          type: 'attribute',
          prefix: 'gameboard',
          style: 'camelCase',
        },
      ],
      'no-restricted-imports': [
        'error',
        {
          paths: [
            {
              name: '@ionic/angular',
              message:
                'Import Ionic components from focused public subpaths such as @ionic/angular/ion-*; use /common, /provide, or /lazy where applicable.',
            },
          ],
        },
      ],
      '@angular-eslint/component-selector': [
        'error',
        {
          type: 'element',
          prefix: 'gameboard',
          style: 'kebab-case',
        },
      ],
    },
  },
  {
    files: ['**/*.html'],
    // Override or add rules here
    rules: {},
  },
];
