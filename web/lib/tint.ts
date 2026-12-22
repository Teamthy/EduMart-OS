// Card colours, used in rotation so neighbouring cards differ. Written out in full so the
// stylesheet compiler can see every class name.
const TINTS = ["bg-lavender", "bg-orange", "bg-sky", "bg-pink", "bg-mint"] as const;

export function tint(index: number): string {
  return TINTS[index % TINTS.length] ?? TINTS[0];
}
