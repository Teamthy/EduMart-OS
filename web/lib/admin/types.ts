import type { components } from "@/lib/api/schema";

type S = components["schemas"];
export type StaffRole = S["StaffRole"];
export type QuestionStatus = S["QuestionStatus"];
export type OptionLabel = S["OptionLabel"];
export type AdminQuestion = S["AdminQuestion"];
export type AdminQuestionInput = S["AdminQuestionInput"];
export type AdminQuestionSummary = S["AdminQuestionSummary"];
export type QuestionDuplicate = S["QuestionDuplicate"];
export type QuestionTransitionOutcome = S["QuestionTransitionOutcome"];
export type ImportBatch = S["ImportBatch"];
export type ImportRow = S["ImportRow"];
export type StaffMember = S["StaffMember"];
export type AuditEntry = S["AuditEntry"];
export type AdminOverview = S["AdminOverview"];
export type SubjectCoverage = S["SubjectCoverage"];
export type AdminQuestionReport = S["AdminQuestionReport"];
