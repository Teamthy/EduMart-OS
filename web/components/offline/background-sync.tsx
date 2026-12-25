"use client";

import { useEffect } from "react";
import { storedUserId } from "@/lib/auth";
import { saveApp } from "@/lib/offline/worker";

/**
 * Sends offline answers from anywhere in the app, on opening it and when the connection
 * returns. Someone who has never downloaded a set does not even load the code for it.
 */
export function BackgroundSync() {
  useEffect(() => {
    const run = () => {
      const userId = storedUserId();
      if (!userId || !window.localStorage.getItem("edumart-offline")) return;
      void saveApp();
      void import("@/lib/offline/sync").then((m) => m.syncNow(userId)).catch(() => undefined);
    };
    run();
    window.addEventListener("online", run);
    return () => window.removeEventListener("online", run);
  }, []);
  return null;
}
