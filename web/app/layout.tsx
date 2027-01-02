import type { Metadata, Viewport } from "next";
import "@fontsource-variable/manrope";
import "./globals.css";

export const metadata: Metadata = { title: { default: "NodePulse", template: "%s – NodePulse" }, description: "Monitoring for servers, websites and containers" };
export const viewport: Viewport = { themeColor: "#04060f", colorScheme: "dark", viewportFit: "cover" };

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return <html lang="en"><body>{children}</body></html>;
}
