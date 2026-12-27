import type { Metadata } from "next";
import { Suspense } from "react";
import Reader from "@/components/Reader";

export const metadata: Metadata = { title: "Leitura", description: "Leia a história com a trilha sonora dela" };

export default function ReadPage() {
  return (
    <Suspense>
      <Reader />
    </Suspense>
  );
}
