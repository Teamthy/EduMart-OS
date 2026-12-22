"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { ApiError, createApi, unwrap, type Profile, type ProfileUpdate } from "@/lib/api/client";
import { accessToken, authClient, signOut as authSignOut } from "@/lib/auth";
import { publicConfig } from "@/lib/config";

export const api = createApi(publicConfig.apiUrl, accessToken);

type SessionState =
  | { status: "loading" }
  | { status: "signed-out" }
  | { status: "error"; message: string }
  | { status: "ready"; profile: Profile };

type SessionValue = SessionState & {
  reload: () => Promise<void>;
  update: (changes: ProfileUpdate) => Promise<Profile>;
  signOut: () => Promise<void>;
};

const SessionContext = createContext<SessionValue | null>(null);

export function SessionProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<SessionState>({ status: "loading" });

  const reload = useCallback(async () => {
    if (!(await accessToken())) {
      setState({ status: "signed-out" });
      return;
    }
    try {
      setState({ status: "ready", profile: await unwrap(api.GET("/v1/me")) });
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

  // Apply the student's text size to the whole document.
  const fontScale = state.status === "ready" ? state.profile.settings.fontScale : 1;
  useEffect(() => {
    document.documentElement.style.setProperty("--font-scale", String(fontScale));
    return () => {
      document.documentElement.style.removeProperty("--font-scale");
    };
  }, [fontScale]);

  const value = useMemo<SessionValue>(
    () => ({
      ...state,
      reload,
      update: async (changes) => {
        const profile = await unwrap(api.PATCH("/v1/me", { body: changes }));
        setState({ status: "ready", profile });
        return profile;
      },
      signOut: async () => {
        await authSignOut();
        setState({ status: "signed-out" });
      },
    }),
    [state, reload],
  );

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): SessionValue {
  const value = useContext(SessionContext);
  if (!value) throw new Error("useSession must be used inside SessionProvider");
  return value;
}
