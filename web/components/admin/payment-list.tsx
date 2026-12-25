"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { unwrap, type PaymentStatus } from "@/lib/api/client";
import { formatDateTime, isAccountId } from "@/lib/admin/format";
import { NO_PAYMENT_FILTERS, PAYMENT_STATUS_NAMES, PAYMENT_STATUSES, paymentFiltersFromSearch, paymentQuery, type PaymentFilters } from "@/lib/admin/payments";
import type { AdminPayment } from "@/lib/admin/types";
import { formatKobo } from "@/lib/format";
import { api } from "@/lib/session";
import { ErrorNote, errorMessage, Loading, PageTitle, TableBox, TD, TH } from "./ui";

type List = { status: "loading" | "ready" | "error"; items: AdminPayment[]; nextCursor?: string; message?: string; loadingMore?: boolean };

const ID_HINT = "An account ID looks like 3f2b8c1e-5a4d-4c2b-9e1f-0a1b2c3d4e5f. The student copies it from their Profile page.";

const STATUS_TONE: Record<PaymentStatus, string> = {
  pending: "bg-notice-tint text-notice",
  success: "bg-correct-tint text-correct",
  failed: "bg-wrong-tint text-wrong",
  abandoned: "bg-track text-ink",
  refunded: "bg-track text-ink",
};

/** A payment's status. The word carries the meaning; the colour only helps the eye. */
export function PaymentPill({ status }: { status: PaymentStatus }) {
  return (
    <span data-testid="payment-status" data-status={status} className={`inline-block rounded-full px-2.5 py-1 text-xs font-bold whitespace-nowrap ${STATUS_TONE[status]}`}>
      {PAYMENT_STATUS_NAMES[status]}
    </span>
  );
}

