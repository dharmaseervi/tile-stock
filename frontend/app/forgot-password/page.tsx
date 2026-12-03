"use client";

import { useState } from "react";
import Link from "next/link";
import { api } from "@/lib/api";

export default function ForgotPasswordPage() {
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api.forgotPassword(email.trim().toLowerCase());
      setSent(true);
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
            Forgotten your password?
          </p>
        </div>

        {sent ? (
          <>
            <p className="text-sm" style={{ color: "var(--color-ink)" }}>
              If that address has an account, a reset link is on its way. It works for one hour.
            </p>
            <p className="text-xs" style={{ color: "var(--color-ink-soft)" }}>
              Nothing arrives? Your shop owner can hand you a reset link from
              Settings → Staff, which works the same way.
            </p>
            <Link href="/login" className="block text-sm underline underline-offset-2" style={{ color: "var(--color-glaze-deep)" }}>
              Back to log in
            </Link>
          </>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-4">
            <p className="text-sm" style={{ color: "var(--color-ink-soft)" }}>
              Enter the email you sign in with and we&apos;ll send a link to choose a new password.
            </p>
            {error && <p className="text-sm" style={{ color: "var(--color-oxide)" }}>{error}</p>}
            <input
              type="email"
              placeholder="Email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="w-full rounded-md px-3 py-2 text-sm grout-border outline-none focus:ring-2"
              style={{ ["--tw-ring-color" as any]: "var(--color-glaze)" }}
              required
              autoFocus
            />
            <button
              type="submit"
              disabled={loading}
              className="w-full rounded-md py-2 text-sm font-medium text-white disabled:opacity-50 transition-colors"
              style={{ background: "var(--color-glaze)" }}
            >
              {loading ? "Sending…" : "Send reset link"}
            </button>
            <p className="text-sm" style={{ color: "var(--color-ink-soft)" }}>
              Remembered it?{" "}
              <Link href="/login" style={{ color: "var(--color-glaze-deep)" }} className="underline underline-offset-2">
                Log in
              </Link>
            </p>
          </form>
        )}
      </div>
    </div>
  );
}
