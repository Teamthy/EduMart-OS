import type { ReactNode } from "react";
import { Logo } from "@/components/site-header";

export default function AuthLayout({ children }: { children: ReactNode }) {
  return (
    <div className="mx-auto w-full max-w-md px-4 py-4">
      <Logo />
      <main id="main" className="mt-4">
        {children}
      </main>
    </div>
  );
}
