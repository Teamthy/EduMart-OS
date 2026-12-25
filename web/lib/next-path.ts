/**
 * Where to go after signing in: the `next` address if it is a page of this site, else home. An
 * address of another site is never followed.
 */
export function nextPath(search: string, origin: string): string {
  const next = new URLSearchParams(search).get("next");
  if (!next || !next.startsWith("/")) return "/home";
  try {
    const url = new URL(next, origin);
    return url.origin === origin ? url.pathname + url.search : "/home";
  } catch {
    return "/home";
  }
}
