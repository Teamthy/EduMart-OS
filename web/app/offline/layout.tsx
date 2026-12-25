import type { Metadata } from "next";
import type { ReactNode } from "react";
import { SessionProvider } from "@/lib/session";

export const metadata: Metadata = { title: "Offline practice", robots: { index: false } };

// Outside the signed-in layout on purpose: that one waits for the API to say who the student
// is, and this page has to open without it.
export default function OfflineLayout({ children }: { children: ReactNode }) {
  return <SessionProvider>{children}</SessionProvider>;
}
