"use client";

import Link from "next/link";
import { useState, type ReactNode } from "react";
import { Icon } from "@/components/icons";
import { ApiError, unwrap } from "@/lib/api/client";
import { formatDateTime } from "@/lib/admin/format";
import { PAYMENT_STATUS_NAMES, reviewText } from "@/lib/admin/payments";
import { formatKobo, formatPoints } from "@/lib/format";
import { api } from "@/lib/session";
import { NoteDialog } from "./dialogs";
import { PaymentPill } from "./payment-list";
import { ErrorNote, errorMessage, Loading, PageTitle, TableBox, TD, TH, useLoad } from "./ui";

/** One top-up: what was asked for, what Paystack said, and whether the points arrived. */
export function PaymentDetail({ id }: { id: string }) {
  const path = { params: { path: { paymentId: id } } };
  const { state, reload, set } = useLoad(id, () => unwrap(api.GET("/v1/admin/payments/{paymentId}", path)));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState("");
  const [resolving, setResolving] = useState<{ error?: string } | null>(null);

  async function check() {
    setBusy(true);
    setError(null);
    setDone("");
    try {
      const after = await unwrap(api.POST("/v1/admin/payments/{paymentId}/reconcile", path));
      set(after);
      setDone(`Paystack was asked. Status: ${PAYMENT_STATUS_NAMES[after.payment.status].toLowerCase()}. ${after.credited ? "The points are in the wallet." : "No points have been added."}`);
    } catch (err) {
      setError(errorMessage(err));
    }
    setBusy(false);
  }

  async function resolve(reviewReason: string, note: string) {
    setBusy(true);
    setDone("");
    try {
      set(await unwrap(api.POST("/v1/admin/payments/{paymentId}/resolve-review", { ...path, body: { reviewReason, note } })));
      setResolving(null);
      setDone("Marked as dealt with.");
    } catch (err) {
      if (err instanceof ApiError && err.code === "conflict") {
        // Something new arrived, or someone else dealt with it: show what is true now.
        setResolving(null);
        setError(err.message);
        void reload();
      } else {
        setResolving({ error: errorMessage(err) });
      }
    }
    setBusy(false);
  }

  const back = (
    <Link href="/admin/payments" className="inline-flex min-h-12 items-center gap-1 text-13 font-semibold text-muted">
      <Icon name="back" size={16} />
      Payments
    </Link>
  );
  if (state.status !== "ready") {
    return (
      <>
        {back}
        <PageTitle title="Payment" />
        {state.status === "loading" ? <Loading /> : <ErrorNote message={state.message} onRetry={() => void reload()} />}
      </>
    );
  }

  const { payment: p, events, credited } = state.data;
  const facts: [string, ReactNode][] = [
    ["Amount", formatKobo(p.amountKobo)],
    ["Points", formatPoints(p.points)],
    [
      "Points added to the wallet",
      <span key="credited" data-testid="credited" className={credited ? "text-correct" : undefined}>
        {credited ? "Yes" : "No"}
      </span>,
    ],
    [
      "Student",
      p.profileId ? (
        <Link key="student" href={`/admin/wallets/${p.profileId}`} className="font-semibold text-violet underline">
          Open the wallet
        </Link>
      ) : (
        "Deleted account"
      ),
    ],
    ["Opened", formatDateTime(p.createdAt)],
    ["Paid", p.paidAt ? formatDateTime(p.paidAt) : "—"],
    ["Paid by", p.channel ?? "—"],
    ["Paystack last asked", p.lastCheckedAt ? formatDateTime(p.lastCheckedAt) : "Not yet"],
    ...(p.failureReason ? [["Reason it failed", p.failureReason] as [string, ReactNode]] : []),
  ];

  return (
    <>
      {back}
      <PageTitle title="Payment" action={<PaymentPill status={p.status} />}>
        <span className="font-mono break-all">{p.reference}</span>
      </PageTitle>

      {p.needsReview ? (
        <div className="mt-4 flex max-w-2xl flex-col items-start gap-2 rounded-field bg-notice-tint p-3 text-sm font-semibold text-notice" data-testid="review-reason">
          <p>To check: {reviewText(p.reviewReason)}</p>
          <button type="button" className="btn-secondary btn-sm min-h-12!" disabled={busy} onClick={() => setResolving({})}>
            Mark as dealt with
          </button>
        </div>
      ) : null}

      <dl className="mt-4 max-w-2xl rounded-row bg-white px-4 text-sm">
        {facts.map(([label, value]) => (
          <div key={label} className="flex min-h-12 items-center justify-between gap-3 border-b border-line py-2 last:border-b-0">
            <dt className="text-muted">{label}</dt>
            <dd className="min-w-0 text-right font-semibold break-words">{value}</dd>
          </div>
        ))}
      </dl>

      <div className="mt-4 max-w-2xl">
        <button type="button" className="btn-primary" disabled={busy} onClick={() => void check()}>
          {busy ? "Asking Paystack…" : "Check with Paystack again"}
        </button>
        <p className="mt-1.5 text-xs text-muted">For a student who says they paid. If Paystack confirms it, the points are added; if not, nothing changes. It is recorded in the audit log.</p>
        <p role="status" className={done ? "alert-info mt-3" : "sr-only"} data-testid="checked">
          {done}
        </p>
        {error ? <ErrorNote message={error} /> : null}
      </div>

      {resolving ? (
        <NoteDialog
          open
          title="Mark this payment as dealt with?"
          label="What was done?"
          hint="Kept in the audit log. This moves no money and no points."
          missingText="Say what was done."
          confirmLabel="Mark as dealt with"
          maxLength={500}
          busy={busy}
          error={resolving.error}
          onCancel={() => {
            if (!busy) setResolving(null);
          }}
          onSubmit={(note) => void resolve(p.reviewReason ?? "", note)}
        />
      ) : null}

      <section className="mt-8 max-w-2xl" aria-labelledby="events-heading">
        <h2 id="events-heading" className="title-section">
          Messages from Paystack
        </h2>
        {events.length === 0 ? (
          <p className="card mt-3 text-sm text-muted">None yet. A payment can still be settled without one: the server also asks Paystack itself.</p>
        ) : (
          <TableBox label="Messages from Paystack">
            <table className="w-full min-w-[30rem] border-collapse" data-testid="payment-events">
              <thead>
                <tr>
                  <th scope="col" className={TH}>Received</th>
                  <th scope="col" className={TH}>Message</th>
                  <th scope="col" className={TH}>Dealt with</th>
                </tr>
              </thead>
              <tbody>
                {events.map((e) => (
                  <tr key={e.id}>
                    <td className={`${TD} whitespace-nowrap`}>{formatDateTime(e.receivedAt)}</td>
                    <td className={`${TD} font-mono text-13`}>{e.type}</td>
                    <td className={`${TD} whitespace-nowrap`}>{e.processedAt ? formatDateTime(e.processedAt) : "Not yet"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableBox>
        )}
      </section>
    </>
  );
}
