import type { MetadataRoute } from "next";
import { listExamSubjects, listExams } from "@/lib/api/server";
import { publicConfig } from "@/lib/config";

// Built on request so that building the site does not need the API to be running.
export const dynamic = "force-dynamic";

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const base = publicConfig.siteUrl;
  const entries: MetadataRoute.Sitemap = [{ url: base }, { url: `${base}/privacy` }, { url: `${base}/terms` }];
  for (const exam of await listExams()) {
    entries.push({ url: `${base}/exams/${exam.code}` });
    for (const subject of (await listExamSubjects(exam.code)) ?? []) {
      entries.push({ url: `${base}/exams/${exam.code}/${subject.slug}` });
    }
  }
  return entries;
}
