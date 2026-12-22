"use client";

// The student's text size is remembered on the device so that screens outside the signed-in
// shell (the practice screen) use it too. Signing out removes it with the rest of our storage.
const KEY = "edumart-font-scale";

export function applyFontScale(scale: number): void {
  document.documentElement.style.setProperty("--font-scale", String(scale));
  try {
    window.localStorage.setItem(KEY, String(scale));
  } catch {
    // Storage may be unavailable; the size still applies to this page.
  }
}

export function restoreFontScale(): void {
  let stored: string | null = null;
  try {
    stored = window.localStorage.getItem(KEY);
  } catch {
    return;
  }
  const scale = Number(stored);
  if (stored && scale >= 0.85 && scale <= 1.6) {
    document.documentElement.style.setProperty("--font-scale", String(scale));
  } else {
    document.documentElement.style.removeProperty("--font-scale");
  }
}
