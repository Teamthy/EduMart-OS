"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Icon } from "@/components/icons";
import { InstallRow } from "@/components/install-prompt";
import { formatPoints } from "@/lib/format";
import { storedUserId } from "@/lib/auth";
import { useSession } from "@/lib/session";

// Any of these roles opens the admin area. The API decides what the person can do there.
const STAFF = ["editor", "reviewer", "admin"];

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
  const [copied, setCopied] = useState(false);
  const [unsent, setUnsent] = useState(0);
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

  // Signing out clears this phone, so offline answers are sent first. If they cannot be, the
  // student decides.
  async function leave(anyway: boolean) {
    const userId = storedUserId();
    if (!anyway && userId && window.localStorage.getItem("edumart-offline")) {
      const sync = await import("@/lib/offline/sync").catch(() => null);
      await sync?.syncNow(userId).catch(() => undefined);
      const left = await sync?.waitingCount(userId).catch(() => 0);
      if (left) {
        setUnsent(left);
        return;
      }
    }
    await session.signOut();
    router.replace("/");
  }

  async function copyId() {
    try {
      await navigator.clipboard.writeText(profile.id);
      setCopied(true);
    } catch {
      // No clipboard here (an old browser, or permission refused): the ID can be selected by hand.
      setCopied(false);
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
        <div className="flex min-h-12 items-center justify-between gap-3">
          <dt className="text-muted">Points</dt>
          <dd className="text-right font-bold">
            <Link href="/wallet" className="inline-flex min-h-12 items-center gap-1 text-ink no-underline" data-testid="points-link">
              {formatPoints(profile.wallet?.balance ?? 0)}
              <span className="sr-only">. Open your points</span>
              <Icon name="chevron" size={18} className="text-muted" />
            </Link>
          </dd>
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

      <section className="rounded-row bg-white px-4 py-3" aria-labelledby="account-id-heading">
        <div className="flex items-center justify-between gap-3">
          <h2 id="account-id-heading" className="text-sm text-muted">
            Account ID
          </h2>
          <button type="button" className="btn-secondary btn-sm" onClick={() => void copyId()}>
            {copied ? "Copied" : "Copy"}
            <span className="sr-only"> account ID</span>
          </button>
        </div>
        <p className="mt-1 font-mono text-13 break-all select-all" data-testid="account-id">
          {profile.id}
        </p>
        <p className="mt-1 text-xs text-muted">Give this ID to an admin if you are joining the content team.</p>
        <span role="status" className="sr-only">
          {copied ? "Account ID copied." : ""}
        </span>
      </section>

      {profile.roles.some((r) => STAFF.includes(r)) ? (
        <Link href="/admin" className="row min-h-13.5 justify-between">
          <span className="text-15 font-semibold">Admin</span>
          <Icon name="chevron" size={18} className="text-muted" />
        </Link>
      ) : null}

      <Link href="/profile/reports" className="row min-h-13.5 justify-between">
        <span className="text-15 font-semibold">Your reports</span>
        <Icon name="chevron" size={18} className="text-muted" />
      </Link>

      <Link href="/privacy" className="row min-h-13.5 justify-between">
        <span className="text-15 font-semibold">Privacy policy</span>
        <Icon name="chevron" size={18} className="text-muted" />
      </Link>
      <Link href="/offline" className="row min-h-13.5 justify-between">
        <span className="text-15 font-semibold">Offline practice</span>
        <Icon name="chevron" size={18} className="text-muted" />
      </Link>
      <InstallRow />
      {unsent > 0 ? (
        <p role="alert" className="alert-error">
          {unsent === 1 ? "1 offline answer has" : `${unsent} offline answers have`} not been sent and will be lost if you sign out now. Connect to the internet first to keep {unsent === 1 ? "it" : "them"}.
        </p>
      ) : null}
      <button type="button" className="btn-ghost w-full" onClick={() => void leave(unsent > 0)}>
        {unsent > 0 ? "Sign out anyway" : "Sign out"}
      </button>
      <Link href="/account/delete" className="mx-auto inline-flex min-h-11 items-center px-3 text-13 font-semibold text-muted underline">
        Delete your account
      </Link>
    </div>
  );
}
