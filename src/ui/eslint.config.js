// Lint rules that the TypeScript compiler cannot check: React hook usage and
// accessibility. `npm run lint` runs this after `tsc --noEmit`.
import js from '@eslint/js'
import jsxA11y from 'eslint-plugin-jsx-a11y'
import reactHooks from 'eslint-plugin-react-hooks'
import globals from 'globals'
import tseslint from 'typescript-eslint'

export default tseslint.config(
  { ignores: ['dist', 'node_modules', 'test-results', 'playwright-report'] },
  {
    files: ['src/**/*.{ts,tsx}', 'e2e/**/*.ts'],
    extends: [js.configs.recommended, ...tseslint.configs.recommended, jsxA11y.flatConfigs.recommended],
    plugins: { 'react-hooks': reactHooks },
    languageOptions: { globals: globals.browser },
    rules: {
      // Only the classic rules. v7's recommended set adds React Compiler
      // rules (no setState in effects, no ref access in render, ...) that
      // guide code written for the compiler; this app does not use it.
      'react-hooks/rules-of-hooks': 'error',
      'react-hooks/exhaustive-deps': 'warn',
      // tsc (noUnusedLocals/Parameters) already reports these.
      '@typescript-eslint/no-unused-vars': 'off',
      // autoFocus is only used on an input the user has just opened (inline
      // rename, filter popout, a new name field), where focus belongs.
      'jsx-a11y/no-autofocus': 'off',
      // Scrollable regions must be keyboard-focusable to scroll.
      'jsx-a11y/no-noninteractive-tabindex': ['error', { roles: ['region'], tags: [] }],
      // Option labels wrap their input plus a title and hint in nested spans.
      'jsx-a11y/label-has-associated-control': ['error', { depth: 3 }],
    },
  },
  {
    // Playwright tests run in Node; their fixture callback is named `use`.
    files: ['e2e/**/*.ts'],
    languageOptions: { globals: globals.node },
    rules: { 'react-hooks/rules-of-hooks': 'off' },
  },
)
