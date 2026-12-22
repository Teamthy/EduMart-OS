"use client";

import { useEffect } from "react";
import { restoreFontScale } from "@/lib/font-scale";

export function FontScale() {
  useEffect(restoreFontScale, []);
  return null;
}
