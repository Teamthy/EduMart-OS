"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Icon } from "@/components/icons";
import { unwrap, type Payment, type Pricing, type Wallet } from "@/lib/api/client";
import { formatKobo, formatNaira, formatPoints } from "@/lib/format";
import { api, useSession } from "@/lib/session";
import { untilReset } from "@/lib/wallet/cost";
import { isWebAddress } from "@/lib/wallet/top-up";
import { History } from "./history";
import { TopUp } from "./top-up";

type Part<T> = { status: "loading" } | { status: "error"; message: string } | { status: "ready"; data: T };

const failed = (err: unknown) => ({ status: "error" as const, message: err instanceof Error ? err.message : "Something went wrong." });

/** The student's points: what they hold, what is free, how to get more and where they went. */
export function WalletScreen() {
  const { noteBalance } = useSession();
  const [wallet, setWallet] = useState<Part<Wallet>>({ status: "loading" });
  const [pricing, setPricing] = useState<Part<Pricing>>({ status: "loading" });
  const [unfinished, setUnfinished] = useState<Payment[]>([]);
  // Counts the times the page was loaded afresh, so the parts below start again too.
  const [round, setRound] = useState(0);

  const load = useCallback(() => {
    void unwrap(api.GET("/v1/me/wallet")).then(
      (data) => {
        setWallet({ status: "ready", data });
        noteBalance(data.balance);
      },
      (err: unknown) => setWallet(failed(err)),
    );
    void unwrap(api.GET("/v1/pricing")).then(
      (data) => setPricing({ status: "ready", data }),
      (err: unknown) => setPricing(failed(err)),
    );
    void unwrap(api.GET("/v1/payments")).then(
      (page) => setUnfinished(page.data.filter((p) => p.status === "pending" && isWebAddress(p.authorizationUrl))),
      () => setUnfinished([]),
    );
  }, [noteBalance]);

  useEffect(() => {
    load();
    // Pressing Back on Paystack's page can bring this one back exactly as it was left.
    const onShow = (event: PageTransitionEvent) => {
      if (!event.persisted) return;
      setRound((n) => n + 1);
      load();
    };
    window.addEventListener("pageshow", onShow);
    return () => window.removeEventListener("pageshow", onShow);
  }, [load]);

  const staff = wallet.status === "ready" && wallet.data.staff;

  return (
    <div className="flex flex-col gap-5 lg:max-w-xl">
      <header>
        <Link href="/profile" className="inline-flex min-h-12 items-center gap-1 text-13 font-semibold text-muted">
          <Icon name="back" size={16} />
          Profile
        </Link>
        <h1 className="title-page">Your points</h1>
      </header>

      {wallet.status === "loading" ? <div className="min-h-41 rounded-hero bg-lavender" role="status" aria-label="Loading your points" /> : null}
      {wallet.status === "error" ? <Problem message={wallet.message} onRetry={load} /> : null}
      {wallet.status === "ready" ? <Balance wallet={wallet.data} /> : null}

      {unfinished.length > 0 ? <Unfinished payments={unfinished} /> : null}

      {pricing.status === "error" ? <Problem message={pricing.message} onRetry={load} /> : null}
      {pricing.status === "ready" ? (
        <>
          <TopUp key={round} pricing={pricing.data} onSettled={load} />
          {staff ? null : <Prices pricing={pricing.data} />}
        </>
      ) : null}

      <History key={`history-${round}`} />
    </div>
  );
}

function Problem({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div role="alert" className="alert-error flex flex-wrap items-center justify-between gap-3">
      <span>{message}</span>
      <button type="button" className="btn-secondary btn-sm min-h-12!" onClick={onRetry}>
        Try again
      </button>
    </div>
  );
}

function Balance({ wallet }: { wallet: Wallet }) {
  const { freeQuestionsLeftToday: left, freeQuestionsPerDay: daily, freeMocksLeft: mocks } = wallet;
  return (
    <section className="flex flex-col gap-3 rounded-hero bg-lavender p-4.5" aria-label="Balance">
      <p className="font-display text-4xl leading-none font-bold" data-testid="balance">
        {formatPoints(wallet.balance)}
      </p>
      {wallet.staff ? (
        <p className="text-sm text-ink-soft">You are on the Edumart team, so practice and mock exams are not counted or charged.</p>
      ) : (
        <ul className="flex flex-col gap-1 text-sm text-ink-soft" data-testid="free">
          <li>
            <strong className="text-ink">
              {left} of {daily}
            </strong>{" "}
            free questions left today. They start again at midnight, {untilReset(wallet.resetsAt)}.
          </li>
          <li>
            {mocks === 0 ? (
              "Your free mock exam is used."
            ) : (
              <>
                <strong className="text-ink">{mocks}</strong> free mock {mocks === 1 ? "exam" : "exams"} left.
              </>
            )}
          </li>
        </ul>
      )}
    </section>
  );
}

/** What points buy, from the prices in force. Nothing here is written into the app. */
function Prices({ pricing }: { pricing: Pricing }) {
  const rows: [string, number][] = [
    ["Each practice question after the free ones", pricing.pointsPerExtraQuestion],
    ["Mock exam, one subject", pricing.pointsPerSubjectMock],
    ["Mock exam, full sitting", pricing.pointsPerSittingMock],
  ];
  return (
    <section aria-labelledby="prices-heading">
      <h2 id="prices-heading" className="title-section">
        What points buy
      </h2>
      <dl className="mt-2.5 rounded-row bg-white px-4 text-sm" data-testid="prices">
        {rows.map(([label, points]) => (
          <div key={label} className="flex min-h-12 items-center justify-between gap-3 border-b border-line py-2 last:border-b-0">
            <dt className="text-ink-soft">{label}</dt>
            <dd className="shrink-0 font-bold">{points === 0 ? "Free" : formatPoints(points)}</dd>
          </div>
        ))}
      </dl>
      <p className="mt-2 text-xs text-muted">
        {formatNaira(1)} gives {formatPoints(pricing.pointsPerNaira)}. Points do not expire, and we always ask before using them.
      </p>
    </section>
  );
}

function Unfinished({ payments }: { payments: Payment[] }) {
  return (
    <section aria-labelledby="unfinished-heading">
      <h2 id="unfinished-heading" className="title-section">
        Unfinished payments
      </h2>
      <ul className="mt-2.5 flex flex-col gap-2" data-testid="unfinished">
        {payments.map((p) => (
          <li key={p.id} className="card flex flex-col gap-1">
            <span className="text-15 font-semibold">
              {formatKobo(p.amountKobo)} for {formatPoints(p.points)}
            </span>
            <span className="flex flex-wrap gap-x-5">
              <a href={p.authorizationUrl} className="inline-flex min-h-12 items-center font-semibold text-violet underline">
                Continue payment
              </a>
              <Link href={`/wallet/return?reference=${encodeURIComponent(p.reference)}`} className="inline-flex min-h-12 items-center font-semibold text-violet underline">
                I have paid
              </Link>
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
