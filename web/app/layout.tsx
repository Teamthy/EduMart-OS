import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { FontScale } from "@/components/font-scale";
import { publicConfig } from "@/lib/config";
import { fontVariables } from "./fonts";
import "./globals.css";

export const metadata: Metadata = {
  metadataBase: new URL(publicConfig.siteUrl),
  title: { default: "Edumart — JAMB and WAEC practice", template: "%s · Edumart" },
  description:
    "Practise for JAMB UTME and WAEC WASSCE with explained answers, timed mock exams and a plan for your weak topics. Built for slow connections.",
  applicationName: "Edumart",
  appleWebApp: { capable: true, title: "Edumart", statusBarStyle: "default" },
  formatDetection: { telephone: false },
};

export const viewport: Viewport = {
  themeColor: "#f4f4f1",
  width: "device-width",
  initialScale: 1,
  // Zooming stays enabled: disabling it is an accessibility failure.
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en-NG" className={fontVariables}>
      <body>
        <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:left-2 focus:top-2 focus:z-50 focus:rounded-full focus:bg-white focus:px-4 focus:py-3 focus:font-semibold">
          Skip to content
        </a>
        <FontScale />
        {children}
      </body>
    </html>
  );
}
