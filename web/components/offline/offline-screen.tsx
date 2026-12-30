"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { BottomNav } from "@/components/bottom-nav";
import { Icon } from "@/components/icons";
import { ApiError, unwrap } from "@/lib/api/client";
import { storedUserId } from "@/lib/auth";
import { getAgain } from "@/lib/offline/download";
import { daysLeft, formatBytes, hasUnsent, titleOf, waiting, type DownloadInfo, type DownloadList, type DownloadOption, type SetRecord } from "@/lib/offline/record";
import { dropContent, listFor } from "@/lib/offline/store";
import { syncNow } from "@/lib/offline/sync";
import { saveApp } from "@/lib/offline/worker";
import { api, useSession } from "@/lib/session";
import type { DownloadSheet as Sheet } from "./download-sheet";
import { OfflinePlayer } from "./offline-player";
import { ConfirmDialog } from "./sheet";

type Server = { status: "loading" } | { status: "ready"; list: DownloadList } | { status: "offline" } | { status: "error"; message: string };

const say = (err: unknown) => (err instanceof Error ? err.message : "Something went wrong.");
const questions = (n: number) => `${n} ${n === 1 ? "question" : "questions"}`;

/**
 * Offline practice: what is on this phone, what can be added, and answers waiting to be sent.
 * It is drawn from the phone first and the API second, so it opens with no connection. The
 * service worker also shows it in place of any page that cannot be reached.
 */
