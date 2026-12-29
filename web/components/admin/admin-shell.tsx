"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { createContext, useContext, useEffect, useMemo, useRef, type ReactNode } from "react";
import { Icon } from "@/components/icons";
import type { Profile } from "@/lib/api/client";
import { canOpen, currentSection, ROLE_NAMES, sectionsFor, staffRoles } from "@/lib/admin/roles";
import type { StaffRole } from "@/lib/admin/types";
import { useSession } from "@/lib/session";

type Staff = { profile: Profile; roles: StaffRole[] };
const StaffContext = createContext<Staff | null>(null);

/** The signed-in member of staff. Only available inside the admin area. */
export function useStaff(): Staff {
  const value = useContext(StaffContext);
  if (!value) throw new Error("useStaff must be used inside AdminShell");
  return value;
}

function NoAccess({ section = false }: { section?: boolean }) {
  return (
    <main id="main" className="page py-12" data-testid="no-access">
      <h1 className="title-page">You do not have access to this {section ? "section" : "area"}</h1>
      <p className="mt-4">
        <Link href={section ? "/admin" : "/home"} className="font-semibold text-violet underline">
          {section ? "Back to the overview" : "Go to the home page"}
        </Link>
      </p>
    </main>
  );
}

/**
 * The frame of the admin area: who may come in, and the links they can use. It hides what the
 * person's roles cannot use and decides nothing else: every admin call is checked by the API.
 */
export function AdminShell({ children }: { children: ReactNode }) {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const signedOut = session.status === "signed-out";
  useEffect(() => {
    if (signedOut) router.replace("/sign-in");
  }, [signedOut, router]);

  const profile = session.status === "ready" ? session.profile : undefined;
  const staff = useMemo(() => (profile ? { profile, roles: staffRoles(profile.roles) } : null), [profile]);

  // On a phone the links scroll sideways: bring the current one into view. Only the list is
  // scrolled, never the page.
  const linksRef = useRef<HTMLUListElement>(null);
  useEffect(() => {
    const list = linksRef.current;
    const link = list?.querySelector<HTMLElement>('[aria-current="page"]');
    if (!list || !link) return;
    const box = list.getBoundingClientRect();
    const at = link.getBoundingClientRect();
    list.scrollLeft += at.left - box.left - (box.width - at.width) / 2;
  }, [pathname, staff]);

  if (session.status === "error") {
    return (
      <div className="page py-10" role="alert">
        <p className="font-semibold">{session.message}</p>
        <button type="button" className="btn-primary mt-4" onClick={() => void session.reload()}>
          Try again
        </button>
      </div>
    );
  }
  if (!staff) {
    return (
      <div className="page flex items-center gap-3 py-10" role="status" aria-live="polite">
        <span aria-hidden className="spinner" />
        <p className="text-muted">Loading…</p>
      </div>
    );
  }
  if (staff.roles.length === 0) return <NoAccess />;

  const sections = sectionsFor(staff.roles);
  const current = currentSection(pathname);
  const roleNames = staff.roles.map((r) => ROLE_NAMES[r]).join(", ");

  return (
    <StaffContext.Provider value={staff}>
      <div className="lg:pl-63">
        <nav
          aria-label="Admin"
          className="bg-ink px-4 pt-3 pb-2 text-white lg:fixed lg:inset-y-4 lg:left-4 lg:flex lg:w-55 lg:flex-col lg:rounded-[1.75rem] lg:px-3 lg:pt-5 lg:pb-3"
        >
          <div className="flex items-center justify-between gap-3 lg:block lg:px-4 lg:pb-4">
            <p className="font-display text-lg font-bold lg:text-xl">
              Edumart <span className="font-sans text-xs font-semibold text-lavender">Admin</span>
            </p>
            <Link href="/home" className="inline-flex min-h-11 items-center gap-1 text-13 font-semibold text-nav-idle underline lg:hidden">
              Back to the app
            </Link>
          </div>
          <ul ref={linksRef} className="-mx-4 flex gap-1 overflow-x-auto px-4 pb-1 lg:mx-0 lg:flex-col lg:overflow-visible lg:px-0 lg:pb-0">
            {sections.map((s) => {
              const active = s.href === current;
              return (
                <li key={s.href} className="shrink-0">
                  <Link
                    href={s.href}
                    aria-current={active ? "page" : undefined}
                    className={`flex min-h-11 items-center rounded-full px-4 text-sm font-semibold whitespace-nowrap ${active ? "bg-white text-ink" : "text-nav-idle"}`}
                  >
                    {s.label}
                  </Link>
                </li>
              );
            })}
          </ul>
          <div className="mt-auto hidden flex-col gap-2 lg:flex">
            <Link href="/home" className="flex min-h-11 items-center gap-2 rounded-full px-4 text-sm font-semibold text-nav-idle">
              <Icon name="back" size={18} />
              Back to the app
            </Link>
            <div className="flex items-center gap-2.5 rounded-[1.375rem] bg-ink-soft p-2.5" data-testid="staff-identity">
              <span aria-hidden className="grid size-9 shrink-0 place-items-center rounded-full bg-orange font-display text-15 font-bold text-ink">
                {staff.profile.firstName.charAt(0).toUpperCase()}
              </span>
              <span className="flex min-w-0 flex-col">
                <span className="truncate text-13 font-semibold">{staff.profile.firstName}</span>
                <span className="truncate text-xs text-nav-idle">{roleNames}</span>
              </span>
            </div>
          </div>
        </nav>
        <header className="px-5 pt-3 text-xs text-muted lg:hidden" data-testid="staff-identity-phone">
          Signed in as <span className="font-semibold text-ink">{staff.profile.firstName}</span> · {roleNames}
        </header>
        {canOpen(staff.roles, pathname) ? (
          <main id="main" className="mx-auto w-full max-w-[76rem] px-5 pt-4 pb-16 lg:px-8 lg:pt-8">
            {children}
          </main>
        ) : (
          <NoAccess section />
        )}
      </div>
    </StaffContext.Provider>
  );
}
