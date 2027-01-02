"use client";

import { useEffect, useState } from "react";
import { SignIn } from "@janua/nextjs";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { usePravaraSignOut, type SessionProblem } from "@/lib/auth";
import { cn } from "@/lib/utils";

// Only fixed application paths can be the destination of a completed sign-in.
type Destination = "/dashboard" | "/orders";

// Keep the accessible status immediate. A fast session recovery should not
// flash a sign-in step between two working screens.
function PendingSession({ destination }: { destination: Destination }) {
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    const timer = window.setTimeout(() => setSlow(true), 500);
    return () => window.clearTimeout(timer);
  }, []);

  return (
    <p role="status" className="text-sm text-muted-foreground">
      <span className="sr-only">Checking your session…</span>
      {slow && (destination === "/orders" ? "Opening orders…" : "Opening your dashboard…")}
    </p>
  );
}

export function SessionScreen({
  destination,
  problem,
  pending,
}: {
  destination: Destination;
  problem?: SessionProblem;
  pending: boolean;
}) {
  const signOut = usePravaraSignOut();

  return (
    <main className="flex min-h-dvh items-center justify-center bg-muted/50 p-4">
      {problem ? (
        <Card className="w-full max-w-md">
          <CardContent className="space-y-4 pt-6">
            <h1 className="text-xl font-semibold">PravaraMES</h1>
            <p role="alert">
              {problem === "denied"
                ? "This account does not have access. Check your permissions or use another account."
                : "We couldn’t verify your session. Check your connection and try again."}
            </p>
            <div className="flex flex-wrap gap-3">
              {problem === "unavailable" && (
                <Button size="lg" onClick={() => window.location.reload()}>Try again</Button>
              )}
              <Button
                size="lg"
                variant="outline"
                onClick={() => void signOut({ callbackUrl: destination === "/orders" ? "/orders" : "/login" })}
              >
                Sign out
              </Button>
            </div>
          </CardContent>
        </Card>
      ) : pending ? (
        <PendingSession destination={destination} />
      ) : (
        // Keep the native credential flow. Social providers require a separate callback.
        <SignIn
          className={cn(
            "[--janua-radius-card:var(--radius)] [&_input]:h-11 [&_input]:bg-background",
            "[&_input]:text-base sm:[&_input]:text-sm [&_button[type=submit]]:h-11",
            // Reserve space for the native password reveal control in both states.
            "[&_input[autocomplete=current-password]]:pr-12",
            "[&_input+button]:right-0 [&_input+button]:grid [&_input+button]:size-11 [&_input+button]:place-items-center"
          )}
          socialProviders={{ google: false, github: false }}
          redirectTo={destination}
          headerText="PravaraMES"
          headerDescription={destination === "/orders"
            ? "Sign in to open your orders"
            : "Sign in to access your manufacturing dashboard"}
        />
      )}
    </main>
  );
}
