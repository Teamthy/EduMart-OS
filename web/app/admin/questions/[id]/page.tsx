import type { Metadata } from "next";
import { QuestionEditor } from "@/components/admin/question-editor";

export const metadata: Metadata = { title: "Edit question" };

export default async function EditQuestionPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  // A different question is a different editor: nothing typed for one may show on another.
  return <QuestionEditor key={id} id={id} />;
}
