"use client";

import { useEffect, useState } from "react";
import { readToolCapability, type ToolCapability } from "@/lib/scene-tier";

/**
 * This device's capability for a 3D tool view (`lib/scene-tier.ts`): `null`
 * during SSR and the first render, then `still` / `lite` / `full` with the
 * reason and the reduced-motion preference. Probes WebGL2 once per mount.
 */
export function useToolCapability(): ToolCapability | null {
  const [capability, setCapability] = useState<ToolCapability | null>(null);
  useEffect(() => {
    setCapability(readToolCapability());
  }, []);
  return capability;
}
