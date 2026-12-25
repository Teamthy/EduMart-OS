"use client";

import Link from "next/link";
import { useRef, useState, type FormEvent } from "react";
import { Icon } from "@/components/icons";
import { ApiError, unwrap, type WalletEntry } from "@/lib/api/client";
import { formatDateTime } from "@/lib/admin/format";
import { adjustmentText, readAdjustment, type Adjustment, type AdjustmentErrors } from "@/lib/admin/payments";
import type { AdminWallet } from "@/lib/admin/types";
import { formatPoints } from "@/lib/format";
import { api } from "@/lib/session";
import { signed } from "@/lib/wallet/entries";
import { requestIds } from "@/lib/wallet/request-id";
import { ConfirmDialog } from "./dialogs";
import { ErrorNote, errorMessage, Loading, PageTitle, TableBox, TD, TH, useLoad } from "./ui";

const EMPTY: Adjustment = { direction: "add", points: "", note: "" };
const KIND_NAMES: Record<WalletEntry["kind"], string> = { topup: "Top-up", spend: "Practice or mock exam", refund: "Refund", adjustment: "Adjustment" };

/** A person's points: the balance, the ledger, and the form that adds points or takes them away. */
export function WalletAdmin({ profileId }: { profileId: string }) {
  const { state, reload, set } = useLoad(profileId, () => unwrap(api.GET("/v1/admin/wallets/{profileId}", { params: { path: { profileId } } })));
  const [more, setMore] = useState<{ busy: boolean; error?: string }>({ busy: false });

  async function loadMore(wallet: AdminWallet) {
    setMore({ busy: true });
    try {
      const next = await unwrap(api.GET("/v1/admin/wallets/{profileId}", { params: { path: { profileId }, query: { cursor: wallet.nextCursor } } }));
      set({ ...next, entries: [...wallet.entries, ...next.entries] });
      setMore({ busy: false });
    } catch (err) {
      setMore({ busy: false, error: errorMessage(err) });
    }
  }

  const wallet = state.status === "ready" ? state.data : undefined;
  return (
    <>
      <Link href="/admin/payments" className="inline-flex min-h-12 items-center gap-1 text-13 font-semibold text-muted">
        <Icon name="back" size={16} />
        Payments
      </Link>
      <PageTitle title={wallet ? `${wallet.firstName}’s wallet` : "Wallet"}>
        Account <span className="font-mono break-all">{profileId}</span>
      </PageTitle>
      {state.status === "loading" ? <Loading /> : null}
      {state.status === "error" ? <ErrorNote message={state.message} onRetry={() => void reload()} /> : null}
      {wallet ? (
        <>
          <div className="mt-4 grid items-start gap-4 lg:grid-cols-[18rem_minmax(0,1fr)]">
            <section className="flex flex-col gap-2 rounded-hero bg-lavender p-4.5" aria-label="Balance">
              <p className="font-display text-3xl leading-none font-bold" data-testid="admin-balance">
                {formatPoints(wallet.balance)}
              </p>
              <Link href={`/admin/payments?profileId=${profileId}`} className="inline-flex min-h-12 items-center text-sm font-semibold text-ink underline">
                This person’s payments
              </Link>
            </section>
            <AdjustForm wallet={wallet} onDone={set} />
          </div>
          <Ledger wallet={wallet} busy={more.busy} error={more.error} onMore={() => void loadMore(wallet)} />
        </>
      ) : null}
    </>
  );
}

