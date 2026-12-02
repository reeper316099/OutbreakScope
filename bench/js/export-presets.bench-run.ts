import { writeFileSync } from 'node:fs';
import { it } from 'vitest';
import { PRESETS } from '../../src/sim/presets';

// One-off generator: writes the TypeScript presets as JSON so the Go port embeds exactly the same sourced values.
it('exports the presets', () => {
  writeFileSync('go/internal/sim/presets.json', JSON.stringify(PRESETS, null, 2) + '\n');
});
