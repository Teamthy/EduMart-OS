"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from "react";
import { ApiError, unwrap } from "@/lib/api/client";
import { formatDateTime } from "@/lib/admin/format";
import {
  checkForm,
  emptyForm,
  filledOptions,
  firstErrorField,
  formFromQuestion,
  formToInput,
  hasErrors,
  OPTION_LABELS,
  placeProblems,
  sameForm,
  type FieldErrors,
  type FormField,
  type QuestionForm,
} from "@/lib/admin/question-form";
import { ACTION_TARGET, canWrite, questionActions, type QuestionAction } from "@/lib/admin/roles";
import type { AdminQuestion, QuestionDuplicate } from "@/lib/admin/types";
import { api } from "@/lib/session";
import { useStaff } from "./admin-shell";
import { ConfirmDialog, NoteDialog } from "./dialogs";
import { DuplicateList, DuplicatesPanel } from "./duplicates";
import { QuestionPreview } from "./question-preview";
import { ErrorNote, errorMessage, Loading, StatusPill, type Loadable } from "./ui";
import { useCatalogue, useTopics } from "./use-admin-catalogue";
import { useUnsavedWarning } from "./use-unsaved-warning";

type Banner = { kind: "ok" | "error"; text: string; list?: string[] };
type Transition = Exclude<QuestionAction, "save">;

const TRANSITION_LABEL: Record<Transition, string> = {
  submit: "Submit for review",
  publish: "Publish",
  sendBack: "Send back",
  retire: "Retire",
  toDraft: "Return to draft",
};
const TRANSITION_DONE: Record<Transition, string> = {
  submit: "Sent for review.",
  publish: "Published. Students can now be given this question.",
  sendBack: "Sent back to the writer as a draft.",
  retire: "Retired. Students will no longer be given this question.",
  toDraft: "Returned to draft.",
};

/** The element to focus for a field: its own input, or the first option's box. */
function focusField(field: FormField) {
  const el = document.getElementById(field === "options" ? "f-option-A" : `f-${field}`);
  el?.focus();
  el?.scrollIntoView({ block: "center" });
}

function Field({
  name,
  label,
  hint,
  errors,
  children,
  className,
}: {
  name: FormField;
  label: string;
  hint?: string;
  errors: FieldErrors;
  children: (props: { id: string; "aria-describedby"?: string; "aria-invalid"?: true }) => ReactNode;
  className?: string;
}) {
  const messages = errors[name] ?? [];
  const id = `f-${name}`;
  const describedBy = [hint ? `${id}-hint` : "", messages.length ? `${id}-error` : ""].filter(Boolean).join(" ") || undefined;
  return (
    <div className={className}>
      <label htmlFor={id} className="label">
        {label}
      </label>
      {children({ id, "aria-describedby": describedBy, "aria-invalid": messages.length ? true : undefined })}
      {hint ? (
        <p id={`${id}-hint`} className="mt-1 text-xs text-muted">
          {hint}
        </p>
      ) : null}
      <FieldMessages id={`${id}-error`} messages={messages} />
    </div>
  );
}

function FieldMessages({ id, messages }: { id: string; messages: string[] }) {
  if (messages.length === 0) return null;
  return (
    <p id={id} className="mt-1 text-13 font-semibold text-wrong" data-testid="field-error">
      {messages.join(" ")}
    </p>
  );
}

/**
 * Writes or changes one question, with the student's view of it drawn alongside as it is
 * typed. Which buttons appear follows the person's roles; whether an action is allowed, and
 * whether the question is complete, is answered by the API and shown as it says.
 */
