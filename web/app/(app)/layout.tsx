import type { Metadata } from "next";
import type { ReactNode } from "react";
import { BottomNav } from "@/components/bottom-nav";
import { RequireSession } from "@/components/require-session";
import { SessionProvider } from "@/lib/session";

export const metadata: Metadata = { robots: { index: false } };

export default function AppLayout({ children }: { children: ReactNode }) {
  return (
    <SessionProvider>
      <RequireSession>
        <main id="main" className="page pb-28 pt-5">
          {children}
        </main>
        <BottomNav />
      </RequireSession>
    </SessionProvider>
  );
}
