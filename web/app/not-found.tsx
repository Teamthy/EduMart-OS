import Link from "next/link";

export default function NotFound() {
  return (
    <main id="main" className="page py-12">
      <h1 className="text-2xl font-extrabold">Page not found</h1>
      <p className="mt-2 text-muted">That page does not exist or has moved.</p>
      <Link href="/" className="btn-primary mt-5">
        Go to the home page
      </Link>
    </main>
  );
}