export function QuestionEditor({ id }: { id?: string }) {
  const { profile, roles } = useStaff();
  const router = useRouter();
  const catalogue = useCatalogue();

  const [load, setLoad] = useState<{ status: "loading" | "ready" | "error"; message?: string }>({ status: id ? "loading" : "ready" });
  const [question, setQuestion] = useState<AdminQuestion>();
  const [form, setForm] = useState<QuestionForm>(emptyForm);
  const [saved, setSaved] = useState<QuestionForm>(emptyForm);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [banner, setBanner] = useState<Banner | null>(null);
  const [busy, setBusy] = useState(false);
  const [dialog, setDialog] = useState<"sendBack" | "retire" | "duplicates" | null>(null);
  const [dialogError, setDialogError] = useState<string | null>(null);
  const [duplicates, setDuplicates] = useState<Loadable<QuestionDuplicate[]>>({ status: "loading" });
  const focusNext = useRef<FormField | null>(null);

  const adopt = useCallback((q: AdminQuestion) => {
    const next = formFromQuestion(q);
    setQuestion(q);
    setForm(next);
    setSaved(next);
    setErrors({});
  }, []);

  const fetchDuplicates = useCallback(async (questionId: string): Promise<QuestionDuplicate[] | undefined> => {
    setDuplicates({ status: "loading" });
    try {
      const found = (await unwrap(api.GET("/v1/admin/questions/{questionId}/duplicates", { params: { path: { questionId } } }))).data;
      setDuplicates({ status: "ready", data: found });
      return found;
    } catch (err) {
      setDuplicates({ status: "error", message: errorMessage(err) });
      return undefined;
    }
  }, []);

  useEffect(() => {
    if (!id) return;
    let cancelled = false;
    setLoad({ status: "loading" });
    unwrap(api.GET("/v1/admin/questions/{questionId}", { params: { path: { questionId: id } } })).then(
      (q) => {
        if (cancelled) return;
        adopt(q);
        setLoad({ status: "ready" });
        void fetchDuplicates(q.id);
      },
      (err: unknown) => !cancelled && setLoad({ status: "error", message: errorMessage(err) }),
    );
    return () => {
      cancelled = true;
    };
  }, [id, adopt, fetchDuplicates]);

  // Focus moves to the first field with a problem once its message is on the page.
  useEffect(() => {
    if (focusNext.current) {
      focusField(focusNext.current);
      focusNext.current = null;
    }
  }, [errors]);

  const dirty = !sameForm(form, saved);
  useUnsavedWarning(dirty && !busy);

  const subjects = catalogue.status === "ready" ? catalogue.data.subjects : [];
  const subject = subjects.find((s) => s.slug === form.subjectSlug);
  const topics = useTopics(subject, form.examCode);
  const exams = catalogue.status === "ready" ? catalogue.data.exams.filter((e) => !subject || subject.exams.includes(e.code) || e.code === form.examCode) : [];

  const isAuthor = question?.createdBy?.id === profile.id;
  const actions: QuestionAction[] = question ? questionActions(question.status, roles, isAuthor) : canWrite(roles) ? ["save", "submit"] : [];
  const canSave = actions.includes("save");
  const previewOptions = useMemo(() => filledOptions(form), [form]);

  function set<K extends keyof QuestionForm>(key: K, value: QuestionForm[K]) {
    setForm((f) => ({ ...f, [key]: value }));
  }

  function showProblems(err: unknown) {
    if (err instanceof ApiError && err.problems.length > 0) {
      const placed = placeProblems(err.problems);
      focusNext.current = firstErrorField(placed.fields) ?? null;
      setErrors(placed.fields);
      setBanner({ kind: "error", text: err.message, list: placed.other });
    } else {
      setBanner({ kind: "error", text: errorMessage(err) });
    }
  }

  /** Saves the form. Returns the stored question, or undefined when it could not be saved. */
  async function save(): Promise<AdminQuestion | undefined> {
    const local = checkForm(form);
    if (hasErrors(local)) {
      focusNext.current = firstErrorField(local) ?? null;
      setErrors(local);
      setBanner({ kind: "error", text: "Some details need attention before this can be saved." });
      return undefined;
    }
    try {
      const body = formToInput(form);
      const q = question
        ? await unwrap(api.PUT("/v1/admin/questions/{questionId}", { params: { path: { questionId: question.id } }, body }))
        : await unwrap(api.POST("/v1/admin/questions", { body }));
      adopt(q);
      return q;
    } catch (err) {
      showProblems(err);
      return undefined;
    }
  }

  async function onSave(event?: FormEvent) {
    event?.preventDefault();
    if (busy || !canSave) return;
    setBusy(true);
    setBanner(null);
    const created = !question;
    const q = await save();
    if (q) {
      setBanner({ kind: "ok", text: "Saved." });
      void fetchDuplicates(q.id);
      if (created) router.replace(`/admin/questions/${q.id}`);
    }
    setBusy(false);
  }

  /** Moves the question on, saving unsaved changes first. */
  async function transition(action: Transition, note?: string, skipDuplicateCheck = false) {
    if (busy) return;
    setBusy(true);
    setBanner(null);
    setDialogError(null);
    const created = !question;
    let current = question;
    if (!current || dirty) {
      current = await save();
      if (!current) {
        setDialog(null);
        setBusy(false);
        return;
      }
      if (created) window.history.replaceState(null, "", `/admin/questions/${current.id}`);
    }
    if (action === "submit" && !skipDuplicateCheck) {
      const found = await fetchDuplicates(current.id);
      if (found && found.length > 0) {
        setDialog("duplicates");
        setBusy(false);
        return;
      }
    }
    try {
      const q = await unwrap(
        api.POST("/v1/admin/questions/{questionId}/transition", {
          params: { path: { questionId: current.id } },
          body: { to: ACTION_TARGET[action], ...(note ? { note } : {}) },
        }),
      );
      adopt(q);
      setDialog(null);
      setBanner({ kind: "ok", text: TRANSITION_DONE[action] });
    } catch (err) {
      const noteProblem = err instanceof ApiError ? err.fields.note : undefined;
      if (dialog === "sendBack" && noteProblem) {
        setDialogError(noteProblem);
      } else {
        setDialog(null);
        showProblems(err);
      }
    }
    setBusy(false);
  }

  function onAction(action: Transition) {
    if (action === "sendBack" || action === "retire") {
      setDialogError(null);
      setDialog(action);
    } else {
      void transition(action);
    }
  }

  if (load.status === "loading") return <Loading />;
  if (load.status === "error") {
    return (
      <>
        <ErrorNote message={load.message ?? "Something went wrong."} />
        <p className="mt-4">
          <Link href="/admin/questions" className="font-semibold text-violet underline">
            Back to questions
          </Link>
        </p>
      </>
    );
  }

  const textProps = { lang: form.lang || undefined, dir: form.dir };
  // Source text is easiest to check in a fixed-width face, but one breaks the joining of
  // Arabic letters, so right-to-left text keeps the reading face.
  const textFace = form.dir === "rtl" ? "text-base" : "font-mono text-sm";

  return (
    <>
      <p>
        <Link href="/admin/questions" className="inline-flex min-h-11 items-center text-sm font-semibold text-violet underline">
          ← Questions
        </Link>
      </p>
      <header className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h1 className="title-page">{question ? "Edit question" : "New question"}</h1>
        {question ? <StatusPill status={question.status} /> : null}
        {dirty ? (
          <span className="tag" data-testid="unsaved">
            Unsaved changes
          </span>
        ) : null}
      </header>
      {question ? (
        <p className="mt-1 text-13 text-muted" data-testid="question-meta">
          Written by {question.createdBy?.firstName ?? (question.isSample ? "the sample set" : "someone no longer here")}
          {question.reviewedBy ? ` · Published by ${question.reviewedBy.firstName}` : ""} · Last changed {formatDateTime(question.updatedAt)}
          {question.isSample ? " · Sample question" : ""}
        </p>
      ) : null}

      {question?.reviewNote ? (
        <section className="mt-4 rounded-row bg-notice-tint p-4 text-notice" data-testid="review-note" aria-labelledby="review-note-heading">
          <h2 id="review-note-heading" className="font-display text-15 font-bold">
            Sent back{question.reviewNote.byName ? ` by ${question.reviewNote.byName}` : ""} · {formatDateTime(question.reviewNote.at)}
          </h2>
          <p className="mt-1 text-sm font-medium whitespace-pre-wrap">{question.reviewNote.note}</p>
        </section>
      ) : null}

      {!question && !canSave ? <p className="alert-info mt-4">Only editors and admins can write new questions.</p> : null}
      {question && !canSave ? (
        <p className="alert-info mt-4" data-testid="read-only">
          {question.status === "retired"
            ? "A retired question cannot be changed. Return it to draft first."
            : question.status === "published"
              ? "A published question can be corrected by a reviewer or an admin."
              : "You can read this question but not change it."}
        </p>
      ) : null}

      <div aria-live="polite">
        {banner ? (
          <div role={banner.kind === "error" ? "alert" : "status"} className={`mt-4 ${banner.kind === "error" ? "alert-error" : "rounded-field bg-correct-tint p-3 text-sm font-semibold text-correct"}`} data-testid="banner">
            <p>{banner.text}</p>
            {banner.list?.length ? (
              <ul className="mt-1 list-disc ps-5 font-medium">
                {banner.list.map((m) => (
                  <li key={m}>{m}</li>
                ))}
              </ul>
            ) : null}
          </div>
        ) : null}
      </div>

      <div className="mt-5 grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,26rem)] xl:grid-cols-[minmax(0,1fr)_minmax(0,30rem)]">
        <form onSubmit={(e) => void onSave(e)} noValidate className="min-w-0" aria-label="Question details">
          <fieldset disabled={!canSave || busy} className="grid min-w-0 gap-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Field name="subjectSlug" label="Subject" errors={errors}>
                {(p) => (
                  <select
                    {...p}
                    className="field"
                    value={form.subjectSlug}
                    onChange={(e) => {
                      const next = subjects.find((s) => s.slug === e.target.value);
                      // A new subject brings its own language and direction, and its own topics.
                      setForm((f) => ({
                        ...f,
                        subjectSlug: e.target.value,
                        topicId: "",
                        examCode: next && f.examCode && !next.exams.includes(f.examCode) ? "" : f.examCode,
                        lang: next?.lang ?? f.lang,
                        dir: next?.dir ?? f.dir,
                      }));
                    }}
                  >
                    <option value="">{catalogue.status === "loading" ? "Loading…" : "Choose a subject"}</option>
                    {form.subjectSlug && !subject ? <option value={form.subjectSlug}>{question?.subjectName ?? form.subjectSlug}</option> : null}
                    {subjects.map((s) => (
                      <option key={s.slug} value={s.slug}>
                        {s.name}
                      </option>
                    ))}
                  </select>
                )}
              </Field>
              <Field name="topicId" label="Topic" errors={errors} hint={form.subjectSlug ? "Needed before review." : "Choose a subject first."}>
                {(p) => (
                  <select {...p} className="field" value={form.topicId} onChange={(e) => set("topicId", e.target.value)} disabled={!form.subjectSlug}>
                    <option value="">{topics.status === "loading" && form.subjectSlug ? "Loading…" : "No topic yet"}</option>
                    {form.topicId && (topics.status !== "ready" || !topics.data.some((t) => t.id === form.topicId)) ? (
                      <option value={form.topicId}>{question?.topicName ?? "Current topic"}</option>
                    ) : null}
                    {topics.status === "ready"
                      ? topics.data.map((t) => (
                          <option key={t.id} value={t.id}>
                            {t.name}
                          </option>
                        ))
                      : null}
                  </select>
                )}
              </Field>
            </div>
            {catalogue.status === "error" ? <p className="text-13 font-semibold text-wrong">{catalogue.message}</p> : null}
            {topics.status === "error" && form.subjectSlug ? <p className="text-13 font-semibold text-wrong">{topics.message}</p> : null}

            <div className="grid grid-cols-2 gap-4 sm:grid-cols-3">
              <Field name="examCode" label="Exam" errors={errors} className="col-span-2 sm:col-span-1">
                {(p) => (
                  <select {...p} className="field" value={form.examCode} onChange={(e) => set("examCode", e.target.value)}>
                    <option value="">Any exam</option>
                    {exams.map((e) => (
                      <option key={e.code} value={e.code}>
                        {e.name}
                      </option>
                    ))}
                  </select>
                )}
              </Field>
              <Field name="year" label="Year" errors={errors}>
                {(p) => <input {...p} className="field" inputMode="numeric" placeholder="e.g. 2019" value={form.year} onChange={(e) => set("year", e.target.value)} />}
              </Field>
              <Field name="difficulty" label="Difficulty" errors={errors}>
                {(p) => (
                  <select {...p} className="field" value={form.difficulty} onChange={(e) => set("difficulty", e.target.value)}>
                    <option value="1">1 · Easy</option>
                    <option value="2">2 · Medium</option>
                    <option value="3">3 · Hard</option>
                  </select>
                )}
              </Field>
              <Field name="lang" label="Language code" errors={errors}>
                {(p) => <input {...p} className="field" value={form.lang} onChange={(e) => set("lang", e.target.value)} autoCapitalize="none" spellCheck={false} />}
              </Field>
              <Field name="dir" label="Text direction" errors={errors}>
                {(p) => (
                  <select {...p} className="field" value={form.dir} onChange={(e) => set("dir", e.target.value === "rtl" ? "rtl" : "ltr")}>
                    <option value="ltr">Left to right</option>
                    <option value="rtl">Right to left</option>
                  </select>
                )}
              </Field>
            </div>

            {question?.passage ? (
              <p className="rounded-field bg-sky p-3 text-13" data-testid="passage-note">
                <span className="font-semibold">Reading passage:</span> {question.passage.title || "Untitled"}{" "}
                <span className="break-all text-ink-soft">({question.passage.id})</span>. Passages come from imports and cannot be changed here yet.
              </p>
            ) : null}

            <Field name="stem" label="Question" errors={errors} hint="Formulas go between dollar signs: $x^2$ in a sentence, $$\frac{a}{b}$$ on a line of its own. **Bold**, *italic*, lists and tables work too.">
              {(p) => <textarea {...p} {...textProps} className={`field py-3 ${textFace}`} rows={6} value={form.stem} onChange={(e) => set("stem", e.target.value)} />}
            </Field>

            <fieldset className="min-w-0" aria-describedby={errors.options?.length ? "f-options-error" : "f-options-hint"}>
              <legend className="label">Options</legend>
              <div className="grid gap-2">
                {OPTION_LABELS.map((label) => (
                  <div key={label} className="flex items-start gap-2">
                    <label htmlFor={`f-option-${label}`} className="grid min-h-[3.125rem] w-6 shrink-0 place-items-center font-display font-bold">
                      <span aria-hidden>{label}</span>
                      <span className="sr-only">Option {label}</span>
                    </label>
                    <textarea
                      id={`f-option-${label}`}
                      {...textProps}
                      className={`field min-w-0 flex-1 py-3 ${textFace}`}
                      rows={1}
                      value={form.options[label]}
                      onChange={(e) => setForm((f) => ({ ...f, options: { ...f.options, [label]: e.target.value } }))}
                      aria-invalid={errors.options?.length ? true : undefined}
                    />
                    <label className="flex min-h-[3.125rem] shrink-0 cursor-pointer items-center gap-1.5 text-13 font-semibold">
                      <input type="radio" name="correct" className="size-5" checked={form.correct === label} onChange={() => set("correct", label)} />
                      <span>
                        Correct<span className="sr-only"> answer is {label}</span>
                      </span>
                    </label>
                  </div>
                ))}
              </div>
              <p id="f-options-hint" className="mt-1 text-xs text-muted">
                Two to five options, filled in order, and one marked correct. An empty box is left out.
              </p>
              <FieldMessages id="f-options-error" messages={errors.options ?? []} />
            </fieldset>

            <Field name="explanation" label="Explanation" errors={errors} hint="Why the answer is right. Students see it after they answer. Needed before review.">
              {(p) => <textarea {...p} lang={form.lang === "ar" ? "en" : form.lang || undefined} dir="auto" className="field py-3 font-mono text-sm" rows={4} value={form.explanation} onChange={(e) => set("explanation", e.target.value)} />}
            </Field>

            <div className="grid gap-4 sm:grid-cols-2">
              <Field name="source" label="Source" errors={errors} hint="Where it comes from: “JAMB UTME 2019”, “Written by …”.">
                {(p) => <input {...p} className="field" value={form.source} onChange={(e) => set("source", e.target.value)} />}
              </Field>
              <Field name="licence" label="Licence" errors={errors} hint="The right we have to use it: “Original work”, “Used with permission of …”.">
                {(p) => <input {...p} className="field" value={form.licence} onChange={(e) => set("licence", e.target.value)} />}
              </Field>
            </div>
          </fieldset>

          {actions.length > 0 ? (
            <div className="mt-5 flex flex-wrap gap-2" data-testid="actions">
              {canSave ? (
                <button type="submit" className="btn-primary" disabled={busy || (!!question && !dirty)}>
                  {busy ? "Working…" : question ? "Save" : "Save draft"}
                </button>
              ) : null}
              {actions
                .filter((a): a is Transition => a !== "save")
                .map((a) => (
                  <button key={a} type="button" className="btn-secondary" disabled={busy} onClick={() => onAction(a)}>
                    {dirty && canSave ? `Save and ${TRANSITION_LABEL[a].toLowerCase()}` : TRANSITION_LABEL[a]}
                  </button>
                ))}
            </div>
          ) : null}
          {question?.status === "in_review" && isAuthor && !actions.includes("publish") && roles.includes("reviewer") ? (
            <p className="mt-2 text-13 text-muted">You wrote this question, so another reviewer has to publish it.</p>
          ) : null}
        </form>

        <aside className="flex min-w-0 flex-col gap-4 lg:sticky lg:top-6 lg:max-h-[calc(100dvh-3rem)] lg:self-start lg:overflow-y-auto" aria-label="Preview and history">
          <section className="rounded-hero border border-line bg-ground p-4" aria-labelledby="preview-heading">
            <h2 id="preview-heading" className="mb-3 text-xs font-bold tracking-[0.04em] text-muted uppercase">
              What the student sees
            </h2>
            <QuestionPreview stem={form.stem} options={previewOptions} explanation={form.explanation} lang={form.lang} dir={form.dir} passage={question?.passage} />
          </section>

          <DuplicatesPanel state={duplicates} saved={!!question} />

          {question ? (
            <section className="card" aria-labelledby="revisions-heading">
              <h2 id="revisions-heading" className="title-section">
                Earlier versions
              </h2>
              {question.revisions.length === 0 ? (
                <p className="mt-1 text-sm text-muted">This question has not been changed since it was written.</p>
              ) : (
                <ol className="mt-2 grid gap-1.5 text-sm" data-testid="revisions">
                  {question.revisions.map((r) => (
                    <li key={r.id} className="flex flex-wrap justify-between gap-x-3">
                      <span className="font-semibold">Changed by {r.changedByName ?? "someone no longer here"}</span>
                      <span className="text-muted">{formatDateTime(r.createdAt)}</span>
                    </li>
                  ))}
                </ol>
              )}
            </section>
          ) : null}
        </aside>
      </div>

      <NoteDialog open={dialog === "sendBack"} title="Send this question back?" busy={busy} error={dialogError} onCancel={() => setDialog(null)} onSubmit={(note) => void transition("sendBack", note)} />
      <ConfirmDialog open={dialog === "retire"} title="Retire this question?" confirmLabel="Retire" busy={busy} onCancel={() => setDialog(null)} onConfirm={() => void transition("retire")}>
        Students will no longer be given it. Results already recorded are kept. It can be returned to draft later.
      </ConfirmDialog>
      <ConfirmDialog
        open={dialog === "duplicates"}
        title="This may be a duplicate"
        confirmLabel="Submit anyway"
        busy={busy}
        onCancel={() => setDialog(null)}
        onConfirm={() => void transition("submit", undefined, true)}
      >
        <p>The bank already holds a question with the same or very similar text in this subject.</p>
        {duplicates.status === "ready" ? <DuplicateList items={duplicates.data} /> : null}
      </ConfirmDialog>
    </>
  );
}