/** Every top-up, newest first, and the way into a person's wallet. */
export function PaymentList() {
  const search = useSearchParams();
  const [filters, setFilters] = useState<PaymentFilters>(() => paymentFiltersFromSearch(search));
  const [draft, setDraft] = useState<PaymentFilters>(filters);
  const [idError, setIdError] = useState<string | null>(null);
  const [list, setList] = useState<List>({ status: "loading", items: [] });
  const run = useRef(0);

  const load = useCallback(
    async (cursor?: string) => {
      const mine = ++run.current;
      if (cursor) setList((l) => ({ ...l, loadingMore: true, message: undefined }));
      else setList({ status: "loading", items: [] });
      try {
        const page = await unwrap(api.GET("/v1/admin/payments", { params: { query: { ...paymentQuery(filters), limit: 50, ...(cursor ? { cursor } : {}) } } }));
        if (mine !== run.current) return;
        setList((l) => ({ status: "ready", items: cursor ? [...l.items, ...page.data] : page.data, nextCursor: page.nextCursor }));
      } catch (err) {
        if (mine !== run.current) return;
        setList((l) => (cursor ? { ...l, loadingMore: false, message: errorMessage(err) } : { status: "error", items: [], message: errorMessage(err) }));
      }
    },
    [filters],
  );
  useEffect(() => {
    void load();
  }, [load]);

  function show(next: PaymentFilters) {
    setDraft(next);
    setFilters(next);
    setIdError(null);
    // The address keeps the filters, so coming back from a payment finds the same list.
    const query = new URLSearchParams(Object.entries(paymentQuery(next)).map(([k, v]) => [k, String(v)])).toString();
    window.history.replaceState(null, "", query ? `/admin/payments?${query}` : "/admin/payments");
  }

  function apply(event: FormEvent) {
    event.preventDefault();
    const next = { ...draft, reference: draft.reference.trim(), profileId: draft.profileId.trim().toLowerCase() };
    if (next.profileId && !isAccountId(next.profileId)) {
      setIdError(ID_HINT);
      document.getElementById("payment-account")?.focus();
      return;
    }
    show(next);
  }

  return (
    <>
      <PageTitle title="Payments">Top-ups made through Paystack, newest first. Points are added only when Paystack confirms the exact amount.</PageTitle>

      <OpenWallet />

      <form className="mt-6 grid gap-2.5 sm:grid-cols-2 lg:grid-cols-[11rem_minmax(0,1fr)_minmax(0,1.4fr)_auto]" role="search" aria-label="Filter payments" onSubmit={apply} noValidate>
        <div>
          <label htmlFor="payment-status" className="label">
            Status
          </label>
          <select id="payment-status" className="field" value={draft.status} onChange={(e) => setDraft((d) => ({ ...d, status: e.target.value as PaymentFilters["status"] }))}>
            <option value="">Any</option>
            {PAYMENT_STATUSES.map((s) => (
              <option key={s} value={s}>
                {PAYMENT_STATUS_NAMES[s]}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor="payment-reference" className="label">
            Reference
          </label>
          <input id="payment-reference" className="field font-mono text-sm" value={draft.reference} onChange={(e) => setDraft((d) => ({ ...d, reference: e.target.value }))} maxLength={100} spellCheck={false} autoComplete="off" />
        </div>
        <div>
          <label htmlFor="payment-account" className="label">
            Student’s account ID
          </label>
          <input
            id="payment-account"
            className="field font-mono text-sm"
            value={draft.profileId}
            onChange={(e) => {
              setDraft((d) => ({ ...d, profileId: e.target.value }));
              setIdError(null);
            }}
            spellCheck={false}
            autoComplete="off"
            aria-invalid={idError ? true : undefined}
            aria-describedby={idError ? "payment-account-error" : undefined}
          />
          {idError ? (
            <p id="payment-account-error" role="alert" className="mt-1 text-13 font-semibold text-wrong">
              {idError}
            </p>
          ) : null}
        </div>
        <div className="flex items-end gap-2">
          <button type="submit" className="btn-primary btn-sm min-h-[3.125rem]!">
            Filter
          </button>
          <button type="button" className="btn-ghost btn-sm min-h-[3.125rem]!" onClick={() => show(NO_PAYMENT_FILTERS)}>
            Clear
          </button>
        </div>
        <label className="flex min-h-12 items-center gap-3 text-15 font-semibold sm:col-span-2 lg:col-span-4">
          <input type="checkbox" className="size-5" checked={draft.needsReview} onChange={(e) => show({ ...filters, needsReview: e.target.checked })} />
          Only payments to check
        </label>
      </form>

      {list.status === "loading" ? <Loading /> : null}
      {list.status === "error" ? <ErrorNote message={list.message ?? "Something went wrong."} onRetry={() => void load()} /> : null}
      {list.status === "ready" && list.items.length === 0 ? <p className="card mt-4 text-sm text-muted">No payments match.</p> : null}
      {list.items.length > 0 ? (
        <TableBox label="Payments">
          <table className="w-full min-w-[46rem] border-collapse" data-testid="payments">
            <thead>
              <tr>
                <th scope="col" className={TH}>Reference</th>
                <th scope="col" className={TH}>Opened</th>
                <th scope="col" className={`${TH} text-end!`}>Amount</th>
                <th scope="col" className={`${TH} text-end!`}>Points</th>
                <th scope="col" className={TH}>Status</th>
                <th scope="col" className={TH}>Student</th>
              </tr>
            </thead>
            <tbody>
              {list.items.map((p) => (
                <tr key={p.id} data-testid="payment-row">
                  <th scope="row" className={`${TD} text-start font-mono text-xs font-semibold`}>
                    <Link href={`/admin/payments/${p.id}`} className="inline-flex min-h-6 items-center break-all text-ink underline">
                      {p.reference}
                    </Link>
                  </th>
                  <td className={`${TD} whitespace-nowrap`}>{formatDateTime(p.createdAt)}</td>
                  <td className={`${TD} text-end tabular-nums`}>{formatKobo(p.amountKobo)}</td>
                  <td className={`${TD} text-end tabular-nums`}>{p.points.toLocaleString("en-NG")}</td>
                  <td className={TD}>
                    <span className="flex flex-wrap gap-1">
                      <PaymentPill status={p.status} />
                      {p.needsReview ? <span className="badge">To check</span> : null}
                    </span>
                  </td>
                  <td className={TD}>
                    {p.profileId ? (
                      <Link href={`/admin/wallets/${p.profileId}`} className="font-mono text-xs text-ink underline">
                        {p.profileId.slice(0, 8)}
                        <span className="sr-only">: open this student’s wallet</span>
                      </Link>
                    ) : (
                      <span className="text-muted">Deleted account</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </TableBox>
      ) : null}
      {list.status === "ready" && list.message ? <ErrorNote message={list.message} /> : null}
      {list.nextCursor ? (
        <button type="button" className="btn-secondary mt-3 w-full sm:w-auto" disabled={list.loadingMore} onClick={() => void load(list.nextCursor)}>
          {list.loadingMore ? "Loading…" : "Load more"}
        </button>
      ) : null}
    </>
  );
}

/** A wallet is found by the account ID the student reads out from their Profile page. */
function OpenWallet() {
  const router = useRouter();
  const [id, setId] = useState("");
  const [error, setError] = useState<string | null>(null);

  function open(event: FormEvent) {
    event.preventDefault();
    const wanted = id.trim().toLowerCase();
    if (!isAccountId(wanted)) {
      setError(ID_HINT);
      document.getElementById("wallet-account")?.focus();
      return;
    }
    router.push(`/admin/wallets/${wanted}`);
  }

  return (
    <form className="card mt-5 flex max-w-2xl flex-wrap items-end gap-2.5" onSubmit={open} noValidate aria-label="Open a wallet">
      <div className="min-w-0 flex-1 basis-64">
        <label htmlFor="wallet-account" className="label">
          Open a student’s wallet by account ID
        </label>
        <input
          id="wallet-account"
          className="field font-mono text-sm"
          value={id}
          onChange={(e) => {
            setId(e.target.value);
            setError(null);
          }}
          spellCheck={false}
          autoComplete="off"
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? "wallet-account-error" : undefined}
        />
        {error ? (
          <p id="wallet-account-error" role="alert" className="mt-1 text-13 font-semibold text-wrong">
            {error}
          </p>
        ) : null}
      </div>
      <button type="submit" className="btn-secondary btn-sm min-h-[3.125rem]!">
        Open wallet
      </button>
    </form>
  );
}
