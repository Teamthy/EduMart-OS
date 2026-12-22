import type { Metadata } from "next";
import { Suspense } from "react";
import { QuestionList } from "@/components/admin/question-list";

export const metadata: Metadata = { title: "Questions" };

export default function QuestionsPage() {
  return (
    <Suspense fallback={null}>
      <QuestionList />
    </Suspense>
  );
}
