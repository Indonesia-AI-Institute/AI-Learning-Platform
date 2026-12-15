"use client";

import { useRef, useState } from "react";
import { FileUp, X } from "lucide-react";

import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import { useMaterialMutations } from "@/hooks/useCatalog";
import { formatBytes, MATERIAL_ACCEPT, plural, stageFiles, type StagedFile } from "@/lib/catalog";
import { getErrorMessage } from "@/lib/errors";
import { cn } from "@/lib/utils";
import type { ClassScope } from "@/types/catalog.types";

interface MaterialUploadDialogProps {
  scope?: ClassScope;
  classId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function MaterialUploadDialog({ scope = "admin", classId, open, onOpenChange }: MaterialUploadDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[520px] p-5">
        {open && <UploadBody scope={scope} classId={classId} close={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  );
}

// Files are checked here the way the API checks them, so a file that would
// be refused is shown as skipped before anything is sent. The API checks
// again; one it still refuses is listed after the upload.
function UploadBody({ scope, classId, close }: { scope: ClassScope; classId: string; close: () => void }) {
  const input = useRef<HTMLInputElement>(null);
  const { upload } = useMaterialMutations(classId, scope);
  const [staged, setStaged] = useState<StagedFile[]>([]);
  const [dragging, setDragging] = useState(false);
  const [failed, setFailed] = useState<{ name: string; error: unknown }[]>([]);

  const add = (files: FileList | null) => {
    if (!files?.length) return;
    const fresh = stageFiles(Array.from(files));
    setStaged((s) => [...s, ...fresh.filter((f) => !s.some((x) => x.file.name === f.file.name && x.file.size === f.file.size))]);
  };
  const ready = staged.filter((s) => s.ok);

  const submit = () => {
    upload.mutate(ready.map((s) => s.file), {
      onSuccess: (errors) => {
        if (errors.length === 0) close();
        else {
          setFailed(errors);
          setStaged([]);
        }
      },
    });
  };

  // Layout from the design; the types are the PRD's (D-008), and nothing is
  // indexed after upload (PRD T-11).
  return (
    <div className="flex flex-col gap-3">
      <DialogHeader>
        <DialogTitle>Upload materials</DialogTitle>
        <DialogDescription className="sr-only">Add files to this class.</DialogDescription>
      </DialogHeader>

      <div
        className={cn(
          "flex flex-col items-center gap-1.5 rounded-lg border-2 border-dashed border-input px-4 py-6 text-center",
          dragging && "border-primary bg-accent/40"
        )}
        onDragOver={(e) => { e.preventDefault(); setDragging(true); }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => { e.preventDefault(); setDragging(false); add(e.dataTransfer.files); }}
      >
        <FileUp className="size-[22px] text-ink-subtle" aria-hidden />
        <p className="font-semibold text-foreground">Choose files to upload</p>
        <p className="text-xs text-ink-subtle">PDF, DOCX, PPTX, XLSX, TXT, PNG or JPG. Up to 25 MB each. You can pick several at once.</p>
        <Button type="button" size="sm" className="mt-1" onClick={() => input.current?.click()}>Browse files</Button>
        <input
          ref={input}
          type="file"
          multiple
          accept={MATERIAL_ACCEPT}
          className="sr-only"
          aria-label="Choose files to upload"
          onChange={(e) => { add(e.target.files); e.target.value = ""; }}
        />
      </div>

      {staged.length > 0 && (
        <ul className="max-h-60 divide-y divide-border overflow-auto rounded-lg border border-border" aria-label="Files to upload">
          {staged.map((s, i) => (
            <li key={`${s.file.name}-${i}`} className="flex items-center gap-3 px-3 py-2">
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium text-foreground">{s.file.name}</p>
                <p className="text-xs text-ink-subtle">{s.reason ?? formatBytes(s.file.size)}</p>
              </div>
              <Badge variant={s.ok ? "success" : "warning"}>{s.ok ? "Ready" : "Skipped"}</Badge>
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label={`Remove ${s.file.name}`}
                onClick={() => setStaged((all) => all.filter((_, j) => j !== i))}
              >
                <X />
              </Button>
            </li>
          ))}
        </ul>
      )}

      {failed.length > 0 && (
        <Alert variant="error">
          <p>{plural(failed.length, "file")} could not be uploaded:</p>
          <ul className="mt-1 list-disc pl-5">
            {failed.map((f) => <li key={f.name}>{f.name}: {getErrorMessage(f.error, "upload failed")}</li>)}
          </ul>
        </Alert>
      )}

      <div className="flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={close}>{failed.length ? "Close" : "Cancel"}</Button>
        <Button type="button" onClick={submit} disabled={ready.length === 0 || upload.isPending}>
          {upload.isPending ? "Uploading..." : ready.length > 1 ? `Add ${ready.length} files` : "Add file"}
        </Button>
      </div>
    </div>
  );
}
