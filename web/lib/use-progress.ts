"use client";

import { useEffect, useState } from "react";
import { unwrap, type Progress } from "@/lib/api/client";
import { api } from "@/lib/session";

export type ProgressState = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; data: Progress };

/** The signed-in student's dashboard, loaded once per screen. */
export function useProgress(): ProgressState {
  const [state, setState] = useState<ProgressState>({ status: "loading" });
  useEffect(() => {
    let cancelled = false;
    unwrap(api.GET("/v1/me/progress")).then(
      (data) => !cancelled && setState({ status: "ready", data }),
      (err: unknown) => !cancelled && setState({ status: "error", message: err instanceof Error ? err.message : "Something went wrong." }),
    );
    return () => {
      cancelled = true;
    };
  }, []);
  return state;
}
