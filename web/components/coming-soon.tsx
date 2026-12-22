export function NotBuiltYet({ title, text }: { title: string; text: string }) {
  return (
    <>
      <h1 className="text-2xl font-extrabold">{title}</h1>
      <div className="card mt-4">
        <p className="font-semibold">Not available yet</p>
        <p className="mt-1 text-muted">{text}</p>
      </div>
    </>
  );
}
