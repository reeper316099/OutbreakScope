// The bundled datasets, compiled into the app as text by the Go build tool (no file reads or network at run time).
import { parseManifest } from '../io/datasets';
import type { ManifestResult } from '../io/datasets';
import flu2022 from '../../datasets/ut-flu-hosp-2022-23.csv';
import flu2024 from '../../datasets/ut-flu-hosp-2024-25.csv';
import manifestText from '../../datasets/manifest.json';
import synthetic from '../../datasets/synthetic-seir-weekly.csv';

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
