/**
 * Where to go after signing in: the `next` address if it is a page of this site, else home. An
 * address of another site is never followed.
 */
export function nextPath(search: string, origin: string): string {
  const next = new URLSearchParams(search).get("next");
  if (!next || !next.startsWith("/")) return "/home";
  try {
    const url = new URL(next, origin);
    const path = url.pathname + url.search;
    // Judge what is returned, not only what came in: "/.//evil.example" is of this site, but its
    // path is "//evil.example", which a browser reads as another site.
    return url.origin === origin && !path.startsWith("//") ? path : "/home";
  } catch {
    return "/home";
  }
}
