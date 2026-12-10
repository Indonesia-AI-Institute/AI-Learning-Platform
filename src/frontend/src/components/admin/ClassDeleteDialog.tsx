"use client";

import { TypeToConfirmDialog } from "@/components/admin/CatalogParts";
import { useClassMutations } from "@/hooks/useCatalog";
import { plural } from "@/lib/catalog";
import type { AdminClass, ClassScope } from "@/types/catalog.types";

// Deleting a class deletes its tasks, files, enrollments and the students'
// chats on its tasks (the schema's cascades; D-008 keeps that and says so,
// where the design said chats were kept).
export function ClassDeleteDialog({
  scope = "admin", klass, onOpenChange, onDeleted,
}: {
  scope?: ClassScope;
  klass: AdminClass | null;
  onOpenChange: (open: boolean) => void;
  onDeleted?: () => void;
}) {
  const { remove } = useClassMutations(scope);
  const close = (open: boolean) => {
    if (!open) remove.reset();
    onOpenChange(open);
  };
  return (
    <TypeToConfirmDialog
      key={klass?.id ?? "none"}
      open={klass !== null}
      onOpenChange={close}
      title="Delete class"
      description={klass && (
        <>This permanently deletes {klass.name} with its {plural(klass.task_count, "task")}, {plural(klass.material_count, "file")}{" "}
          and the students&apos; chats on those tasks, and removes its {plural(klass.student_count, "enrollment")}.
          Students keep their accounts. This cannot be undone.</>
      )}
      boxed
      word={klass?.code ?? ""}
      confirmLabel="Delete class"
      pending={remove.isPending}
      error={remove.error}
      onConfirm={() => klass && remove.mutate(klass.id, { onSuccess: () => { close(false); onDeleted?.(); } })}
    />
  );
}
