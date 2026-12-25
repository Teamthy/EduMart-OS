/** The most data the offline page takes. The build (scripts/build-sw.mjs) fails above this. */
export const APP_BYTES = 900_000;

/** Whether a service worker applies here at all. Development runs without one. */
function supported(): boolean {
  return process.env.NODE_ENV === "production" && typeof navigator !== "undefined" && "serviceWorker" in navigator;
}

export async function appSaved(): Promise<boolean> {
  if (!supported()) return true;
  return Boolean((await navigator.serviceWorker.getRegistration().catch(() => undefined))?.active);
}

/** Saves the offline page on the phone. False if it did not finish, in which case ask again later. */
export async function saveApp(waitMs = 60_000): Promise<boolean> {
  if (!supported()) return true;
  try {
    await navigator.serviceWorker.register("/sw.js", { updateViaCache: "none" });
  } catch {
    // Fails offline too, where an earlier one may already be in place.
    return appSaved();
  }
  return Promise.race([navigator.serviceWorker.ready.then(() => true), new Promise<boolean>((resolve) => setTimeout(() => resolve(false), waitMs))]);
}
