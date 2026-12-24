/**
 * PRAVARA'S SCENE TIER: the MADFAM ecosystem's one device check for 3D
 * (`@madfam/scene-tier`, solarpunk-foundry `packages/scene-tier`, vendored
 * unedited in `lib/scene-tier-vendor/` with `SOURCE.json`), under Pravara's
 * own storage key.
 *
 * Pravara's 3D views are tools, where 3D is the task: the factory floor
 * (`components/factory-floor/FactoryFloor3D.tsx`), the G-code viewer
 * (`components/gcode/GCodeVisualization.tsx`) and the multi-tool view
 * (`components/visualization/MultiToolVisualization.tsx`). Withholding a
 * viewport would withhold the product, so they use the capability half only
 * (`readToolCapability()` below, through `hooks/useToolCapability.ts`):
 *   - `still`: a plain sentence saying why this device cannot draw the 3D
 *     view (no WebGL2, only a software renderer, or below the minimum).
 *   - `lite`: pixel ratio 1.
 *   - `full`: everything.
 * Reduced motion stops idle animations and camera easing; it never hides a
 * viewport. Pravara has no presentation 3D scene today, so it ships no
 * `<head>` bootstrap; add `buildSceneTierBootstrap({ storageKey:
 * PRAVARA_TIER_KEY })` to the root layout when one arrives.
 */
import { capabilityTier, probeWebgl, readCheapSignals } from '@/lib/scene-tier-vendor';
import type { Tier } from '@/lib/scene-tier-vendor';

export const PRAVARA_TIER_KEY = 'pravara.scene_tier.v1';

/** Why a viewer cannot draw, in words an operator can act on. */
export type StillReason = 'no-webgl2' | 'software-renderer' | 'small-device';

export interface ToolCapability {
  /** `still`: cannot draw the 3D view; `lite`: pixel ratio 1; `full`: everything. */
  readonly tier: Tier;
  readonly reason: StillReason | null;
  /** Stops idle animations and camera easing; never hides a viewport. */
  readonly reducedMotion: boolean;
}

/**
 * What a 3D tool view may draw: `probeWebgl()` (one WebGL2 context with
 * `failIfMajorPerformanceCaveat`, released at once) and `capabilityTier()`,
 * which sets reduced motion, reduced data and crawler status aside. Client only.
 */
export function readToolCapability(): ToolCapability {
  const signals = readCheapSignals(window);
  const probe = probeWebgl();
  const tier = capabilityTier({
    ...signals,
    webgl2: probe.webgl2,
    softwareRenderer: probe.softwareRenderer,
  });
  let reason: StillReason | null = null;
  if (tier === 'still') {
    reason = !probe.webgl2 ? 'no-webgl2' : probe.softwareRenderer ? 'software-renderer' : 'small-device';
  }
  return { tier, reason, reducedMotion: signals.reducedMotion };
}

/** The plain sentence a 3D view shows when it cannot draw. */
export function toolStillMessage(reason: StillReason | null): string {
  if (reason === 'no-webgl2') return 'This browser cannot show the 3D view: WebGL2 is not available.';
  if (reason === 'software-renderer') {
    return 'This device cannot show the 3D view: it has no graphics acceleration (only a software renderer).';
  }
  return 'This device cannot show the 3D view: it is below the minimum memory or processor for it.';
}

export type { Tier };
