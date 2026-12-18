"use client";

import type { ReactNode } from "react";
import { toolStillMessage, type StillReason } from "@/lib/scene-tier";

/**
 * What a 3D tool view shows when this device cannot draw it (the scene tier's
 * `still`, `lib/scene-tier.ts`): a plain sentence, and the view's non-3D path
 * when it has one.
 */
export function ViewerUnavailable({
  reason,
  children,
}: {
  reason: StillReason | null;
  children?: ReactNode;
}) {
  return (
    <div className="flex h-full w-full flex-col items-center justify-center gap-3 bg-muted/30 p-6 text-center">
      <p role="status" className="text-sm text-muted-foreground">
        {toolStillMessage(reason)}
      </p>
      {children}
    </div>
  );
}
