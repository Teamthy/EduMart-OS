import type { Metadata } from "next";
import type { ReactNode } from "react";
import { BottomNav } from "@/components/bottom-nav";
import { InstallPrompt } from "@/components/install-prompt";
import { BackgroundSync } from "@/components/offline/background-sync";
import { RequireSession } from "@/components/require-session";
import { SessionProvider } from "@/lib/session";

export const metadata: Metadata = { robots: { index: false } };

// Phone: one column above a floating tab bar. Desktop: a 220-wide side menu, with the content
// centred in the remaining space and no wider than 1040.
export default function AppLayout({ children }: { children: ReactNode }) {
  return (
    <SessionProvider>
      <RequireSession>
        <div className="lg:pl-63">
          <main id="main" className="mx-auto w-full max-w-3xl px-5 pt-4 pb-28 lg:max-w-[67rem] lg:px-8 lg:pt-8 lg:pb-10">
            {children}
          </main>
        </div>
        <BottomNav />
        <BackgroundSync />
        <InstallPrompt />
      </RequireSession>
    </SessionProvider>
  );
}
