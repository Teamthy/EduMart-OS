import type { Metadata } from "next";
import { ImportBatchView } from "@/components/admin/import-batch";

export const metadata: Metadata = { title: "Import" };

export default async function ImportBatchPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <ImportBatchView key={id} id={id} />;
}
