import type { Metadata } from "next";
import { GeistMono } from "geist/font/mono";
import "@fontsource-variable/newsreader/opsz.css";
import "@fontsource-variable/newsreader/opsz-italic.css";
import "@fontsource-variable/manrope/index.css";
import "./globals.css";

const TITLE = "macflock · Your idle Macs, put to work";
const DESCRIPTION =
  "A batch inference queue that runs on the idle Macs you already own. Open source, inspired by Apple's Minions paper.";

// Link previews on X need absolute image URLs. Set SITE_URL to the deployed
// address when building (on Vercel, set SITE_URL in the project's environment variables).
export const metadata: Metadata = {
  metadataBase: new URL(process.env.SITE_URL ?? "http://localhost:3000"),
  title: TITLE,
  description: DESCRIPTION,
  openGraph: { title: TITLE, description: DESCRIPTION, type: "website", siteName: "macflock" },
  twitter: { card: "summary_large_image", title: TITLE, description: DESCRIPTION },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={GeistMono.variable}>
      <body>{children}</body>
    </html>
  );
}
