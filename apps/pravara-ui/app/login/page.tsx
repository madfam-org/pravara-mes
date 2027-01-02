"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { SessionScreen } from "@/components/session-screen";
import { usePravaraSession } from "@/lib/auth";

export default function LoginPage() {
  const { status, problem } = usePravaraSession();
  const router = useRouter();

  useEffect(() => {
    if (status === "authenticated") router.replace("/dashboard");
  }, [status, router]);

  return (
    <SessionScreen destination="/dashboard" problem={problem} pending={status !== "unauthenticated"} />
  );
}
