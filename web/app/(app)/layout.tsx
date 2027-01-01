import { App } from "@/components/Shell";

export default function Layout({ children }: { children: React.ReactNode }) {
  return <App>{children}</App>;
}
