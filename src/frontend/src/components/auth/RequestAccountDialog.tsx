"use client";

import { RegisterForm } from "@/components/auth/RegisterForm";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import type { RegistrationRole } from "@/types/auth.types";

interface RequestAccountDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  defaultRole: RegistrationRole;
}

export function RequestAccountDialog({ open, onOpenChange, defaultRole }: RequestAccountDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[560px] rounded-[20px]">
        {/* Keyed on the role so reopening from the other role starts clean. */}
        <RegisterForm
          key={defaultRole}
          defaultRole={defaultRole}
          onClose={() => onOpenChange(false)}
          heading={(title, description) =>
            title === "Request sent" ? (
              <div className="flex flex-col gap-3">
                <DialogTitle>{title}</DialogTitle>
                <DialogDescription className="mx-auto max-w-[400px] text-[14px] leading-[1.55] text-ink-body">
                  {description}
                </DialogDescription>
              </div>
            ) : (
              <DialogHeader>
                <DialogTitle>{title}</DialogTitle>
                <DialogDescription>{description}</DialogDescription>
              </DialogHeader>
            )
          }
        />
      </DialogContent>
    </Dialog>
  );
}
