import Link from "next/link";

export default function NotFound() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-4 px-5">
      <h1 className="text-4xl">Tahle stránka neexistuje</h1>
      <p className="text-soft">Adresa je možná překlep, nebo už byla smazaná.</p>
      <p><Link className="btn btn-main" href="/">Zpět na přehled</Link></p>
    </main>
  );
}
