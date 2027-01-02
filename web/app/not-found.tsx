import Link from "next/link";

export default function NotFound() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-4 px-5">
      <h1 className="text-4xl">This page does not exist</h1>
      <p className="text-soft">The address may be mistyped, or the page was deleted.</p>
      <p><Link className="btn btn-main" href="/">Back to overview</Link></p>
    </main>
  );
}
