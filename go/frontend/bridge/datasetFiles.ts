// Replacement for src/ui/datasetFiles.ts (swapped in by cmd/buildfrontend): the same bundled datasets, imported as text by
// the Go build tool instead of through a Vite-only feature.
import { parseManifest } from '../../../src/io/datasets';
import type { ManifestResult } from '../../../src/io/datasets';
import flu2022 from '../../../datasets/ut-flu-hosp-2022-23.csv';
import flu2024 from '../../../datasets/ut-flu-hosp-2024-25.csv';
import manifestText from '../../../datasets/manifest.json';
import synthetic from '../../../datasets/synthetic-seir-weekly.csv';

const files: Record<string, string> = {
  'ut-flu-hosp-2022-23.csv': flu2022,
  'ut-flu-hosp-2024-25.csv': flu2024,
  'synthetic-seir-weekly.csv': synthetic,
};

export const manifest: ManifestResult = parseManifest(manifestText as unknown as string);

/** Raw CSV text of a bundled file by file name, or undefined. */
export function bundledCsv(file: string): string | undefined {
  return files[file];
}
