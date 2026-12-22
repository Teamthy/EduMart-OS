"use client";

// The free trial's token lives in sessionStorage: it lasts for this browser tab's session
// only, which is the period in which signing up keeps the trial's result.
const KEY = "edumart-guest-token";

export function guestToken(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.sessionStorage.getItem(KEY);
  } catch {
    return null;
  }
}

export function saveGuestToken(token: string): void {
  try {
    window.sessionStorage.setItem(KEY, token);
  } catch {
    // Private browsing may refuse storage; the trial then lasts until the page is closed.
  }
}

export function clearGuestToken(): void {
  try {
    window.sessionStorage.removeItem(KEY);
  } catch {
    // Nothing to clear.
  }
}