function AdjustForm({ wallet, onDone }: { wallet: AdminWallet; onDone: (wallet: AdminWallet) => void }) {
  const [form, setForm] = useState<Adjustment>(EMPTY);
  const [errors, setErrors] = useState<AdjustmentErrors>({});
  const [asking, setAsking] = useState<{ deltaPoints: number; note: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState("");
  // The same change sent again after a lost reply keeps its id, so it is made once.
  const ids = useRef(requestIds());

  function change(patch: Partial<Adjustment>) {
    setForm((f) => ({ ...f, ...patch }));
    setErrors({});
    setDone("");
  }

  function refuse(next: AdjustmentErrors) {
    setErrors(next);
    document.getElementById(next.points ? "adjust-points" : "adjust-note")?.focus();
  }

  function review(event: FormEvent) {
    event.preventDefault();
    const read = readAdjustment(form);
    if (!read.ok) return refuse(read.errors);
    setErrors({});
    setError(null);
    setDone("");
    setAsking({ deltaPoints: read.deltaPoints, note: read.note });
  }

  async function save() {
    if (!asking || busy) return;
    setBusy(true);
    setError(null);
    try {
      const after = await unwrap(api.POST("/v1/admin/wallets/{profileId}/adjust", { params: { path: { profileId: wallet.profileId } }, body: { ...asking, clientRequestId: ids.current.idFor(JSON.stringify(asking)) } }));
      ids.current.clear();
      onDone(after);
      setDone(`Done: ${formatPoints(Math.abs(asking.deltaPoints))} ${asking.deltaPoints < 0 ? "taken away" : "added"}. The balance is now ${formatPoints(after.balance)}.`);
      setForm(EMPTY);
      setAsking(null);
    } catch (err) {
      const fields = err instanceof ApiError ? err.fields : {};
      if (fields.deltaPoints || fields.note) {
        setAsking(null);
        // The dialog has to be gone before the field behind it can take the focus.
        requestAnimationFrame(() => refuse({ points: fields.deltaPoints, note: fields.note }));
      } else if (err instanceof ApiError && err.code !== "network" && err.status < 500) {
        setError(err.message);
      } else {
        setError("No answer came. Press again: the change is made only once.");
      }
    }
    setBusy(false);
  }

  const after = asking ? wallet.balance + asking.deltaPoints : 0;
  return (
    <section className="card" aria-labelledby="adjust-heading">
      <h2 id="adjust-heading" className="title-section">
        Adjust the points
      </h2>
      <form className="mt-3 grid gap-3" onSubmit={review} noValidate>
        <fieldset className="grid min-w-0 gap-2 sm:grid-cols-2">
          <legend className="label">What should happen?</legend>
          <label className="choice">
            <input type="radio" name="direction" className="size-5 shrink-0" checked={form.direction === "add"} onChange={() => change({ direction: "add" })} />
            <span className="font-semibold">Add points</span>
          </label>
          <label className="choice">
            <input type="radio" name="direction" className="size-5 shrink-0" checked={form.direction === "take"} onChange={() => change({ direction: "take" })} />
            <span className="font-semibold">Take points away</span>
          </label>
        </fieldset>
        <div>
          <label htmlFor="adjust-points" className="label">
            Number of points
          </label>
          <input
            id="adjust-points"
            className="field"
            inputMode="numeric"
            autoComplete="off"
            maxLength={10}
            value={form.points}
            onChange={(e) => change({ points: e.target.value })}
            aria-invalid={errors.points ? true : undefined}
            aria-describedby={errors.points ? "adjust-points-error" : undefined}
          />
          {errors.points ? (
            <p id="adjust-points-error" role="alert" className="mt-1 text-13 font-semibold text-wrong">
              {errors.points}
            </p>
          ) : null}
        </div>
        <div>
          <label htmlFor="adjust-note" className="label">
            Why
          </label>
          <textarea
            id="adjust-note"
            className="field py-3"
            rows={2}
            maxLength={500}
            value={form.note}
            onChange={(e) => change({ note: e.target.value })}
            aria-invalid={errors.note ? true : undefined}
            aria-describedby={errors.note ? "adjust-note-error adjust-note-hint" : "adjust-note-hint"}
          />
          <p id="adjust-note-hint" className="mt-1 text-xs text-muted">
            Kept in the ledger and the audit log. The student sees only “Adjustment by Edumart”.
          </p>
          {errors.note ? (
            <p id="adjust-note-error" role="alert" className="mt-1 text-13 font-semibold text-wrong">
              {errors.note}
            </p>
          ) : null}
        </div>
        <p role="status" className={done ? "rounded-field bg-correct-tint p-3 text-sm font-semibold text-correct" : "sr-only"} data-testid="adjust-done">
          {done}
        </p>
        <div>
          <button type="submit" className="btn-primary">
            Review the change
          </button>
        </div>
      </form>
      <ConfirmDialog
        open={asking !== null}
        title={asking ? `${adjustmentText(asking.deltaPoints)}?` : ""}
        confirmLabel={asking ? adjustmentText(asking.deltaPoints) : ""}
        busy={busy}
        error={error}
        onConfirm={() => void save()}
        onCancel={() => {
          if (!busy) setAsking(null);
        }}
      >
        <p>
          {wallet.firstName} holds {formatPoints(wallet.balance)}
          {after >= 0 ? ` and will hold ${formatPoints(after)}` : ""}.
        </p>
        <p className="mt-1 break-words">Reason: {asking?.note}</p>
      </ConfirmDialog>
    </section>
  );
}

function Ledger({ wallet, busy, error, onMore }: { wallet: AdminWallet; busy: boolean; error?: string; onMore: () => void }) {
  return (
    <section className="mt-8" aria-labelledby="ledger-heading">
      <h2 id="ledger-heading" className="title-section">
        Ledger
      </h2>
      {wallet.entries.length === 0 ? (
        <p className="card mt-3 text-sm text-muted">Nothing has been added or spent yet.</p>
      ) : (
        <TableBox label="Ledger">
          <table className="w-full min-w-[46rem] border-collapse" data-testid="ledger">
            <thead>
              <tr>
                <th scope="col" className={TH}>When</th>
                <th scope="col" className={TH}>What</th>
                <th scope="col" className={`${TH} text-end!`}>Points</th>
                <th scope="col" className={`${TH} text-end!`}>Balance after</th>
                <th scope="col" className={TH}>Note</th>
                <th scope="col" className={TH}>Made by</th>
              </tr>
            </thead>
            <tbody>
              {wallet.entries.map((e) => (
                <tr key={e.id} data-testid="ledger-row" data-kind={e.kind}>
                  <td className={`${TD} whitespace-nowrap`}>{formatDateTime(e.createdAt)}</td>
                  <td className={TD}>
                    {e.paymentId ? (
                      <Link href={`/admin/payments/${e.paymentId}`} className="text-ink underline">
                        {KIND_NAMES[e.kind]}
                      </Link>
                    ) : (
                      KIND_NAMES[e.kind]
                    )}
                  </td>
                  <td className={`${TD} text-end font-semibold tabular-nums ${e.delta > 0 ? "text-correct" : ""}`}>{signed(e.delta)}</td>
                  <td className={`${TD} text-end tabular-nums`}>{e.balanceAfter.toLocaleString("en-NG")}</td>
                  <td className={`${TD} max-w-72 break-words`}>{e.note || "—"}</td>
                  <td className={`${TD} w-44 font-mono text-xs break-all`}>
                    {e.actorId ?? "—"}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </TableBox>
      )}
      {error ? <ErrorNote message={error} /> : null}
      {wallet.nextCursor ? (
        <button type="button" className="btn-secondary mt-3 w-full sm:w-auto" disabled={busy} onClick={onMore}>
          {busy ? "Loading…" : "Load more"}
        </button>
      ) : null}
    </section>
  );
}
