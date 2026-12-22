import { RichText } from "@/components/rich-text";
import type { MockQuestion, Passage } from "@/lib/api/client";
import { publicConfig } from "@/lib/config";

/** The passage, the question and its picture: what the student reads before the options. */
export function QuestionContent({ question, passage, passageOpen = true, large = false }: { question: MockQuestion; passage?: Passage; passageOpen?: boolean; large?: boolean }) {
  return (
    <>
      {passage ? (
        <details open={passageOpen} className="rounded-[1.25rem] bg-sky px-4 py-3.5" data-testid="passage">
          <summary className="min-h-6 cursor-pointer text-xs font-bold">{passage.title || "Read the passage"}</summary>
          <RichText source={passage.body} lang={passage.lang} dir={passage.dir} className="mt-1.5 text-sm leading-[1.55]" />
        </details>
      ) : null}

      <div className={`leading-[1.45] font-medium ${large ? `lg:text-22 lg:leading-[1.4] ${passage ? "text-base" : "text-lg"}` : "text-base"}`} data-testid="stem">
        <RichText source={question.stem} lang={question.lang} dir={question.dir} />
      </div>

      {question.image ? (
        <div className="self-start rounded-[1.25rem] bg-white p-3">
          {/* The size is reserved up front so the page does not jump when the image arrives. */}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={publicConfig.apiUrl + question.image.url}
            alt={question.image.alt}
            width={question.image.width}
            height={question.image.height}
            loading="lazy"
            decoding="async"
            className="h-auto max-w-full"
          />
        </div>
      ) : null}
    </>
  );
}
