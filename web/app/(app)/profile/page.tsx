"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useSession } from "@/lib/session";

const TEXT_SIZES = [
  { scale: 0.9, label: "Small" },
  { scale: 1, label: "Normal" },
  { scale: 1.2, label: "Large" },
  { scale: 1.4, label: "Largest" },
];

export default function ProfilePage() {
  const session = useSession();
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);
  if (session.status !== "ready") return null;
  const { profile } = session;

  async function save(settings: typeof profile.settings) {
    setError(null);
    try {
      await session.update({ settings });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Something went wrong.");
    }
  }

  return (
    <>
      <h1 className="text-2xl font-extrabold">Profile</h1>
      <dl className="card mt-4 space-y-2">
        <div className="flex justify-between gap-3">
          <dt className="text-muted">Name</dt>
          <dd className="font-semibold">{profile.firstName}</dd>
        </div>
        <div className="flex justify-between gap-3">
          <dt className="text-muted">Plan</dt>
          <dd className="font-semibold">{profile.plan.name}</dd>
        </div>
      </dl>

      <fieldset className="card mt-4">
        <legend className="float-left mb-2 w-full font-bold">Text size</legend>
        <div className="clear-both grid grid-cols-2 gap-2">
          {TEXT_SIZES.map((size) => {
            const selected = Math.abs(profile.settings.fontScale - size.scale) < 0.01;
            return (
              <button
                key={size.label}
                type="button"
                aria-pressed={selected}
                onClick={() => void save({ ...profile.settings, fontScale: size.scale })}
                className={selected ? "btn-primary" : "btn-secondary"}
              >
                {size.label}
              </button>
            );
          })}
        </div>
      </fieldset>

      {error ? (
        <p role="alert" className="mt-3 rounded-lg bg-red-50 p-3 text-sm font-semibold text-danger">
          {error}
        </p>
      ) : null}

      <div className="mt-6 space-y-3">
        <Link href="/privacy" className="btn-secondary w-full">
          Privacy policy
        </Link>
        <button
          type="button"
          className="btn-secondary w-full"
          onClick={async () => {
            await session.signOut();
            router.replace("/");
          }}
        >
          Sign out
        </button>
      </div>
    </>
  );
}
