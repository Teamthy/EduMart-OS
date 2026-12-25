import type { QuestionStatus, StaffRole } from "./types";

// Nothing here is a security control. The API checks the caller's roles on every admin call;
// these helpers only decide which links and buttons are worth showing.

export const STAFF_ROLES: StaffRole[] = ["editor", "reviewer", "admin"];

export const ROLE_NAMES: Record<StaffRole, string> = { editor: "Editor", reviewer: "Reviewer", admin: "Admin" };

/** The staff roles among a profile's roles, in a fixed order. */
export function staffRoles(roles: readonly string[]): StaffRole[] {
  return STAFF_ROLES.filter((r) => roles.includes(r));
}

export function isStaff(roles: readonly string[]): boolean {
  return staffRoles(roles).length > 0;
}

function has(roles: readonly string[], ...any: StaffRole[]): boolean {
  return any.some((r) => roles.includes(r));
}

export type AdminSection = { href: string; label: string };

/** `also` holds paths that belong to the section but live elsewhere. */
const SECTIONS: (AdminSection & { roles: StaffRole[]; also?: string[] })[] = [
  { href: "/admin", label: "Overview", roles: STAFF_ROLES },
  { href: "/admin/questions", label: "Questions", roles: STAFF_ROLES },
  { href: "/admin/review", label: "Review queue", roles: ["reviewer", "admin"] },
  { href: "/admin/reports", label: "Reports", roles: ["reviewer", "admin"] },
  { href: "/admin/imports", label: "Imports", roles: ["editor", "admin"] },
  { href: "/admin/payments", label: "Payments", roles: ["admin"], also: ["/admin/wallets"] },
  { href: "/admin/staff", label: "Staff", roles: ["admin"] },
  { href: "/admin/audit", label: "Audit log", roles: ["admin"] },
];

function sectionOf(pathname: string) {
  return [...SECTIONS].reverse().find((s) => [s.href, ...(s.also ?? [])].some((href) => pathname === href || pathname.startsWith(`${href}/`)));
}

/** The sections of the admin area this person can use. */
export function sectionsFor(roles: readonly string[]): AdminSection[] {
  return SECTIONS.filter((s) => has(roles, ...s.roles)).map(({ href, label }) => ({ href, label }));
}

/** Whether a path inside /admin belongs to a section this person can use. */
export function canOpen(roles: readonly string[], pathname: string): boolean {
  const section = sectionOf(pathname);
  return section ? has(roles, ...section.roles) : false;
}

/** The section a path belongs to, for marking the current link. */
export function currentSection(pathname: string): string {
  return sectionOf(pathname)?.href ?? "/admin";
}

export const canWrite = (roles: readonly string[]) => has(roles, "editor", "admin");
export const canReview = (roles: readonly string[]) => has(roles, "reviewer", "admin");
export const isAdmin = (roles: readonly string[]) => has(roles, "admin");

export type QuestionAction = "save" | "submit" | "publish" | "sendBack" | "retire" | "toDraft";

/** The status each action moves a question to. */
export const ACTION_TARGET: Record<Exclude<QuestionAction, "save">, QuestionStatus> = {
  submit: "in_review",
  publish: "published",
  sendBack: "draft",
  retire: "retired",
  toDraft: "draft",
};

/**
 * The buttons to offer on a question, following the API's workflow: an editor writes and
 * submits; a reviewer publishes someone else's question, sends it back or retires it; an
 * admin can do all of it, including publishing their own.
 */
export function questionActions(status: QuestionStatus, roles: readonly string[], isAuthor: boolean): QuestionAction[] {
  const write = canWrite(roles);
  const review = canReview(roles);
  const actions: QuestionAction[] = [];
  switch (status) {
    case "draft":
      if (write) actions.push("save", "submit");
      break;
    case "in_review":
      if (write) actions.push("save");
      if (isAdmin(roles) || (review && !isAuthor)) actions.push("publish");
      if (review) actions.push("sendBack");
      break;
    case "published":
      if (review) actions.push("save", "retire");
      break;
    case "retired":
      if (review) actions.push("toDraft");
      break;
  }
  return actions;
}
