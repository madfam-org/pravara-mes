"use client";

/**
 * Auth bridge — maps Janua SDK to the session shape used by Pravara-MES.
 *
 * All 20+ consumer files access `session?.accessToken`, `session?.user?.tenantId`,
 * `session?.user?.role`, etc.  This bridge preserves that interface so every
 * import { usePravaraSession } from "@/lib/auth" just works.
 */

import { useCallback, useEffect, useSyncExternalStore } from "react";
import { useJanua, useUser, useAuth as useJanuaAuth } from "@janua/nextjs";

export interface PravaraUser {
  id: string;
  name?: string | null;
  email?: string | null;
  image?: string | null;
  role: string;
  /**
   * The roles this application granted ("pravara-mes:<role>" entries of the
   * `roles` claim, prefix removed): what pravara-api checks on role-gated
   * routes. rolesKnown is false when the claims carry no `roles` array.
   */
  roles: string[];
  rolesKnown: boolean;
  tenantId: string;
  accessToken?: string;
}

/**
 * This application's slug in Janua application roles ("pravara-mes:admin").
 * pravara-api reads only these (docs/operations/sign-in-tokens.md), so the UI
 * does too: another product's role or a bare organization-account "admin"
 * grants nothing here and must not make the UI offer a gated action.
 */
export const APPLICATION_ROLE_PREFIX = "pravara-mes:";

/**
 * The roles this application granted, with the prefix removed, from the
 * Janua `roles` claim. `known` is false when the claims carry no `roles`
 * array at all (the UI then offers gated actions and lets the API decide).
 */
export function rolesFromClaims(claims: Record<string, unknown>): {
  roles: string[];
  known: boolean;
} {
  const roles = new Set<string>();
  if (Array.isArray(claims.roles)) {
    for (const r of claims.roles) {
      if (typeof r !== "string" || !r.startsWith(APPLICATION_ROLE_PREFIX)) continue;
      const name = r.slice(APPLICATION_ROLE_PREFIX.length);
      if (name && !name.includes(":")) roles.add(name);
    }
  }
  return {
    roles: [...roles],
    known: Array.isArray(claims.roles),
  };
}

export interface PravaraSession {
  user: PravaraUser;
  accessToken: string;
  error?: "RefreshAccessTokenError";
}

/**
 * Whether a stored sign-in is still being resolved.
 *
 * The SDK's provider (@janua/nextjs 0.1.x) reports `isLoading: false` as
 * soon as it STARTS fetching the current user, so for a moment after every
 * page load a signed-in visitor looks signed out. The protected layout acted
 * on that moment and sent everyone back to /login. This probe asks the same
 * two questions itself (is there a stored token, does it resolve to a user)
 * and holds the session at "loading" until the answer is in.
 *
 *   pending   not answered yet
 *   none      no stored token, or it did not resolve to a user
 *   user      it resolved to a user; the provider's own state follows
 *   ready     the provider confirmed the session; it now handles sign-out
 *   denied    the identity service refused access
 *   unavailable   a check failed or the provider never caught up
 *
 * One probe per page load, shared by every usePravaraSession() caller.
 */
export type SessionProblem = "denied" | "unavailable";
type ProbeState = "pending" | "none" | "user" | "ready" | SessionProblem;

const PROVIDER_GRACE_MS = 5000;
const PROBE_TIMEOUT_MS = 15000;

let probeState: ProbeState = "pending";
let probeStarted = false;
let probeTimer: ReturnType<typeof setTimeout> | undefined;
const probeListeners = new Set<() => void>();

function setProbeState(next: ProbeState) {
  probeState = next;
  for (const listener of probeListeners) listener();
}

function subscribeProbe(listener: () => void) {
  probeListeners.add(listener);
  return () => {
    probeListeners.delete(listener);
  };
}

interface ProbeClient {
  getAccessToken?: () => unknown;
  auth?: { getCurrentUser?: () => unknown };
}

function startProbe(client: ProbeClient | null | undefined) {
  if (probeStarted) return;
  probeStarted = true;
  if (!client) return setProbeState("unavailable");
  probeTimer = setTimeout(() => setProbeState("unavailable"), PROBE_TIMEOUT_MS);
  (async () => {
    try {
      const token = await client.getAccessToken?.();
      if (probeState !== "pending") return;
      if (!token) return setProbeState("none");
      const user = await client.auth?.getCurrentUser?.();
      if (probeState !== "pending") return;
      if (!user) return setProbeState("none");
      setProbeState("user");
    } catch (error) {
      if (probeState !== "pending") return;
      const status = (error as { statusCode?: number } | null)?.statusCode;
      if (status === 401) return setProbeState("none");
      setProbeState(status === 403 ? "denied" : "unavailable");
    } finally {
      clearTimeout(probeTimer);
      if (probeState === "user") {
        probeTimer = setTimeout(() => setProbeState("unavailable"), PROVIDER_GRACE_MS);
      }
    }
  })();
}

