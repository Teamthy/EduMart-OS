import type { NextConfig } from "next";

const dev = process.env.NODE_ENV === "development";
const origin = (url: string | undefined, fallback: string) => new URL(url || fallback).origin;
const api = origin(process.env.NEXT_PUBLIC_API_URL, "http://localhost:8080");
const auth = origin(process.env.NEXT_PUBLIC_AUTH_URL, "http://localhost:9999");

// What a page may load and where it may send anything. Were a script ever injected, it could
// reach only our own API and sign-in service. Inline scripts stay allowed: Next.js puts the
// page's data in them, and the way to avoid that (a fresh code per request) would mean no page
// could be served ready-made, which slow connections depend on.
const contentSecurityPolicy = [
  "default-src 'self'",
  `script-src 'self' 'unsafe-inline'${dev ? " 'unsafe-eval'" : ""}`,
  "style-src 'self' 'unsafe-inline'",
  `img-src 'self' data: blob: ${api}`,
  "font-src 'self'",
  `connect-src 'self' ${api} ${auth}${dev ? " ws:" : ""}`,
  "worker-src 'self'",
  "manifest-src 'self'",
  "object-src 'none'",
  "base-uri 'none'",
  "form-action 'self'",
  "frame-ancestors 'none'",
].join("; ");

const config: NextConfig = {
  output: "standalone",
  poweredByHeader: false,
  reactStrictMode: true,
  async headers() {
    return [
      {
        source: "/(.*)",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Content-Security-Policy", value: contentSecurityPolicy },
          { key: "Cross-Origin-Opener-Policy", value: "same-origin" },
          // Browsers ignore this over plain http, so it does no harm on a developer's machine.
          { key: "Strict-Transport-Security", value: "max-age=63072000; includeSubDomains" },
          { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
        ],
      },
    ];
  },
};

export default config;
