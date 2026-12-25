"use client";

import { GoTrueClient, type Session } from "@supabase/auth-js";
import { publicConfig } from "@/lib/config";

// The browser talks to Supabase Auth for one thing only: signing in. All data comes from the
// Go API, which verifies the access token this client holds.
let client: GoTrueClient | undefined;

export function authClient(): GoTrueClient {
  client ??= new GoTrueClient({
    url: publicConfig.authUrl,
    headers: publicConfig.authAnonKey ? { apikey: publicConfig.authAnonKey, Authorization: `Bearer ${publicConfig.authAnonKey}` } : {},
    storageKey: "edumart-auth",
    autoRefreshToken: true,
    persistSession: true,
    detectSessionInUrl: true,
    flowType: "pkce",
  });
  return client;
}

/** The current access token, refreshed if it was about to expire. Null when signed out. */
export async function accessToken(): Promise<string | null> {
  const { data } = await authClient().getSession();
  return data.session?.access_token ?? null;
}

export type AuthResult = { ok: true; session: Session | null } | { ok: false; message: string };

function friendly(message: string | undefined, status?: number): string {
  const m = (message ?? "").toLowerCase();
  if (m.includes("invalid login credentials")) return "That email or password is not correct.";
  if (m.includes("already registered") || m.includes("already been registered")) return "An account with that email already exists. Sign in instead.";
  if (m.includes("password")) return "Choose a password of at least 8 characters.";
  if (m.includes("email not confirmed")) return "Confirm your email address first. Check your inbox for our message.";
  if (status === 429 || m.includes("rate limit")) return "Too many attempts. Wait a minute and try again.";
  if (m.includes("fetch") || m.includes("network")) return "You appear to be offline. Check your connection and try again.";
  return "We could not do that just now. Please try again.";
}

export async function signUp(email: string, password: string, firstName: string): Promise<AuthResult> {
  const { data, error } = await authClient().signUp({
    email,
    password,
    options: { data: { first_name: firstName }, emailRedirectTo: `${window.location.origin}/welcome` },
  });
  if (error) return { ok: false, message: friendly(error.message, error.status) };
  return { ok: true, session: data.session };
}

export async function signIn(email: string, password: string): Promise<AuthResult> {
  const { data, error } = await authClient().signInWithPassword({ email, password });
  if (error) return { ok: false, message: friendly(error.message, error.status) };
  return { ok: true, session: data.session };
}

export async function signInWithGoogle(next = "/home"): Promise<AuthResult> {
  const { error } = await authClient().signInWithOAuth({
    provider: "google",
    options: { redirectTo: `${window.location.origin}${next}` },
  });
  if (error) return { ok: false, message: friendly(error.message, error.status) };
  return { ok: true, session: null };
}

/**
 * Signs out on this device only, and removes everything Edumart stored in the browser, so the
 * next student to use a shared phone starts clean.
 */
export async function signOut(): Promise<void> {
  await authClient().signOut({ scope: "local" });
  for (const key of Object.keys(window.localStorage)) {
    if (key.startsWith("edumart-")) window.localStorage.removeItem(key);
  }
}
