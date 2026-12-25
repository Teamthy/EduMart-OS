"use client";

import { useRef, useState, type FormEvent } from "react";
import { ApiError, unwrap, type Pricing } from "@/lib/api/client";
import { formatNaira, formatPoints } from "@/lib/format";
import { api } from "@/lib/session";
import { requestIds } from "@/lib/wallet/request-id";
import { isWebAddress, pointsFor, readAmount } from "@/lib/wallet/top-up";

/**
 * Choose an amount, see the points it gives, and go to Paystack's page to pay. No card is ever
 * typed here. `onSettled` is called when it turns out that the payment was already made.
 */
export function TopUp({ pricing, onSettled }: { pricing: Pricing; onSettled: () => void }) {
  const [text, setText] = useState("");
  const [fieldError, setFieldError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // State changes too late to stop the second half of a double tap; this does not.
  const sending = useRef(false);
  const ids = useRef(requestIds());

  if (!pricing.purchasable) {
    return (
      <section className="card flex flex-col gap-1" aria-labelledby="top-up-heading" data-testid="top-up-closed">
        <h2 id="top-up-heading" className="title-section">
          Top-ups are not open yet
        </h2>
        <p className="text-sm text-muted">You can keep using your free questions every day.</p>
      </section>
    );
  }

  const amount = readAmount(text, pricing);

  function choose(value: string) {
    setText(value);
    setFieldError(null);
    setError(null);
  }

  function refuse(message: string) {
    setFieldError(message);
    document.getElementById("top-up-amount")?.focus();
  }

  async function open(naira: number) {
    const clientRequestId = ids.current.idFor(String(naira));
    return unwrap(api.POST("/v1/payments", { body: { amountNaira: naira, clientRequestId } }));
  }

  async function pay(event: FormEvent) {
    event.preventDefault();
    if (sending.current) return;
    if (!amount.ok) return refuse(amount.error);
    sending.current = true;
    setBusy(true);
    setError(null);
    try {
      let payment = await open(amount.naira);
      if (payment.status === "success") {
        // The student paid, came back to this page and pressed again. Nothing new was opened.
        ids.current.clear();
        setError(`Your ${formatNaira(amount.naira)} top-up has already been paid and the points are in your balance. Press again to pay for another.`);
        onSettled();
      } else {
        if (payment.status !== "pending") {
          // The earlier attempt is over. This is a new one.
          ids.current.clear();
          payment = await open(amount.naira);
        }
        if (isWebAddress(payment.authorizationUrl)) {
          // Stays busy: the page is about to be left.
          window.location.assign(payment.authorizationUrl);
          return;
        }
        setError("We could not open the payment page. Try again in a moment.");
      }
    } catch (err) {
      const problem = err instanceof ApiError ? err.fields.amountNaira : undefined;
      if (problem) refuse(problem);
      else setError((err instanceof ApiError ? Object.values(err.fields)[0] : undefined) ?? (err instanceof Error ? err.message : "Something went wrong."));
    }
    sending.current = false;
    setBusy(false);
  }

  return (
    <section aria-labelledby="top-up-heading">
      <h2 id="top-up-heading" className="title-section">
        Top up
      </h2>
      <form className="mt-2.5 flex flex-col gap-3.5" onSubmit={(e) => void pay(e)} noValidate>
        <div role="group" aria-label="Amounts" className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          {pricing.topupPresetsNaira.map((naira) => {
            const chosen = amount.ok && amount.naira === naira;
            return (
              <button
                key={naira}
                type="button"
                aria-pressed={chosen}
                disabled={busy}
                onClick={() => choose(String(naira))}
                className={`min-h-12 rounded-field border text-15 font-semibold ${chosen ? "border-ink bg-ink text-white" : "border-border bg-white text-ink"}`}
              >
                {formatNaira(naira)}
              </button>
            );
          })}
        </div>
        <div>
          <label htmlFor="top-up-amount" className="label">
            Or type an amount in naira
          </label>
          <input
            id="top-up-amount"
            className="field"
            inputMode="numeric"
            autoComplete="off"
            maxLength={12}
            value={text}
            disabled={busy}
            onChange={(e) => choose(e.target.value)}
            aria-invalid={fieldError ? true : undefined}
            aria-describedby={fieldError ? "top-up-error" : "top-up-hint"}
          />
          <p id="top-up-hint" className="mt-1 text-xs text-muted">
            Any whole amount from {formatNaira(pricing.topupMinNaira)} to {formatNaira(pricing.topupMaxNaira)}.
          </p>
          {fieldError ? (
            <p id="top-up-error" role="alert" className="mt-1 text-13 font-semibold text-wrong">
              {fieldError}
            </p>
          ) : null}
        </div>
        <p role="status" className={amount.ok ? "alert-info" : "sr-only"} data-testid="top-up-gives">
          {amount.ok ? `${formatNaira(amount.naira)} gives ${formatPoints(pointsFor(amount.naira, pricing))}.` : ""}
        </p>
        {error ? (
          <p role="alert" className="alert-error">
            {error}
          </p>
        ) : null}
        <button type="submit" className="btn-primary" disabled={busy}>
          {busy ? "Opening Paystack…" : "Pay with Paystack"}
        </button>
        <p className="text-xs text-muted">You pay on Paystack’s own page. Edumart never sees your card.</p>
      </form>
    </section>
  );
}
