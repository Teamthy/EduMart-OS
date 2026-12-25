import { publicConfig } from "@/lib/config";
import { unwrap } from "@/lib/api/client";
import { api } from "@/lib/session";
import type { DownloadContent, SetRecord } from "./record";
import { save } from "./store";

function toDataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(reader.result as string);
    reader.onerror = () => reject(reader.error ?? new Error("could not read the picture"));
    reader.readAsDataURL(blob);
  });
}

/** Brings each picture into the set, so a diagram is there when the connection is not. */
async function withPictures(content: DownloadContent): Promise<DownloadContent> {
  const urls = [...new Set(content.set.questions.flatMap((q) => (q.image ? [q.image.url] : [])))];
  const pictures = new Map<string, string>();
  for (const url of urls) {
    const response = await fetch(publicConfig.apiUrl + url);
    if (!response.ok) throw new Error("A picture could not be downloaded.");
    pictures.set(url, await toDataUrl(await response.blob()));
  }
  const questions = content.set.questions.map((q) => (q.image ? { ...q, image: { ...q.image, url: pictures.get(q.image.url)! } } : q));
  return { ...content, set: { ...content.set, questions } };
}

export async function keep(userId: string, content: DownloadContent): Promise<SetRecord> {
  const record = await save(userId, await withPictures(content));
  // Asks the browser not to clear it when space runs low. It may say no; the set is still saved.
  void navigator.storage?.persist?.().catch(() => undefined);
  return record;
}

/** Fetches a download the student already has, which costs nothing. */
export async function getAgain(userId: string, id: string): Promise<SetRecord> {
  return keep(userId, await unwrap(api.GET("/v1/downloads/{downloadId}/content", { params: { path: { downloadId: id } } })));
}
