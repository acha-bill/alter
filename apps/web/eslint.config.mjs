import { defineConfig, globalIgnores } from 'eslint/config'
import nextVitals from 'eslint-config-next/core-web-vitals'
import nextTs from 'eslint-config-next/typescript'

export default defineConfig([
  ...nextVitals,
  ...nextTs,
  {
    rules: {
      // Art comes from the manifest at its shipped size.
      '@next/next/no-img-element': 'off',
      'react/forbid-elements': ['error', { forbid: [{ element: 'select', message: 'No dropdowns in Alter. Use ChoiceGroup or Segmented.' }] }],
      '@typescript-eslint/no-explicit-any': 'error',
    },
  },
  globalIgnores(['.next/**', 'next-env.d.ts', 'lib/api/schema.d.ts', 'public/**']),
])
