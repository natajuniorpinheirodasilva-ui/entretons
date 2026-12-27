import type { Metadata } from "next";
import { Alegreya, Atkinson_Hyperlegible, Figtree, Literata } from "next/font/google";
import "./globals.css";

const literata = Literata({ variable: "--font-literata", subsets: ["latin"], style: ["normal", "italic"] });
// The other two are choices of the reader, downloaded only when used.
const alegreya = Alegreya({ variable: "--font-alegreya", subsets: ["latin"], style: ["normal", "italic"], preload: false });
const atkinson = Atkinson_Hyperlegible({ variable: "--font-atkinson", subsets: ["latin"], weight: ["400", "700"], style: ["normal", "italic"], preload: false });
const ui = Figtree({ variable: "--font-ui", subsets: ["latin"] });

export const metadata: Metadata = {
  title: "Entretons",
  description: "Seus livros, com música em cada cena",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="pt-BR" className={`${literata.variable} ${alegreya.variable} ${atkinson.variable} ${ui.variable}`}>
      <body>{children}</body>
    </html>
  );
}
