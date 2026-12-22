import type { MetadataRoute } from "next";
import { publicConfig } from "@/lib/config";

export default function robots(): MetadataRoute.Robots {
  return {
    rules: [{ userAgent: "*", allow: "/", disallow: ["/home", "/practice", "/mocks", "/progress", "/profile", "/welcome", "/try", "/admin"] }],
    sitemap: `${publicConfig.siteUrl}/sitemap.xml`,
  };
}
