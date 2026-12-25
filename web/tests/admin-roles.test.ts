import { describe, expect, it } from "vitest";
import { canOpen, currentSection, isStaff, questionActions, sectionsFor, staffRoles } from "@/lib/admin/roles";

const labels = (roles: string[]) => sectionsFor(roles).map((s) => s.label);

describe("admin roles", () => {
  it("picks the staff roles out of a profile's roles", () => {
    expect(staffRoles(["student"])).toEqual([]);
    expect(staffRoles(["admin", "student", "editor"])).toEqual(["editor", "admin"]);
    expect(isStaff(["student"])).toBe(false);
    expect(isStaff(["student", "reviewer"])).toBe(true);
  });

  it("shows each role only the sections it can use", () => {
    expect(labels(["student"])).toEqual([]);
    expect(labels(["student", "editor"])).toEqual(["Overview", "Questions", "Imports"]);
    expect(labels(["student", "reviewer"])).toEqual(["Overview", "Questions", "Review queue", "Reports"]);
    expect(labels(["editor", "reviewer"])).toEqual(["Overview", "Questions", "Review queue", "Reports", "Imports"]);
    expect(labels(["admin"])).toEqual(["Overview", "Questions", "Review queue", "Reports", "Imports", "Payments", "Staff", "Audit log"]);
  });

  it("matches a path to its section, deepest first", () => {
    expect(currentSection("/admin")).toBe("/admin");
    expect(currentSection("/admin/questions/abc")).toBe("/admin/questions");
    expect(currentSection("/admin/review/abc")).toBe("/admin/review");
    expect(canOpen(["editor"], "/admin/imports/abc")).toBe(true);
    expect(canOpen(["editor"], "/admin/review")).toBe(false);
    expect(canOpen(["editor"], "/admin/staff")).toBe(false);
    expect(canOpen(["reviewer"], "/admin/imports")).toBe(false);
    expect(canOpen(["reviewer"], "/admin/reports")).toBe(true);
    expect(canOpen(["editor"], "/admin/reports")).toBe(false);
    expect(canOpen(["reviewer"], "/admin/audit")).toBe(false);
    expect(canOpen(["admin"], "/admin/audit")).toBe(true);
    expect(canOpen(["student"], "/admin")).toBe(false);
    // Wallets belong to Payments: admins only, though the path is not under /admin/payments.
    expect(currentSection("/admin/wallets/abc")).toBe("/admin/payments");
    expect(canOpen(["admin"], "/admin/wallets/abc")).toBe(true);
    expect(canOpen(["editor", "reviewer"], "/admin/wallets/abc")).toBe(false);
    expect(canOpen(["editor", "reviewer"], "/admin/payments")).toBe(false);
  });

  it("offers an editor writing and submitting, never publishing", () => {
    expect(questionActions("draft", ["editor"], true)).toEqual(["save", "submit"]);
    expect(questionActions("in_review", ["editor"], true)).toEqual(["save"]);
    expect(questionActions("in_review", ["editor"], false)).toEqual(["save"]);
    expect(questionActions("published", ["editor"], true)).toEqual([]);
    expect(questionActions("retired", ["editor"], true)).toEqual([]);
  });

  it("offers a reviewer publishing only what someone else wrote", () => {
    expect(questionActions("draft", ["reviewer"], false)).toEqual([]);
    expect(questionActions("in_review", ["reviewer"], false)).toEqual(["publish", "sendBack"]);
    expect(questionActions("in_review", ["reviewer"], true)).toEqual(["sendBack"]);
    expect(questionActions("in_review", ["editor", "reviewer"], true)).toEqual(["save", "sendBack"]);
    expect(questionActions("published", ["reviewer"], false)).toEqual(["save", "retire"]);
    expect(questionActions("retired", ["reviewer"], false)).toEqual(["toDraft"]);
  });

  it("offers an admin everything, their own question included", () => {
    expect(questionActions("draft", ["admin"], true)).toEqual(["save", "submit"]);
    expect(questionActions("in_review", ["admin"], true)).toEqual(["save", "publish", "sendBack"]);
    expect(questionActions("published", ["admin"], true)).toEqual(["save", "retire"]);
    expect(questionActions("retired", ["admin"], true)).toEqual(["toDraft"]);
  });
});
