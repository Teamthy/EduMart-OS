import Link from "next/link";
import { Icon } from "@/components/icons";
import { tint } from "@/lib/tint";

/** One subject in a list: coloured initial, name, a line of detail, and a chevron. */
export function SubjectRow({ href, name, detail, index, compulsory = false }: { href: string; name: string; detail: string; index: number; compulsory?: boolean }) {
  return (
    <Link href={href} className="row min-h-15 active:bg-lavender-tint">
      <span aria-hidden className={`grid size-10 shrink-0 place-items-center rounded-[0.875rem] font-display text-base font-bold ${tint(index)}`}>
        {name.charAt(0).toUpperCase()}
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-15 leading-snug font-semibold">{name}</span>
        <span className="text-xs text-muted">
          {detail}
          {compulsory ? <span className="ml-2 font-bold text-violet-deep">Compulsory</span> : null}
        </span>
      </span>
      <Icon name="chevron" size={18} className="text-muted" />
    </Link>
  );
}
