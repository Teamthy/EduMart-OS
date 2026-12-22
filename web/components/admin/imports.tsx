"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, unwrap } from "@/lib/api/client";
import { formatDateTime, IMPORT_STATUS_NAMES } from "@/lib/admin/format";
import { checkImportFile, formatBytes, MAX_IMPORT_BYTES, utf8Bytes } from "@/lib/admin/import-file";
import type { ImportBatch } from "@/lib/admin/types";
import { api } from "@/lib/session";
import { ErrorNote, errorMessage, Loading, PageTitle, TableBox, TD, TH } from "./ui";

type List = { status: "loading" | "ready" | "error"; items: ImportBatch[]; nextCursor?: string; message?: string; loadingMore?: boolean };

const COLUMNS: [string, string, string][] = [
  ["subject", "yes", "The subject's short name, as in the app's address bar: mathematics, english-language, yoruba, arabic."],
  ["topic", "yes", "The topic's short name within that subject: algebraic-processes, comprehension, tone."],
  ["exam", "no", "utme or wassce if the question belongs to one exam only. Empty suits every exam the subject is in."],
  ["year", "no", "The year of the paper, for a past question: 1970 to 2100."],
  ["stem", "yes", "The question itself."],
  ["option_a, option_b", "yes", "The first two choices."],
  ["option_c, option_d, option_e", "no", "More choices, with no gap: no option_d without option_c."],
  ["answer", "yes", "The letter of the correct choice, A to E. It must point at a choice that is filled in."],
  ["explanation", "yes", "Why the answer is right. Students see it after they answer."],
  ["difficulty", "no", "1 easy, 2 medium, 3 hard. Empty means 2."],
  ["source", "yes", "Where the question comes from: “JAMB UTME 2019”, “Written by …”."],
  ["licence", "yes", "The right we have to use it: “Original work”, “Used with permission of …”."],
  ["lang", "no", "The language as a code: en, yo, ig, ha, ar, fr. Empty means the subject's own."],
  ["dir", "no", "ltr or rtl. Empty means the subject's own (Arabic is rtl)."],
  ["passage_title", "no", "The title of a reading passage. Needs passage."],
  ["passage", "no", "The text the question is about. Rows with the same passage in a subject share one passage."],
];

