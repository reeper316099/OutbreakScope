import { defineConfig } from 'vitest/config';

// Runs the JavaScript baseline benchmark (single thread, plain Node) that the Go port is compared against.
export default defineConfig({
  test: { include: ['bench/js/**/*.bench-run.ts'], environment: 'node', testTimeout: 600_000 },
});
