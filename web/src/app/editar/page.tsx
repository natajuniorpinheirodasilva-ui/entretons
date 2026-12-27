import type { Metadata } from "next";
import { Suspense } from "react";
import Editor from "@/components/Editor";

export const metadata: Metadata = { title: "Editar livro" };

export default function EditPage() {
  return (
    <Suspense>
      <Editor />
    </Suspense>
  );
}
