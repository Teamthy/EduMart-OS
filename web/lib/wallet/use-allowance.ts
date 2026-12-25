"use client";

import { useCallback, useEffect, useState } from "react";
import { unwrap, type Pricing, type Wallet } from "@/lib/api/client";
import { api } from "@/lib/session";

export type Allowance = { wallet: Wallet; pricing: Pricing };

async function load(): Promise<Allowance> {
  const [wallet, pricing] = await Promise.all([unwrap(api.GET("/v1/me/wallet")), unwrap(api.GET("/v1/pricing"))]);
  return { wallet, pricing };
}

/**
 * The student's points and free questions beside the prices. It only helps to ask in advance: it
 * stays null if it cannot be loaded, and everything still works from the API's own answers.
 */
export function useAllowance(): { allowance: Allowance | null; refresh: () => Promise<Allowance> } {
  const [allowance, setAllowance] = useState<Allowance | null>(null);
  const refresh = useCallback(async () => {
    const latest = await load();
    setAllowance(latest);
    return latest;
  }, []);
  useEffect(() => {
    void refresh().catch(() => undefined);
  }, [refresh]);
  return { allowance, refresh };
}
