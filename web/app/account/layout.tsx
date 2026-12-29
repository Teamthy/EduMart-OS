import type { Metadata } from "next";
import type { ReactNode } from "react";
import { SessionProvider } from "@/lib/session";

export const metadata: Metadata = { title: "Delete your account", robots: { index: false } };

// Outside the signed-in layout on purpose: that one sends anyone without a session to the
// sign-in page, and the last thing this page says is said to someone who no longer has one.
export default function AccountLayout({ children }: { children: ReactNode }) {
  return <SessionProvider>{children}</SessionProvider>;
}
