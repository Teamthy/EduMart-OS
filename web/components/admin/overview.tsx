"use client";

import Link from "next/link";
import { unwrap } from "@/lib/api/client";
import { coveragePercent, sortCoverage } from "@/lib/admin/format";
import { canReview } from "@/lib/admin/roles";
import { api } from "@/lib/session";
import { useStaff } from "./admin-shell";
import { ErrorNote, Loading, PageTitle, TableBox, TD, TH, useLoad } from "./ui";

function Count({ label, value, href, tone }: { label: string; value: number; href: string; tone: string }) {
  return (
    <li>
      <Link href={href} className={`flex h-full flex-col gap-1 rounded-row p-4 text-ink no-underline ${tone}`}>
        <span className="font-display text-3xl leading-none font-bold">{value.toLocaleString("en-NG")}</span>
        <span className="text-13 font-semibold">{label}</span>
      </Link>
    </li>
  );
}

export function Overview() {
  const { roles } = useStaff();
  const { state, reload } = useLoad("overview", () => unwrap(api.GET("/v1/admin/overview")));

  return (
    <>
      <PageTitle title="Overview">The question bank at a glance, and where it is thinnest.</PageTitle>
      {state.status === "loading" ? <Loading /> : null}
      {state.status === "error" ? <ErrorNote message={state.message} onRetry={() => void reload()} /> : null}
      {state.status === "ready" ? (
        <>
          <ul className="mt-5 grid grid-cols-2 gap-2.5 lg:grid-cols-4" data-testid="counts">
            <Count label="Drafts" value={state.data.questions.draft} href="/admin/questions?status=draft" tone="bg-white" />
            <Count label="Waiting for review" value={state.data.questions.inReview} href="/admin/questions?status=in_review" tone="bg-orange" />
            <Count label="Published" value={state.data.questions.published} href="/admin/questions?status=published" tone="bg-mint" />
            <Count label="Retired" value={state.data.questions.retired} href="/admin/questions?status=retired" tone="bg-white" />
          </ul>

          {canReview(roles) ? (
            <p className="card mt-2.5 flex flex-wrap items-center justify-between gap-3" data-testid="reviewable">
              <span>
                <span className="font-display text-17 font-bold">{state.data.reviewableByMe.toLocaleString("en-NG")}</span>{" "}
                {state.data.reviewableByMe === 1 ? "question is" : "questions are"} waiting that you can publish.
              </span>
              <Link href="/admin/review" className="btn-primary btn-sm">
                Open the review queue
              </Link>
            </p>
          ) : null}
          {canReview(roles) && state.data.openReports > 0 ? (
            <p className="card mt-2.5 flex flex-wrap items-center justify-between gap-3" data-testid="open-reports">
              <span>
                <span className="font-display text-17 font-bold">{state.data.openReports.toLocaleString("en-NG")}</span>{" "}
                {state.data.openReports === 1 ? "report from a student is" : "reports from students are"} waiting for an answer.
              </span>
              <Link href="/admin/reports" className="btn-secondary btn-sm">
                Open reports
              </Link>
            </p>
          ) : null}

          {state.data.payments && state.data.payments.needsReview > 0 ? (
            <p className="card mt-2.5 flex flex-wrap items-center justify-between gap-3" data-testid="payments-to-check">
              <span className="font-display text-17 font-bold">Payments to check: {state.data.payments.needsReview.toLocaleString("en-NG")}</span>
              <Link href="/admin/payments?needsReview=true" className="btn-secondary btn-sm">
                Open payments
              </Link>
            </p>
          ) : null}

          <section className="mt-8" aria-labelledby="coverage-heading">
            <h2 id="coverage-heading" className="title-section">
              How full each subject is
            </h2>
            <p className="mt-1 max-w-2xl text-sm text-muted">
              Published questions against the number one paper of the exam needs. A subject with fewer gives students a shortened mock. Biggest gap first.
            </p>
            <TableBox label="Coverage by subject">
              <table className="w-full min-w-[36rem] border-collapse" data-testid="coverage">
                <thead>
                  <tr>
                    <th scope="col" className={TH}>Exam</th>
                    <th scope="col" className={TH}>Subject</th>
                    <th scope="col" className={`${TH} text-end`}>Published</th>
                    <th scope="col" className={`${TH} text-end`}>Needed</th>
                    <th scope="col" className={`${TH} w-2/5`}>Coverage</th>
                  </tr>
                </thead>
                <tbody>
                  {sortCoverage(state.data.coverage).map((c) => {
                    const pct = coveragePercent(c.publishedQuestions, c.formatQuestionCount);
                    return (
                      <tr key={`${c.examCode}/${c.subjectSlug}`}>
                        <td className={`${TD} uppercase`}>{c.examCode}</td>
                        <th scope="row" className={`${TD} text-start font-semibold`}>
                          <Link href={`/admin/questions?subject=${c.subjectSlug}&exam=${c.examCode}`} className="text-ink underline">
                            {c.subjectName}
                          </Link>
                        </th>
                        <td className={`${TD} text-end tabular-nums`}>{c.publishedQuestions}</td>
                        <td className={`${TD} text-end tabular-nums`}>{c.formatQuestionCount || "—"}</td>
                        <td className={TD}>
                          {c.formatQuestionCount > 0 ? (
                            <span className="flex items-center gap-2">
                              <span aria-hidden className="h-2 min-w-16 flex-1 overflow-hidden rounded-full bg-track">
                                <span className={`block h-full rounded-full ${c.shortened ? "bg-violet" : "bg-correct"}`} style={{ width: `${pct}%` }} />
                              </span>
                              <span className="w-10 text-end text-xs font-semibold tabular-nums">{pct}%</span>
                              {c.shortened ? <span className="badge">Shortened mocks</span> : null}
                            </span>
                          ) : (
                            <span className="text-xs text-muted">No exam format set</span>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </TableBox>
          </section>
        </>
      ) : null}
    </>
  );
}
