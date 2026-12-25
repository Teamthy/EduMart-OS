import type { Pricing } from "@/lib/api/client";
import { formatNaira } from "@/lib/format";

type Limits = Pick<Pricing, "topupMinNaira" | "topupMaxNaira">;
export type Amount = { ok: true; naira: number } | { ok: false; error: string };

/** What the student typed, as whole naira. The API checks it again; this only saves a round trip. */
export function readAmount(text: string, limits: Limits): Amount {
  const digits = text.replace(/[₦,\s]/g, "");
  if (!digits) return { ok: false, error: "Choose or type an amount." };
  if (!/^\d+$/.test(digits)) return { ok: false, error: "Type a whole number of naira, such as 750." };
  const naira = Number(digits);
  if (naira < limits.topupMinNaira) return { ok: false, error: `The smallest top-up is ${formatNaira(limits.topupMinNaira)}.` };
  if (naira > limits.topupMaxNaira) return { ok: false, error: `The largest top-up is ${formatNaira(limits.topupMaxNaira)}.` };
  return { ok: true, naira };
}

/** The points an amount gives at today's rate. */
export function pointsFor(naira: number, pricing: Pick<Pricing, "pointsPerNaira">): number {
  return naira * pricing.pointsPerNaira;
}

/** Whether an address may be opened as a checkout page. Anything but http(s) is refused. */
export function isWebAddress(address: string | undefined): address is string {
  if (!address) return false;
  try {
    const { protocol } = new URL(address);
    return protocol === "https:" || protocol === "http:";
  } catch {
    return false;
  }
}
