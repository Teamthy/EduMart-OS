"use client";

import { useState, type FormEvent } from "react";
import { unwrap } from "@/lib/api/client";
import { formatDate, isAccountId } from "@/lib/admin/format";
import { ROLE_NAMES, STAFF_ROLES } from "@/lib/admin/roles";
import type { StaffMember, StaffRole } from "@/lib/admin/types";
import { api } from "@/lib/session";
import { useStaff } from "./admin-shell";
import { ErrorNote, errorMessage, Loading, PageTitle, TableBox, TD, TH, useLoad } from "./ui";

const ROLE_HELP: Record<StaffRole, string> = {
  editor: "Writes and imports questions, and sends them for review.",
  reviewer: "Publishes other people's questions, sends them back, corrects and retires published ones.",
  admin: "Everything, including publishing their own questions, managing staff and reading the audit log.",
};

/** Who holds a staff role, and the form that gives or takes roles by account ID. */
export function Staff() {
  const { profile } = useStaff();
  const { state, reload } = useLoad("staff", async () => (await unwrap(api.GET("/v1/admin/staff"))).data);
  const [accountId, setAccountId] = useState("");
  const [chosen, setChosen] = useState<StaffRole[]>([]);
  const [idError, setIdError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function edit(member: StaffMember) {
    setAccountId(member.profileId);
    setChosen(member.roles);
    setIdError(null);
    setError(null);
    setDone(null);
    document.getElementById("staff-id")?.focus();
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    setDone(null);
    const id = accountId.trim().toLowerCase();
    if (!isAccountId(id)) {
      setIdError("An account ID looks like 3f2b8c1e-5a4d-4c2b-9e1f-0a1b2c3d4e5f. Ask the person to copy it from their Profile page.");
      document.getElementById("staff-id")?.focus();
      return;
    }
    setIdError(null);
    setBusy(true);
    try {
      const member = await unwrap(api.PUT("/v1/admin/staff/{profileId}", { params: { path: { profileId: id } }, body: { roles: chosen } }));
      setDone(
        member.roles.length > 0
          ? `${member.firstName} is now: ${member.roles.map((r) => ROLE_NAMES[r]).join(", ")}.`
          : `${member.firstName} no longer has a staff role.`,
      );
      setAccountId("");
      setChosen([]);
      await reload();
    } catch (err) {
      // The API refuses some changes (your own admin role, the last admin, an admin set in the
      // server's configuration, an unknown account) and says why.
      setError(errorMessage(err));
    }
    setBusy(false);
  }

  return (
    <>
      <PageTitle title="Staff">People who can use the admin area. A person is found by their account ID, shown on their Profile page; no email address is stored.</PageTitle>

      <section className="card mt-5 max-w-2xl" aria-labelledby="staff-form-heading">
        <h2 id="staff-form-heading" className="title-section">
          Add or change a staff member
        </h2>
        <form className="mt-3 grid gap-3" onSubmit={(e) => void submit(e)} noValidate>
          <div>
            <label htmlFor="staff-id" className="label">
              Account ID
            </label>
            <input
              id="staff-id"
              className="field font-mono text-sm"
              value={accountId}
              onChange={(e) => {
                setAccountId(e.target.value);
                setIdError(null);
              }}
              autoComplete="off"
              spellCheck={false}
              aria-invalid={idError ? true : undefined}
              aria-describedby={idError ? "staff-id-error" : "staff-id-hint"}
            />
            <p id="staff-id-hint" className="mt-1 text-xs text-muted">
              The person must have signed in at least once.
            </p>
            {idError ? (
              <p id="staff-id-error" className="mt-1 text-13 font-semibold text-wrong" data-testid="field-error">
                {idError}
              </p>
            ) : null}
          </div>
          <fieldset className="min-w-0">
            <legend className="label">Roles</legend>
            <div className="grid gap-2">
              {STAFF_ROLES.map((role) => (
                <label key={role} className="choice items-start py-2.5">
                  <input
                    type="checkbox"
                    className="mt-0.5 size-5 shrink-0"
                    checked={chosen.includes(role)}
                    onChange={(e) => setChosen((c) => (e.target.checked ? STAFF_ROLES.filter((r) => r === role || c.includes(r)) : c.filter((r) => r !== role)))}
                  />
                  <span>
                    <span className="block font-semibold">{ROLE_NAMES[role]}</span>
                    <span className="block text-13 text-muted">{ROLE_HELP[role]}</span>
                  </span>
                </label>
              ))}
            </div>
            <p className="mt-1 text-xs text-muted">The person will hold exactly the roles ticked. Tick none to remove them from staff.</p>
          </fieldset>
          <div aria-live="polite">
            {error ? (
              <p role="alert" className="alert-error" data-testid="staff-error">
                {error}
              </p>
            ) : null}
            {done ? (
              <p role="status" className="rounded-field bg-correct-tint p-3 text-sm font-semibold text-correct" data-testid="staff-done">
                {done}
              </p>
            ) : null}
          </div>
          <div>
            <button type="submit" className="btn-primary" disabled={busy}>
              {busy ? "Saving…" : "Save roles"}
            </button>
          </div>
        </form>
      </section>

      <section className="mt-8" aria-labelledby="staff-list-heading">
        <h2 id="staff-list-heading" className="title-section">
          Current staff
        </h2>
        {state.status === "loading" ? <Loading /> : null}
        {state.status === "error" ? <ErrorNote message={state.message} onRetry={() => void reload()} /> : null}
        {state.status === "ready" ? (
          <TableBox label="Staff and their roles">
            <table className="w-full min-w-[40rem] border-collapse" data-testid="staff">
              <thead>
                <tr>
                  <th scope="col" className={TH}>Name</th>
                  <th scope="col" className={TH}>Roles</th>
                  <th scope="col" className={TH}>Account ID</th>
                  <th scope="col" className={TH}>Last role given</th>
                  <th scope="col" className={TH}>
                    <span className="sr-only">Change</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {state.data.map((m) => (
                  <tr key={m.profileId} data-testid="staff-row">
                    <th scope="row" className={`${TD} text-start font-semibold whitespace-nowrap`}>
                      {m.firstName}
                      {m.profileId === profile.id ? <span className="font-normal text-muted"> (you)</span> : null}
                    </th>
                    <td className={TD}>
                      <span className="flex flex-wrap gap-1">
                        {m.roles.map((r) => (
                          <span key={r} className="tag">
                            {ROLE_NAMES[r]}
                          </span>
                        ))}
                      </span>
                    </td>
                    <td className={`${TD} font-mono text-xs whitespace-nowrap`}>{m.profileId}</td>
                    <td className={`${TD} whitespace-nowrap text-muted`}>{m.grantedAt ? formatDate(m.grantedAt) : "—"}</td>
                    <td className={TD}>
                      <button type="button" className="btn-secondary btn-sm" onClick={() => edit(m)}>
                        Change<span className="sr-only"> {m.firstName}&apos;s roles</span>
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableBox>
        ) : null}
      </section>
    </>
  );
}
