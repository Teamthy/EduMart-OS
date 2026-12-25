"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { ApiError, createApi, unwrap, type Profile, type ProfileUpdate } from "@/lib/api/client";
import { accessToken, authClient, signOut as authSignOut } from "@/lib/auth";
import { publicConfig } from "@/lib/config";
import { applyFontScale, restoreFontScale } from "@/lib/font-scale";
import { clearGuestToken, guestToken } from "@/lib/guest";

export const api = createApi(publicConfig.apiUrl, accessToken, undefined, guestToken);

type SessionState =
  | { status: "loading" }
  | { status: "signed-out" }
  | { status: "error"; message: string }
  | { status: "ready"; profile: Profile };

type SessionValue = SessionState & {
  reload: () => Promise<void>;
  update: (changes: ProfileUpdate) => Promise<Profile>;
  /** Shows a balance the API has just given everywhere the session's balance is shown. */
  noteBalance: (balance: number) => void;
  signOut: () => Promise<void>;
};

const SessionContext = createContext<SessionValue | null>(null);

export function SessionProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<SessionState>({ status: "loading" });

  const reload = useCallback(async () => {
    try {
      if (!(await accessToken())) {
        setState({ status: "signed-out" });
        return;
      }
      const profile = await unwrap(api.GET("/v1/me"));
      // A practice set done as a guest in this browser session moves into the account.
      const trial = guestToken();
      if (trial) {
        await api.POST("/v1/me/claim-guest", { body: { token: trial } }).catch(() => undefined);
        clearGuestToken();
      }
      setState({ status: "ready", profile });
    } catch (err) {
      if (err instanceof ApiError && err.code === "unauthenticated") {
        await authSignOut();
        setState({ status: "signed-out" });
        return;
      }
      setState({ status: "error", message: err instanceof Error ? err.message : "Something went wrong." });
    }
  }, []);

  useEffect(() => {
    void reload();
    const { data } = authClient().onAuthStateChange((event) => {
      if (event === "SIGNED_OUT") setState({ status: "signed-out" });
    });
    return () => data.subscription.unsubscribe();
  }, [reload]);

  // Apply the student's text size to the whole document, and remember it on this device.
  const fontScale = state.status === "ready" ? state.profile.settings.fontScale : undefined;
  useEffect(() => {
    if (fontScale !== undefined) applyFontScale(fontScale);
  }, [fontScale]);

  const noteBalance = useCallback((balance: number) => {
    setState((s) => (s.status === "ready" && s.profile.wallet?.balance !== balance ? { status: "ready", profile: { ...s.profile, wallet: { balance } } } : s));
  }, []);

  const value = useMemo<SessionValue>(
    () => ({
      ...state,
      reload,
      noteBalance,
      update: async (changes) => {
        const profile = await unwrap(api.PATCH("/v1/me", { body: changes }));
        setState({ status: "ready", profile });
        return profile;
      },
      signOut: async () => {
        await authSignOut();
        restoreFontScale();
        setState({ status: "signed-out" });
      },
    }),
    [state, reload, noteBalance],
  );

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): SessionValue {
  const value = useContext(SessionContext);
  if (!value) throw new Error("useSession must be used inside SessionProvider");
  return value;
}
