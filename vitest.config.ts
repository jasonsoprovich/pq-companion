import { defineConfig } from 'vitest/config'

// Unit tests for pure frontend helpers (frontend/src/**/*.test.ts). No DOM:
// keep tested logic out of components.
export default defineConfig({
  test: {
    include: ['frontend/src/**/*.test.ts'],
    environment: 'node',
  },
})