export function OfflineScreen() {
  const open = useSearchParams().get("set");
  const pathname = usePathname();
  const session = useSession();
  const [userId, setUserId] = useState<string | null | undefined>(undefined);
  const [sets, setSets] = useState<SetRecord[] | null>(null);
  const [server, setServer] = useState<Server>({ status: "loading" });
  const [error, setError] = useState<string | null>(null);
  const [syncing, setSyncing] = useState(false);
  const [sheet, setSheet] = useState<DownloadOption | null>(null);
  const [DownloadSheet, setDownloadSheet] = useState<typeof Sheet | null>(null);
  const [removing, setRemoving] = useState<SetRecord | null>(null);
  const [fetching, setFetching] = useState<string | null>(null);
  const first = useRef(true);
  const leaving = useRef(false);

  const readPhone = useCallback(async (user: string) => {
    try {
      setSets(await listFor(user));
    } catch {
      setSets([]);
      setError("This browser cannot keep sets for offline use. Try Chrome, and not a private window.");
    }
  }, []);

  const send = useCallback(
    async (user: string) => {
      setSyncing(true);
      setError(null);
      try {
        await syncNow(user);
      } catch (err) {
        if (!(err instanceof ApiError && err.code === "network")) setError(`Your results could not be sent. ${say(err)}`);
      }
      setSyncing(false);
      await readPhone(user);
    },
    [readPhone],
  );

  const askServer = useCallback(async () => {
    if (!navigator.onLine) {
      setServer({ status: "offline" });
      return false;
    }
    try {
      const list = await unwrap(api.GET("/v1/downloads"));
      setServer({ status: "ready", list });
      return true;
    } catch (err) {
      setServer(err instanceof ApiError && err.code === "network" ? { status: "offline" } : { status: "error", message: say(err) });
      return false;
    }
  }, []);

  const refresh = useCallback(async () => {
    const user = storedUserId();
    setUserId(user);
    if (!user) return;
    await readPhone(user);
    if (await askServer()) await send(user);
  }, [readPhone, askServer, send]);

  // On arrival, on coming back from a set, and whenever the connection returns.
  useEffect(() => {
    if (open && !first.current) return;
    first.current = false;
    void refresh();
  }, [open, refresh]);
  useEffect(() => {
    if (window.localStorage.getItem("edumart-offline")) void saveApp();
    let settled: number | undefined;
    const back = () => {
      if (window.location.pathname === "/offline") return void refresh();
      // Shown in place of another page, it gives way to that page once there is a connection. A
      // weak signal comes and goes, so it waits a moment, and never pulls the page from under a
      // student who has just opened a set.
      window.clearTimeout(settled);
      settled = window.setTimeout(() => navigator.onLine && !leaving.current && window.location.reload(), 1500);
    };
    const lost = () => {
      window.clearTimeout(settled);
      setServer({ status: "offline" });
    };
    window.addEventListener("online", back);
    window.addEventListener("offline", lost);
    return () => {
      window.clearTimeout(settled);
      window.removeEventListener("online", back);
      window.removeEventListener("offline", lost);
    };
  }, [refresh]);

  // Downloading needs a connection, so its sheet is fetched only once the server has answered. A
  // fetch that failed is tried again when a set is chosen.
  const online = server.status === "ready";
  useEffect(() => {
    if (!online || DownloadSheet) return;
    import("./download-sheet").then(
      (m) => setDownloadSheet(() => m.DownloadSheet),
      () => {
        if (!sheet) return;
        setSheet(null);
        setError("The download could not be opened. Check your connection and try again.");
      },
    );
  }, [online, DownloadSheet, sheet]);

  if (userId === undefined || (userId && sets === null)) return <Shell><Loading /></Shell>;
  if (userId === null) {
    return (
      <Shell>
        <Heading />
        <div className="card mt-4 flex flex-col items-start gap-3">
          <p className="text-sm text-muted">Sign in to see the sets on this phone.</p>
          <Link href="/sign-in?next=%2Foffline" className="btn-primary">Sign in</Link>
        </div>
      </Shell>
    );
  }

  // Shown in place of a page that could not be reached, the address is still that page's, so a
  // full load is what brings the set up under its own.
  const standIn = pathname !== "/offline";
  const openSet = (id: string) => {
    if (!standIn) return window.history.pushState(null, "", `/offline?set=${id}`);
    leaving.current = true;
    window.location.assign(`/offline?set=${id}`);
  };

  if (open && !standIn) {
    return <OfflinePlayer key={open} id={open} userId={userId} onExit={() => window.history.pushState(null, "", "/offline")} />;
  }

  const here = (sets ?? []).filter((s) => s.sealed);
  const unsent = (sets ?? []).reduce((n, s) => n + waiting(s), 0);
  const anythingUnsent = (sets ?? []).some(hasUnsent);
  const offline = server.status === "offline" || standIn;

  async function again(download: DownloadInfo) {
    setFetching(download.id);
    setError(null);
    try {
      await getAgain(userId!, download.id);
    } catch (err) {
      setError(say(err));
    }
    await readPhone(userId!);
    setFetching(null);
  }

  const phone = (
    <section aria-labelledby="here-heading">
      <div className="flex items-baseline justify-between gap-3">
        <h2 id="here-heading" className="title-section">On this phone</h2>
        {here.length > 0 ? (
          <p className="text-xs text-muted">
            {here.length} {here.length === 1 ? "set" : "sets"} · {formatBytes(here.reduce((n, s) => n + s.info.byteSize, 0))}
          </p>
        ) : null}
      </div>
      {here.length === 0 ? (
        <p className="card mt-2.5 text-sm text-muted">Nothing saved yet. {offline ? "Download a set the next time you are online." : "Pick a set below."}</p>
      ) : (
        <ul className="mt-2.5 flex flex-col gap-2">
          {here.map((s) => (
            <li key={s.id} className="flex items-center rounded-row bg-white" data-testid="saved-set">
              <button type="button" className="flex min-h-15 min-w-0 flex-1 items-center gap-3 px-4 py-2 text-left" onClick={() => openSet(s.id)}>
                <span className="min-w-0 flex-1">
                  <span className="block text-15 font-semibold">{titleOf(s.info)}</span>
                  <span className="block text-xs text-muted">
                    {s.finished ? "Finished" : s.answers.length > 0 ? `${s.answers.length} of ${s.info.questionCount} answered` : questions(s.info.questionCount)} · {formatBytes(s.info.byteSize)} · {daysLeft(s.info.expiresAt, Date.now())}
                  </span>
                </span>
                {offline ? <Icon name="chevron" size={18} className="text-muted" /> : null}
              </button>
              {offline ? null : (
                <button type="button" aria-label={`Remove ${titleOf(s.info)}`} className="grid size-13 shrink-0 place-items-center text-ink-soft" onClick={() => setRemoving(s)}>
                  <Icon name="trash" />
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );

  if (offline) {
    return (
      <Shell>
        <div className="flex flex-col items-center gap-2 pt-9 pb-4 text-center" data-testid="no-connection">
          <span className="grid size-18 place-items-center rounded-full bg-notice-tint text-notice"><Icon name="offline" size={36} /></span>
          <h1 className="mt-1 title-page">You are offline</h1>
          <p className="max-w-sm text-15 text-ink-soft">
            {here.length > 0 ? "You can still practise the sets saved on this phone. Results will sync when you are back online." : "This page needs a connection."}
          </p>
          {unsent > 0 ? <p className="text-13 font-semibold text-notice" data-testid="waiting">{unsent} {unsent === 1 ? "result" : "results"} waiting to sync</p> : null}
        </div>
        {phone}
        <button type="button" className="btn-secondary mt-4 w-full" onClick={() => (standIn ? window.location.reload() : void refresh())}>Try again</button>
      </Shell>
    );
  }

  const list = server.status === "ready" ? server.list : null;
  const saved = new Set(here.map((s) => s.id));
  const elsewhere = (list?.data ?? []).filter((d) => !saved.has(d.id) && d.status === "in_progress");
  return (
    <Shell>
      <Heading />
      <div className="mt-3.5 flex flex-col gap-4">
        {anythingUnsent ? (
          <div className="flex items-center justify-between gap-3 rounded-[1.875rem] bg-notice-tint p-2 pl-4" role="status">
            <p className="text-sm font-semibold text-notice" data-testid="waiting">{unsent > 0 ? `${unsent} ${unsent === 1 ? "result" : "results"} waiting to sync` : "A finished set is waiting to sync"}</p>
            <button type="button" className="btn-secondary btn-sm shrink-0 border-white!" disabled={syncing} onClick={() => void send(userId)}>{syncing ? "Sending…" : "Sync now"}</button>
          </div>
        ) : null}
        {error ? <p role="alert" className="alert-error">{error}</p> : null}
        {list && !list.allowed && here.length === 0 ? (
          <Locked />
        ) : (
          <>
            {phone}
            {elsewhere.length > 0 ? (
              <section aria-labelledby="again-heading">
                <h2 id="again-heading" className="title-section">Get again for free</h2>
                <p className="mt-0.5 text-xs text-muted">You have these already, but they are not on this phone.</p>
                <ul className="mt-2.5 flex flex-col gap-2">
                  {elsewhere.map((d) => (
                    <Row key={d.id} title={titleOf(d)} detail={`${questions(d.questionCount)} · ${daysLeft(d.expiresAt, Date.now())}`} action={fetching === d.id ? "Getting…" : `Get ${formatBytes(d.byteSize)}`} disabled={fetching !== null} onClick={() => void again(d)} />
                  ))}
                </ul>
              </section>
            ) : null}
            {server.status === "loading" ? <Loading /> : null}
            {server.status === "error" ? (
              <div role="alert" className="card flex flex-col items-start gap-3">
                <p className="text-sm font-semibold">{server.message}</p>
                <button type="button" className="btn-secondary btn-sm" onClick={() => void refresh()}>Try again</button>
              </div>
            ) : null}
            {list?.allowed ? (
              <section aria-labelledby="available-heading">
                <h2 id="available-heading" className="title-section">Available to download</h2>
                {list.options.length === 0 ? <p className="card mt-2.5 text-sm text-muted">There is nothing to download for your subjects yet.</p> : null}
                <ul className="mt-2.5 flex flex-col gap-2">
                  {list.options.map((o) => (
                    <Row key={`${o.examCode}/${o.subjectSlug}/${o.year ?? ""}`} title={titleOf(o)} detail={questions(o.questionCount)} action={`Get ${formatBytes(o.estimatedBytes)}`} onClick={() => setSheet(o)} />
                  ))}
                </ul>
                <p className="mt-3 text-xs text-muted">Offline sets are for practice, not mock exams. They count towards your free questions, then cost points, like any set. They are removed after {list.lifetimeDays} days.</p>
              </section>
            ) : null}
            {list && !list.allowed ? <Locked /> : null}
          </>
        )}
      </div>
      {sheet && list && DownloadSheet ? (
        <DownloadSheet
          option={sheet}
          maxQuestions={list.maxQuestions}
          lifetimeDays={list.lifetimeDays}
          userId={userId}
          onClose={() => setSheet(null)}
          onDone={() => {
            setSheet(null);
            void session.reload();
            void refresh();
          }}
        />
      ) : null}
      {removing ? (
        <ConfirmDialog
          title={`Remove ${titleOf(removing.info)}?`}
          confirmLabel="Remove"
          onCancel={() => setRemoving(null)}
          onConfirm={async () => {
            await dropContent(removing.id).catch((err: unknown) => setError(say(err)));
            setRemoving(null);
            await readPhone(userId);
            if (hasUnsent(removing)) void send(userId);
          }}
        >
          {removing.finished ? "Your result stays in your account." : `Your answers so far are kept. You can get it again for free for ${daysLeft(removing.info.expiresAt, Date.now()).replace(" left", "")}.`}
        </ConfirmDialog>
      ) : null}
    </Shell>
  );
}

function Shell({ children }: { children: ReactNode }) {
  return (
    <>
      <div className="lg:pl-63">
        <main id="main" className="mx-auto w-full max-w-3xl px-5 pt-4 pb-28 lg:px-8 lg:pt-8 lg:pb-10">{children}</main>
      </div>
      <BottomNav />
    </>
  );
}

function Heading() {
  return (
    <>
      <h1 className="title-page">Offline practice</h1>
      <p className="mt-1.5 text-sm text-ink-soft">Download on Wi-Fi, practise anywhere. Results sync when you are back online.</p>
    </>
  );
}

function Loading() {
  return (
    <p className="flex items-center gap-3 py-6 text-muted" role="status">
      <span aria-hidden className="spinner" />
      Loading…
    </p>
  );
}

function Row({ title, detail, action, disabled, onClick }: { title: string; detail: string; action: string; disabled?: boolean; onClick: () => void }) {
  return (
    <li className="flex min-h-15 items-center gap-3 rounded-row bg-white py-2 pr-4 pl-4" data-testid="download-option">
      <span className="min-w-0 flex-1">
        <span className="block text-15 font-semibold">{title}</span>
        <span className="block text-xs text-muted">{detail}</span>
      </span>
      <button type="button" className="min-h-12 shrink-0 rounded-full bg-lavender-tint px-4.5 text-sm font-semibold text-violet-deep disabled:opacity-55" disabled={disabled} onClick={onClick}>
        {action}
        <span className="sr-only">: {title}</span>
      </button>
    </li>
  );
}

function Locked() {
  return (
    <div className="flex flex-col gap-2" data-testid="offline-locked">
      <div className="mb-1.5 flex flex-col items-center gap-2 rounded-hero bg-white px-5 py-6 text-center">
        <span className="grid size-14 place-items-center rounded-full bg-notice-tint text-notice"><Icon name="lock" size={24} /></span>
        <h2 className="mt-1 title-section">Offline practice opens with your first top-up</h2>
        <p className="text-sm text-ink-soft">Top up once, from ₦200, to download a subject or a year and practise without data.</p>
      </div>
      <Link href="/wallet" className="btn-primary">Top up</Link>
      <Link href="/practice" className="btn-secondary">Keep practising online</Link>
    </div>
  );
}
