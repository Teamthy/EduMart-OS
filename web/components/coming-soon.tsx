export function NotBuiltYet({ title, text }: { title: string; text: string }) {
  return (
    <>
      <h1 className="title-page">{title}</h1>
      <div className="card mt-4 flex flex-col items-start gap-2 lg:max-w-xl">
        <p className="tag">Not available yet</p>
        <p className="text-sm text-muted">{text}</p>
      </div>
    </>
  );
}
