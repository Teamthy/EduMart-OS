import type { Metadata } from "next";
import type { ReactNode } from "react";
import { AdminShell } from "@/components/admin/admin-shell";
import { SessionProvider } from "@/lib/session";

export const metadata: Metadata = { title: { default: "Admin", template: "%s · Edumart admin" }, robots: { index: false, follow: false } };

// The admin area has its own frame, apart from the student tabs. It is laid out for a laptop,
// where questions are written, and stays usable on a phone.
export default function AdminLayout({ children }: { children: ReactNode }) {
  return (
    <SessionProvider>
      <AdminShell>{children}</AdminShell>
    </SessionProvider>
  );
}
