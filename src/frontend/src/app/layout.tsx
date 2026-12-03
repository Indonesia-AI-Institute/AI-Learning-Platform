import type { Metadata } from "next";
import { Bricolage_Grotesque, Figtree, IBM_Plex_Mono } from "next/font/google";
import { Providers } from "@/components/providers";
import { cn } from "@/lib/utils";
import "./globals.css";
import Script from "next/script";

// next/font downloads these at build time and serves them from this app's
// own origin, so the CSP's `font-src 'self'` needs no Google Fonts entry.
const figtree = Figtree({
  subsets: ["latin"],
  variable: "--font-figtree",
  display: "swap",
});

const bricolage = Bricolage_Grotesque({
  subsets: ["latin"],
  weight: ["500", "600", "700", "800"],
  variable: "--font-bricolage",
  display: "swap",
});

const plexMono = IBM_Plex_Mono({
  subsets: ["latin"],
  weight: ["400", "500"],
  variable: "--font-plex-mono",
  display: "swap",
});

export const metadata: Metadata = {
  title: "AI Learning Platform",
  description: "AI-powered learning management system",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html
      lang="en"
      className={cn(figtree.variable, bricolage.variable, plexMono.variable)}
    >
      <head>
          <Script src="/env-config.js" strategy="beforeInteractive" />
      </head>

      <body>
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
