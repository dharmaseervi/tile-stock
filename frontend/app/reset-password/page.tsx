"use client";

import { Suspense, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { api, clearToken } from "@/lib/api";

function ResetForm() {
  const router = useRouter();
  const token = useSearchParams().get("token") ?? "";

  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [done, setDone] = useState(false);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    if (password !== confirm) {
      setError("The two passwords don't match.");
      return;
    }
    setLoading(true);
    try {
      await api.resetPassword({ token, password });
      // Every session was just revoked, so anything held here is dead.
      clearToken();
      setDone(true);
      setTimeout(() => router.push("/login"), 1500);
    } catch (err: any) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center p-4" style={{ background: "var(--color-kiln)" }}>
      <div className="bg-white p-8 rounded-xl grout-border w-full max-w-sm space-y-4">
        <div>
          <Link href="/" className="font-[family-name:var(--font-display)] text-2xl italic block" style={{ color: "var(--color-glaze-deep)" }}>
            Tiles Stock
          </Link>
          <p className="text-sm mt-1" style={{ color: "var(--color-ink-soft)" }}>
            Choose a new password
          </p>
        </div>

        {!token ? (
          <>
            <p className="text-sm" style={{ color: "var(--color-oxide)" }}>
              This link is missing its reset code. Open the link from your email exactly as it was sent.
            </p>
            <Link href="/forgot-password" className="block text-sm underline underline-offset-2" style={{ color: "var(--color-glaze-deep)" }}>
              Ask for a new link
            </Link>
          </>
        ) : done ? (
          <p className="text-sm" style={{ color: "var(--color-moss)" }}>
            Password changed. Taking you to the login page…
          </p>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-4">
            {error && <p className="text-sm" style={{ color: "var(--color-oxide)" }}>{error}</p>}
            <input
              type="password"
              placeholder="New password (min 8 characters)"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="w-full rounded-md px-3 py-2 text-sm grout-border outline-none focus:ring-2"
              style={{ ["--tw-ring-color" as any]: "var(--color-glaze)" }}
              minLength={8}
              required
              autoFocus
            />
            <input
              type="password"
              placeholder="Repeat new password"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              className="w-full rounded-md px-3 py-2 text-sm grout-border outline-none focus:ring-2"
              style={{ ["--tw-ring-color" as any]: "var(--color-glaze)" }}
              minLength={8}
              required
            />
            <button
              type="submit"
              disabled={loading}
              className="w-full rounded-md py-2 text-sm font-medium text-white disabled:opacity-50 transition-colors"
              style={{ background: "var(--color-glaze)" }}
            >
              {loading ? "Saving…" : "Set new password"}
            </button>
            <p className="text-xs" style={{ color: "var(--color-ink-soft)" }}>
              Every device signed in to this account will be signed out.
            </p>
          </form>
        )}
      </div>
    </div>
  );
}

export default function ResetPasswordPage() {
  return (
    <Suspense>
      <ResetForm />
    </Suspense>
  );
}
