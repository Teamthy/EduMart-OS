"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import { ApiError, unwrap, type Payment } from "@/lib/api/client";
import { formatKobo, formatPoints } from "@/lib/format";
import { api, useSession } from "@/lib/session";
import { failureText, outcomeOf, POLL_DELAYS, returnReference } from "@/lib/wallet/poll";
import { isWebAddress } from "@/lib/wallet/top-up";

type State =
  | { kind: "checking" }
  | { kind: "paid"; payment: Payment; balance?: number }
  | { kind: "not-paid" | "refunded" | "waiting"; payment: Payment }
  | { kind: "missing" }
  | { kind: "error"; message: string };

const pause = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

/**
 * The page Paystack sends the student back to. Coming back proves nothing: what is shown is only
 * what the API says about the payment, and the API asks Paystack. It looks again for about two
 * minutes, then says that nothing more needs doing.
 */
export function PaymentReturn() {
  const session = useSession();
  const { reload, noteBalance } = session;
  const reference = returnReference(useSearchParams());
  const [state, setState] = useState<State>({ kind: "checking" });
  const [round, setRound] = useState(0);
  const signedIn = session.status === "ready";

  useEffect(() => {
    if (!signedIn) return;
    if (!reference) {
      setState({ kind: "missing" });
      return;
    }
    let cancelled = false;
    setState({ kind: "checking" });

    /** What the API says now. The list finds the payment; reading it alone makes the API ask Paystack. */
    async function look(known: Payment | null): Promise<Payment | null> {
      const id = known?.id ?? (await unwrap(api.GET("/v1/payments", { params: { query: { reference: reference! } } }))).data[0]?.id;
      return id ? unwrap(api.GET("/v1/payments/{paymentId}", { params: { path: { paymentId: id } } })) : null;
    }

    void (async () => {
      let payment: Payment | null = null;
      let problem = "Something went wrong.";
      for (const delay of [0, ...POLL_DELAYS]) {
        if (delay) await pause(delay);
        if (cancelled) return;
        try {
          payment = await look(payment);
          if (cancelled) return;
          if (!payment) return setState({ kind: "missing" });
          const outcome = outcomeOf(payment.status);
          if (outcome === "paid") {
            setState({ kind: "paid", payment });
            const wallet = await unwrap(api.GET("/v1/me/wallet")).catch(() => null);
            if (cancelled || !wallet) return;
            setState({ kind: "paid", payment, balance: wallet.balance });
            noteBalance(wallet.balance);
            return;
          }
          if (outcome !== "waiting") return setState({ kind: outcome, payment });
        } catch (err) {
          if (cancelled) return;
          if (err instanceof ApiError && err.code === "unauthenticated") return void reload();
          if (err instanceof ApiError && err.status >= 400 && err.status < 500 && err.status !== 429) return setState({ kind: "error", message: err.message });
          // A dropped connection: keep looking, the next try may get through.
          problem = err instanceof Error ? err.message : problem;
        }
      }
      if (!cancelled) setState(payment ? { kind: "waiting", payment } : { kind: "error", message: problem });
    })();
    return () => {
      cancelled = true;
    };
  }, [signedIn, reference, round, reload, noteBalance]);

  let view: ReactNode;
  if (session.status === "signed-out") {
    const next = `/wallet/return${reference ? `?reference=${encodeURIComponent(reference)}` : ""}`;
    view = (
      <Panel tone="bg-sky" title="Sign in to see your top-up" actions={<Link href={`/sign-in?next=${encodeURIComponent(next)}`} className="btn-primary">Sign in</Link>}>
        If you paid, your points are safe. Sign in and we will bring you back here.
      </Panel>
    );
  } else if (session.status === "error") {
    view = <Failure message={session.message} onRetry={() => void reload()} />;
  } else if (session.status === "loading" || state.kind === "checking") {
    view = (
      <Panel tone="bg-lavender" title="Checking your payment…" busy>
        We are asking Paystack. This usually takes a few seconds.
      </Panel>
    );
  } else {
    view = <Result state={state} onAgain={() => setRound((n) => n + 1)} />;
  }

  return (
    <main id="main" className="mx-auto flex min-h-dvh w-full max-w-md flex-col px-5 pt-6 pb-5">
      <p className="font-display text-xl font-bold">Edumart</p>
      {/* One region that stays while its content changes, so each change is read out. */}
      <div role="status" aria-live="polite" className="mt-6 flex flex-1 flex-col gap-4" data-testid="return" data-state={session.status === "signed-out" ? "signed-out" : state.kind}>
        {view}
      </div>
    </main>
  );
}

function Result({ state, onAgain }: { state: Exclude<State, { kind: "checking" }>; onAgain: () => void }) {
  const toWallet = (className: string, label = "Go to your points") => (
    <Link href="/wallet" className={className}>
      {label}
    </Link>
  );
  const again = (
    <button type="button" className="btn-primary" onClick={onAgain}>
      Check again
    </button>
  );
  switch (state.kind) {
    case "paid":
      return (
        <Panel
          tone="bg-mint"
          title={`${formatPoints(state.payment.points)} added`}
          actions={
            <>
              <Link href="/practice" className="btn-primary">
                Practise now
              </Link>
              {toWallet("btn-secondary")}
            </>
          }
        >
          Your {formatKobo(state.payment.amountKobo)} top-up went through.
          {state.balance === undefined ? "" : ` You now have ${formatPoints(state.balance)}.`}
        </Panel>
      );
    case "not-paid":
      return (
        <Panel tone="bg-orange" title="The payment did not go through" actions={toWallet("btn-primary", "Try again")}>
          {failureText(state.payment.failureReason)}
        </Panel>
      );
    case "refunded":
      return (
        <Panel tone="bg-sky" title="This payment was refunded" actions={toWallet("btn-primary")}>
          {formatKobo(state.payment.amountKobo)} was returned through Paystack.
        </Panel>
      );
    case "waiting":
      return (
        <Panel
          tone="bg-sky"
          title="Paystack has not confirmed it yet"
          actions={
            <>
              {again}
              {isWebAddress(state.payment.authorizationUrl) ? (
                <a href={state.payment.authorizationUrl} className="btn-secondary">
                  I have not paid yet
                </a>
              ) : null}
              {toWallet("btn-ghost")}
            </>
          }
        >
          If you paid, your points will appear by themselves. There is nothing more to do, and you can close this page.
        </Panel>
      );
    case "missing":
      return (
        <Panel tone="bg-orange" title="We cannot find this payment" actions={toWallet("btn-primary")}>
          No top-up on this account has this reference. If you paid from another Edumart account, sign in to that one.
        </Panel>
      );
    case "error":
      return <Failure message={state.message} onRetry={onAgain} />;
  }
}

function Failure({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <Panel
      tone="bg-orange"
      title="We could not check your payment"
      actions={
        <button type="button" className="btn-primary" onClick={onRetry}>
          Check again
        </button>
      }
    >
      {message} If you paid, your points will still appear by themselves.
    </Panel>
  );
}

function Panel({ tone, title, busy = false, actions, children }: { tone: string; title: string; busy?: boolean; actions?: ReactNode; children: ReactNode }) {
  return (
    <>
      <div className={`flex flex-col gap-2 rounded-hero p-4.5 ${tone}`}>
        <h1 className="flex items-center gap-3 font-display text-26 leading-tight font-bold">
          {busy ? <span aria-hidden className="spinner" /> : null}
          {title}
        </h1>
        <p className="text-15 text-ink-soft">{children}</p>
      </div>
      {actions ? <div className="mt-auto flex flex-col gap-2">{actions}</div> : null}
    </>
  );
}
