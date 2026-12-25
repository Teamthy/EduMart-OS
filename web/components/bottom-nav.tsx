"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Icon, type IconName } from "@/components/icons";
import { formatPoints } from "@/lib/format";
import { useSession } from "@/lib/session";

const TABS: { href: string; label: string; icon: IconName }[] = [
  { href: "/home", label: "Home", icon: "home" },
  { href: "/practice", label: "Practice", icon: "practice" },
  { href: "/mocks", label: "Mocks", icon: "clock" },
  { href: "/progress", label: "Progress", icon: "progress" },
  { href: "/profile", label: "Profile", icon: "account" },
];

/**
 * The app's primary navigation. On a phone it is a floating tab bar at the bottom of every
 * signed-in screen; from 1024 px it becomes the side menu of the desktop shell.
 */
export function BottomNav() {
  const pathname = usePathname();
  const session = useSession();
  const profile = session.status === "ready" ? session.profile : undefined;
  return (
    <nav
      aria-label="Main"
      className="fixed inset-x-0 bottom-0 z-40 px-4 pb-[max(1rem,env(safe-area-inset-bottom))] lg:inset-x-auto lg:inset-y-4 lg:left-4 lg:flex lg:w-55 lg:flex-col lg:rounded-[1.75rem] lg:bg-ink lg:px-3 lg:pt-5 lg:pb-3 lg:text-white"
    >
      <p className="hidden px-4 pt-1 pb-4 font-display text-xl font-bold lg:block">Edumart</p>
      <ul className="mx-auto flex max-w-md gap-0.5 rounded-[2.25rem] bg-ink p-1.5 lg:mx-0 lg:max-w-none lg:flex-col lg:gap-1 lg:rounded-none lg:bg-transparent lg:p-0">
        {TABS.map((tab) => {
          const active = pathname === tab.href || pathname.startsWith(`${tab.href}/`);
          return (
            <li key={tab.href} className="min-w-0 flex-1 lg:flex-none">
              <Link
                href={tab.href}
                aria-current={active ? "page" : undefined}
                className={`flex min-h-13 flex-col items-center justify-center gap-0.5 rounded-[1.875rem] text-2xs leading-tight font-bold lg:min-h-11.5 lg:flex-row lg:justify-start lg:gap-3 lg:rounded-full lg:px-4 lg:text-sm lg:font-semibold ${
                  active ? "bg-white text-ink" : "text-nav-idle"
                }`}
              >
                <Icon name={tab.icon} />
                {tab.label}
              </Link>
            </li>
          );
        })}
      </ul>
      {profile ? (
        <Link href="/wallet" className="mt-auto hidden min-h-13 items-center gap-2.5 rounded-[1.375rem] bg-ink-soft p-2.5 text-white no-underline lg:flex" data-testid="nav-balance">
          <span aria-hidden className="grid size-9 shrink-0 place-items-center rounded-full bg-orange font-display text-15 font-bold text-ink">
            {profile.firstName.charAt(0).toUpperCase()}
          </span>
          <span className="flex min-w-0 flex-col">
            <span className="truncate text-13 font-semibold">{profile.firstName}</span>
            <span className="truncate text-xs text-nav-idle">{formatPoints(profile.wallet?.balance ?? 0)}</span>
          </span>
        </Link>
      ) : null}
    </nav>
  );
}
