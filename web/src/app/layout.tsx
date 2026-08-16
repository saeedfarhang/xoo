import type { Metadata, Viewport } from "next";
import { ThemeProvider } from "@/lib/theme";
import { TelegramProvider } from "@/components/TelegramProvider";
import "@/styles/xooshe.css";

export const metadata: Metadata = {
  title: "Biblique",
  description: "Notes and checklists in Telegram",
  applicationName: "Biblique",
  icons: {
    icon: [{ url: "/brand/biblique-mark.svg", type: "image/svg+xml" }],
    apple: "/brand/biblique-mark.svg",
  },
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  maximumScale: 1,
  viewportFit: "cover",
  interactiveWidget: "resizes-content",
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#ffffff" },
    { media: "(prefers-color-scheme: dark)", color: "#0a0a0a" },
  ],
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <script
          dangerouslySetInnerHTML={{
            __html: `(function(){try{var t=localStorage.getItem('xoo-theme');if(t==='dark'||t==='light'){document.documentElement.setAttribute('data-theme',t);}else if(window.matchMedia('(prefers-color-scheme: dark)').matches){document.documentElement.setAttribute('data-theme','dark');}else{document.documentElement.setAttribute('data-theme','light');}}catch(e){}})();`,
          }}
        />
      </head>
      <body>
        <TelegramProvider>
          <ThemeProvider>{children}</ThemeProvider>
        </TelegramProvider>
      </body>
    </html>
  );
}