function Guide() {
  return (
    <details className="card mt-3" data-testid="import-guide">
      <summary className="min-h-6 cursor-pointer font-semibold">How to prepare the file</summary>
      <div className="mt-3 grid gap-3 text-sm">
        <ul className="list-disc space-y-1 ps-5">
          <li>
            At most <strong>2000 questions</strong> and <strong>2 MB</strong> in a file. Split larger files.
          </li>
          <li>
            Save as <strong>UTF-8</strong> (in Excel: Save as → CSV UTF-8), so tone marks and Arabic text are never damaged. A file in another encoding is refused.
          </li>
          <li>Multiple choice questions only, with two to five options. No images yet.</li>
          <li>
            Formulas are LaTeX between dollar signs: <code dir="ltr">$x^2$</code> in a sentence, <code dir="ltr">{"$$\\frac{a}{b}$$"}</code> on a line of its own.
          </li>
          <li>The first row names the columns, in any order. A column the importer does not know is refused by name.</li>
          <li>Text is stored exactly as typed; only spaces at the two ends of a cell are removed. A cell may hold several lines.</li>
          <li>
            A row is marked a <strong>duplicate</strong> when its text matches a question already in the subject (60% similar or more), or an earlier row of the file. Duplicates are left out unless you choose to include them.
          </li>
          <li>Nothing reaches students from a file: an import creates drafts, and every draft goes through review.</li>
        </ul>
        <div className="relative overflow-x-auto" role="region" aria-label="Columns" tabIndex={0}>
          <table className="w-full min-w-[32rem] border-collapse">
            <thead>
              <tr>
                <th scope="col" className={TH}>Column</th>
                <th scope="col" className={TH}>Required</th>
                <th scope="col" className={TH}>What goes in it</th>
              </tr>
            </thead>
            <tbody>
              {COLUMNS.map(([name, required, what]) => (
                <tr key={name}>
                  <th scope="row" className={`${TD} text-start font-mono text-13 font-medium`}>{name}</th>
                  <td className={TD}>{required}</td>
                  <td className={TD}>{what}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p>
          A JSON file is an array of the same fields, except that the choices are a list (<code dir="ltr">{'"options": [{ "label": "A", "body": "…" }]'}</code>) and the passage fields are{" "}
          <code>passageTitle</code> and <code>passage</code>.
        </p>
      </div>
    </details>
  );
}

function NewImport() {
  const router = useRouter();
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [problem, setProblem] = useState<{ text: string; list: string[] } | null>(null);
  const [busy, setBusy] = useState(false);

  function choose(chosen: File | null) {
    setProblem(null);
    setFile(null);
    if (!chosen) return;
    const check = checkImportFile(chosen);
    if (!check.ok) {
      setProblem({ text: check.message, list: [] });
      if (input.current) input.current.value = "";
      return;
    }
    setFile(chosen);
  }

  async function upload(event: FormEvent) {
    event.preventDefault();
    if (!file || busy) return;
    const check = checkImportFile(file);
    if (!check.ok) {
      setProblem({ text: check.message, list: [] });
      return;
    }
    setBusy(true);
    setProblem(null);
    try {
      const content = await file.text();
      if (utf8Bytes(content) > MAX_IMPORT_BYTES) {
        setProblem({ text: "That file is larger than 2 MB once read. Split it into smaller files.", list: [] });
        setBusy(false);
        return;
      }
      if (!content.trim()) {
        setProblem({ text: "That file is empty.", list: [] });
        setBusy(false);
        return;
      }
      const batch = await unwrap(api.POST("/v1/admin/imports", { body: { filename: file.name.slice(0, 200), format: check.format, content } }));
      router.push(`/admin/imports/${batch.id}`);
    } catch (err) {
      // A file the API cannot read at all comes back with the reason against `content`.
      setProblem({ text: errorMessage(err), list: err instanceof ApiError ? err.problems.map((p) => p.message) : [] });
      setBusy(false);
    }
  }

  return (
    <section className="card mt-5" aria-labelledby="new-import-heading">
      <h2 id="new-import-heading" className="title-section">
        New import
      </h2>
      <p className="mt-1 max-w-2xl text-sm text-muted">
        Choose a .csv or .json file of questions. It is checked first and nothing is added until you have seen the result.{" "}
        <a href="/import/questions-template.csv" download className="font-semibold text-violet underline">
          Download the template
        </a>
        .
      </p>
      <form className="mt-3 flex flex-wrap items-end gap-3" onSubmit={(e) => void upload(e)} noValidate>
        <div className="min-w-0 flex-1 basis-64">
          <label htmlFor="import-file" className="label">
            Questions file
          </label>
          <input
            ref={input}
            id="import-file"
            type="file"
            accept=".csv,.json,text/csv,application/json"
            className="field py-2.5 file:mr-3 file:rounded-full file:border-0 file:bg-track file:px-3 file:py-1.5 file:text-13 file:font-semibold"
            onChange={(e) => choose(e.target.files?.[0] ?? null)}
            aria-describedby={problem ? "import-problem" : file ? "import-chosen" : undefined}
            aria-invalid={problem ? true : undefined}
          />
        </div>
        <button type="submit" className="btn-primary" disabled={!file || busy}>
          {busy ? "Checking…" : "Check this file"}
        </button>
      </form>
      {file && !problem ? (
        <p id="import-chosen" className="mt-2 text-13 text-muted">
          {file.name} · {formatBytes(file.size)}
        </p>
      ) : null}
      {problem ? (
        <div id="import-problem" role="alert" className="alert-error mt-3" data-testid="import-problem">
          <p>{problem.text}</p>
          {problem.list.length ? (
            <ul className="mt-1 list-disc ps-5 font-medium">
              {problem.list.map((m) => (
                <li key={m} className="break-words">
                  {m}
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      ) : null}
      <Guide />
    </section>
  );
}

/** Upload a file of questions, and the batches uploaded so far. */
export function Imports() {
  const [list, setList] = useState<List>({ status: "loading", items: [] });

  const load = useCallback(async (cursor?: string) => {
    if (cursor) setList((l) => ({ ...l, loadingMore: true }));
    try {
      const page = await unwrap(api.GET("/v1/admin/imports", { params: { query: cursor ? { cursor } : {} } }));
      setList((l) => ({ status: "ready", items: cursor ? [...l.items, ...page.data] : page.data, nextCursor: page.nextCursor }));
    } catch (err) {
      setList((l) => (cursor ? { ...l, loadingMore: false, message: errorMessage(err) } : { status: "error", items: [], message: errorMessage(err) }));
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  return (
    <>
      <PageTitle title="Imports">Add many questions at once from a spreadsheet. Imported questions arrive as drafts.</PageTitle>
      <NewImport />

      <section className="mt-8" aria-labelledby="batches-heading">
        <h2 id="batches-heading" className="title-section">
          Files uploaded so far
        </h2>
        {list.status === "loading" ? <Loading /> : null}
        {list.status === "error" ? <ErrorNote message={list.message ?? "Something went wrong."} onRetry={() => void load()} /> : null}
        {list.status === "ready" && list.items.length === 0 ? <p className="card mt-2.5 text-sm text-muted">No file has been uploaded yet.</p> : null}
        {list.status === "ready" && list.items.length > 0 ? (
          <>
            <TableBox label="Import batches">
              <table className="w-full min-w-[40rem] border-collapse" data-testid="batches">
                <thead>
                  <tr>
                    <th scope="col" className={TH}>File</th>
                    <th scope="col" className={TH}>Status</th>
                    <th scope="col" className={`${TH} text-end`}>Rows</th>
                    <th scope="col" className={`${TH} text-end`}>Errors</th>
                    <th scope="col" className={`${TH} text-end`}>Imported</th>
                    <th scope="col" className={TH}>Uploaded by</th>
                    <th scope="col" className={TH}>When</th>
                  </tr>
                </thead>
                <tbody>
                  {list.items.map((b) => (
                    <tr key={b.id}>
                      <th scope="row" className={`${TD} max-w-[18rem] text-start font-medium`}>
                        <Link href={`/admin/imports/${b.id}`} className="break-all text-ink underline">
                          {b.filename}
                        </Link>
                      </th>
                      <td className={`${TD} whitespace-nowrap`}>{IMPORT_STATUS_NAMES[b.status]}</td>
                      <td className={`${TD} text-end tabular-nums`}>{b.counts.total}</td>
                      <td className={`${TD} text-end tabular-nums`}>{b.counts.error}</td>
                      <td className={`${TD} text-end tabular-nums`}>{b.importedRows}</td>
                      <td className={`${TD} whitespace-nowrap`}>{b.createdBy?.firstName ?? "—"}</td>
                      <td className={`${TD} whitespace-nowrap text-muted`}>{formatDateTime(b.createdAt)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableBox>
            {list.message ? <ErrorNote message={list.message} /> : null}
            {list.nextCursor ? (
              <button type="button" className="btn-secondary mt-3 w-full sm:w-auto" disabled={list.loadingMore} onClick={() => void load(list.nextCursor)}>
                {list.loadingMore ? "Loading…" : "Load more"}
              </button>
            ) : null}
          </>
        ) : null}
      </section>
    </>
  );
}
