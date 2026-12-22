"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Icon } from "@/components/icons";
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
    <div className="flex flex-col gap-3.5 lg:max-w-xl">
      <header className="flex items-center gap-3.5">
        <span aria-hidden className="grid size-14 shrink-0 place-items-center rounded-full bg-orange font-display text-2xl font-bold">
          {profile.firstName.charAt(0).toUpperCase()}
        </span>
        <h1 className="font-display text-22 leading-tight font-bold lg:text-3xl">Profile</h1>
      </header>

      <dl className="rounded-row bg-white px-4 text-sm">
        <div className="flex min-h-11.5 items-center justify-between gap-3 border-b border-line">
          <dt className="text-muted">Name</dt>
          <dd className="text-right font-bold">{profile.firstName}</dd>
        </div>
        <div className="flex min-h-11.5 items-center justify-between gap-3">
          <dt className="text-muted">Plan</dt>
          <dd className="text-right font-bold">{profile.plan.name}</dd>
        </div>
      </dl>

      <fieldset className="mt-0.5 min-w-0">
        <legend className="label">Text size</legend>
        <div className="grid grid-cols-4 gap-1 rounded-full bg-track p-1">
          {TEXT_SIZES.map((size) => {
            const selected = Math.abs(profile.settings.fontScale - size.scale) < 0.01;
            return (
              <button
                key={size.label}
                type="button"
                aria-pressed={selected}
                onClick={() => void save({ ...profile.settings, fontScale: size.scale })}
                className={`min-h-12 rounded-full text-13 font-semibold ${selected ? "bg-ink text-white" : "text-ink-mid"}`}
              >
                {size.label}
              </button>
            );
          })}
        </div>
      </fieldset>

      {error ? (
        <p role="alert" className="alert-error">
          {error}
        </p>
      ) : null}

      <Link href="/privacy" className="row min-h-13.5 justify-between">
        <span className="text-15 font-semibold">Privacy policy</span>
        <Icon name="chevron" size={18} className="text-muted" />
      </Link>
      <button
        type="button"
        className="btn-ghost w-full"
        onClick={async () => {
          await session.signOut();
          router.replace("/");
        }}
      >
        Sign out
      </button>
    </div>
  );
}
