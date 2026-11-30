import type { Metadata, Viewport } from 'next';
import { Geist_Mono, Host_Grotesk } from 'next/font/google';
import './globals.css';
import { Providers } from './providers';
import { ThemeProvider } from '@/components/ThemeProvider';
import { AppShell } from '@/components/AppShell';

const hostGrotesk = Host_Grotesk({
  subsets: ['latin'],
  weight: ['400', '500', '600', '700'],
  variable: '--font-sans',
  display: 'swap',
});

const geistMono = Geist_Mono({
  subsets: ['latin'],
  variable: '--font-mono',
  display: 'swap',
});

export const metadata: Metadata = {
  title: {
    default: 'Weave | Orchestration Studio',
    template: '%s | Weave',
  },
  description: 'Design multi-agent systems visually. Run them with confidence.',
  icons: {
    icon: [
      { url: '/favicon.ico', sizes: 'any' },
      { url: '/icon.svg', type: 'image/svg+xml' },
      { url: '/weave-mark.svg', media: '(prefers-color-scheme: light)' },
      { url: '/weave-mark-dark.svg', media: '(prefers-color-scheme: dark)' },
    ],
    shortcut: ['/favicon.ico'],
    apple: ['/apple-icon.png'],
  },
};

export const viewport: Viewport = {
  themeColor: [
    { media: '(prefers-color-scheme: light)', color: '#fafaf8' },
    { media: '(prefers-color-scheme: dark)', color: '#130d0b' },
  ],
  width: 'device-width',
  initialScale: 1,
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html
      lang="en"
      className={`h-full ${hostGrotesk.variable} ${geistMono.variable}`}
      suppressHydrationWarning
    >
      <body className="h-full bg-background text-foreground font-sans antialiased selection:bg-[#bdb4f8] selection:text-[#130d0b]">
        <ThemeProvider
          attribute="class"
          defaultTheme="system"
          enableSystem
          disableTransitionOnChange
        >
          <Providers>
            <AppShell>
              {children}
            </AppShell>
          </Providers>
        </ThemeProvider>
      </body>
    </html>
  );
}
