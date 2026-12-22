/** The API's limit on the text of one import file. */
export const MAX_IMPORT_BYTES = 2 * 1024 * 1024;

export type ImportFormat = "csv" | "json";

export type FileCheck = { ok: true; format: ImportFormat } | { ok: false; message: string };

/** Decides, before anything is sent, whether a chosen file can be an import. */
export function checkImportFile(file: { name: string; size: number }): FileCheck {
  const ext = file.name.toLowerCase().match(/\.([a-z0-9]+)$/)?.[1];
  if (ext !== "csv" && ext !== "json") {
    return { ok: false, message: "Choose a .csv or .json file. In Excel, use Save as → CSV UTF-8." };
  }
  if (file.size === 0) return { ok: false, message: "That file is empty." };
  if (file.size > MAX_IMPORT_BYTES) {
    return { ok: false, message: `That file is ${formatBytes(file.size)}. The limit is 2 MB: split it into smaller files.` };
  }
  return { ok: true, format: ext };
}

/** The size of a text once encoded as UTF-8, which is what the limit counts. */
export function utf8Bytes(text: string): number {
  return new TextEncoder().encode(text).length;
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} bytes`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
