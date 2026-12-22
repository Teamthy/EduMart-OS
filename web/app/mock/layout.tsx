import type { Metadata } from "next";
import type { ReactNode } from "react";

export const metadata: Metadata = { title: "Mock exam", robots: { index: false } };

export default function MockLayout({ children }: { children: ReactNode }) {
  return children;
}
