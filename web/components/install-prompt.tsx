"use client";

import { usePathname } from "next/navigation";
import { useEffect, useId, useRef, useState, useSyncExternalStore } from "react";
import { Icon, type IconName } from "@/components/icons";
import { saveApp } from "@/lib/offline/worker";
import { useProgress } from "@/lib/use-progress";

type InstallEvent = Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: "accepted" | "dismissed" }> };

const QUIET_DAYS = 30;
const SNOOZE = "edumart-install-later";

// Chrome says once per page load that the site can be installed, possibly before anything is
// drawn, so it is caught here and kept.
let offer: InstallEvent | null = null;
const listeners = new Set<() => void>();
function set(next: InstallEvent | null) {
  offer = next;
  listeners.forEach((tell) => tell());
}
if (typeof window !== "undefined") {
  window.addEventListener("beforeinstallprompt", (event) => {
    event.preventDefault();
    set(event as InstallEvent);
  });
  window.addEventListener("appinstalled", () => set(null));
}
function useOffer(): InstallEvent | null {
  return useSyncExternalStore((tell) => (listeners.add(tell), () => listeners.delete(tell)), () => offer, () => null);
}

const installed = () => window.matchMedia("(display-mode: standalone)").matches || (navigator as Navigator & { standalone?: boolean }).standalone === true;
const isIPhone = () => /iPhone|iPad|iPod/.test(navigator.userAgent);

async function install(event: InstallEvent) {
  await event.prompt();
  await event.userChoice;
  // An event can be used once, whatever was answered.
  set(null);
}

function snoozed(): boolean {
  return Date.now() - Number(window.localStorage.getItem(SNOOZE) ?? 0) < QUIET_DAYS * 86_400_000;
}

/** Offers the home screen once, to a student who has already found the app useful. */
export function InstallPrompt() {
  const pathname = usePathname();
  const event = useOffer();
  // Opened from the home screen, it should open there with no connection as well.
  useEffect(() => {
    if (installed()) void saveApp();
  }, []);
  return pathname === "/home" && event ? <Invitation event={event} /> : null;
}

const REASONS: { icon: IconName; text: string }[] = [
  { icon: "check", text: "Opens full screen, like an app" },
  { icon: "download", text: "Practise saved sets without data" },
  { icon: "clock", text: "One tap from your home screen" },
];

function Invitation({ event }: { event: InstallEvent }) {
  const id = useId();
  const ref = useRef<HTMLDialogElement>(null);
  const progress = useProgress();
  const [closed, setClosed] = useState(false);
  const ready = progress.status === "ready" && progress.data.totals.questionsAnswered > 0 && !closed && !snoozed();

  useEffect(() => {
    if (ready && ref.current && !ref.current.open) ref.current.showModal();
  }, [ready]);
  if (!ready) return null;

  const later = () => {
    window.localStorage.setItem(SNOOZE, String(Date.now()));
    setClosed(true);
  };
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      onClose={later}
      onClick={(e) => {
        if (e.target === ref.current) later();
      }}
      className="mx-auto mt-auto mb-0 w-full max-w-full rounded-t-[1.75rem] bg-white p-0 text-ink backdrop:bg-ink/55 sm:mb-auto sm:max-w-md sm:rounded-[1.75rem]"
    >
      <div className="flex flex-col gap-3.5 px-5 pt-6 pb-[max(1rem,env(safe-area-inset-bottom))]">
        <div>
          <h2 id={id} className="font-display text-xl leading-tight font-bold">Add Edumart to your home screen</h2>
          <p className="mt-1 text-13 text-muted">No app store needed</p>
        </div>
        <ul className="flex flex-col gap-2.5 rounded-row bg-ground px-4 py-3.5 text-sm">
          {REASONS.map((r) => (
            <li key={r.text} className="flex items-center gap-3">
              <Icon name={r.icon} size={18} />
              {r.text}
            </li>
          ))}
        </ul>
        <button type="button" className="btn-primary" onClick={() => void install(event).then(later)}>Add to home screen</button>
        <button type="button" className="btn-ghost" onClick={later}>Not now</button>
      </div>
    </dialog>
  );
}

/** The way to install at any time, on the Profile page. Nothing is shown where it cannot be done. */
export function InstallRow() {
  const event = useOffer();
  const [iPhone, setIPhone] = useState(false);
  useEffect(() => setIPhone(isIPhone() && !installed()), []);
  if (event) {
    return (
      <button type="button" className="row min-h-13.5 w-full justify-between text-left" onClick={() => void install(event)}>
        <span className="text-15 font-semibold">Add Edumart to your home screen</span>
        <Icon name="chevron" size={18} className="text-muted" />
      </button>
    );
  }
  if (!iPhone) return null;
  return (
    <div className="card">
      <p className="text-15 font-semibold">Add Edumart to your home screen</p>
      <p className="mt-1 text-13 text-muted">In Safari, tap Share, then “Add to Home Screen”.</p>
    </div>
  );
}