/** Test hook: forget the probe so the next render starts a new one. */
export function resetSessionProbeForTests() {
  clearTimeout(probeTimer);
  probeState = "pending";
  probeStarted = false;
}

/**
 * The access token to send to pravara-api.
 *
 * `client.getAccessToken()` is async in the SDK; calling it inline produced
 * the text "[object Promise]" as the bearer token. The SDK keeps the current
 * token in localStorage and rewrites it on refresh, so read it there, and
 * fall back to the token the provider resolved at load.
 */
const ACCESS_TOKEN_STORAGE_KEY = "janua_access_token";

export function currentAccessToken(fallback?: string | null): string {
  try {
    const stored = globalThis.localStorage?.getItem(ACCESS_TOKEN_STORAGE_KEY);
    if (stored) return stored;
  } catch {
    // Storage can be unavailable (private mode, blocked site data).
  }
  return typeof fallback === "string" ? fallback : "";
}

/**
 * Drop-in replacement for next-auth's usePravaraSession().
 * Returns { data: session, status } with the same shape.
 */
export function usePravaraSession(): {
  data: PravaraSession | null;
  status: "loading" | "authenticated" | "unauthenticated";
  problem?: SessionProblem;
} {
  const janua = useJanua();
  const { user: januaUser } = useUser();
  const { isAuthenticated, isLoading } = useJanuaAuth();
  const probe = useSyncExternalStore(
    subscribeProbe,
    () => probeState,
    () => "pending" as ProbeState
  );

  const signedIn = !isLoading && isAuthenticated && !!januaUser;
  useEffect(() => {
    if (signedIn) {
      clearTimeout(probeTimer);
      probeStarted = true;
      if (probeState !== "ready") setProbeState("ready");
      return;
    }
    startProbe(janua.client as ProbeClient | null | undefined);
  }, [janua.client, signedIn]);

  if (!signedIn && (probe === "denied" || probe === "unavailable")) {
    return { data: null, status: "unauthenticated", problem: probe };
  }

  if (isLoading) {
    return { data: null, status: "loading" };
  }

  if (!isAuthenticated || !januaUser) {
    // Wait for a definitive answer before rendering the credential form.
    if (probe === "pending" || probe === "user") {
      return { data: null, status: "loading" };
    }
    return { data: null, status: "unauthenticated" };
  }

  const providerSession = (janua as { session?: { accessToken?: unknown } }).session;
  const accessToken = currentAccessToken(
    typeof providerSession?.accessToken === "string" ? providerSession.accessToken : null
  );
  const claims = januaUser as unknown as Record<string, unknown>;
  const { roles, known: rolesKnown } = rolesFromClaims(claims);

  const session: PravaraSession = {
    user: {
      id: januaUser.id || "",
      name: januaUser.name || januaUser.display_name,
      email: januaUser.email || "",
      image: (claims.picture as string) || (claims.avatar as string) || null,
      role: (claims.role as string) || "operator",
      roles,
      rolesKnown,
      tenantId: (claims.tenant_id as string) || "",
      accessToken,
    },
    accessToken,
  };

  return { data: session, status: "authenticated" };
}

/** Where the SDK keeps the session (see currentAccessToken). */
const SESSION_STORAGE_KEYS = [
  ACCESS_TOKEN_STORAGE_KEY,
  "janua_refresh_token",
  "janua_token_expires_at",
];

interface SignOutClient {
  signOut?: () => Promise<unknown>;
}

/**
 * End the session, then go to `callbackUrl` (default "/login").
 *
 * The SDK's signOut posts to Janua's logout route, which retires the session
 * server-side, and clears the stored tokens whatever the answer. The keys are
 * removed here as well, so a failure inside the SDK cannot leave a person
 * signed in on a shared machine. Never throws: signing out must always end
 * on the sign-in page.
 */
export async function signOutOfPravara(
  client: SignOutClient | null | undefined,
  options?: { callbackUrl?: string }
): Promise<void> {
  try {
    await client?.signOut?.();
  } catch {
    // The local session is cleared below regardless.
  }
  try {
    for (const key of SESSION_STORAGE_KEYS) globalThis.localStorage?.removeItem(key);
  } catch {
    // Storage can be unavailable (private mode, blocked site data).
  }
  if (typeof window !== "undefined") {
    window.location.assign(options?.callbackUrl || "/login");
  }
}

/**
 * Sign-out bound to the Janua client of the current provider.
 *
 * This replaces a helper that navigated to `${JANUA_URL}/sign-out`, a path
 * Janua does not serve (404), so the button left people on an error page
 * with their session intact.
 */
export function usePravaraSignOut(): (options?: { callbackUrl?: string }) => Promise<void> {
  const janua = useJanua();
  return useCallback(
    (options) => signOutOfPravara(janua.client as SignOutClient | null | undefined, options),
    [janua.client]
  );
}
