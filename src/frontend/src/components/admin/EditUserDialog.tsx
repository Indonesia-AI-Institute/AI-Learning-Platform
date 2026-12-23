"use client";

import { useEffect } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import {
  Form, FormControl, FormField, FormItem, FormLabel, FormMessage,
} from "@/components/ui/form";
import { useUserAdmin } from "@/hooks/useUserAdmin";
import { fieldErrors, fullNameField, userIdField } from "@/lib/accountFields";
import { getErrorMessage } from "@/lib/errors";
import type { AdminUserDetail } from "@/types/admin.types";

// A-3 (D-043 Q-b): the admin edits a name, email and ID number with the
// rules of Add user. The design has no edit control: this reuses its Add
// user modal (540 px, Full name, Email and ID side by side) without the
// role and password parts. The role keeps its own select (role lock).
const schema = z.object({
  full_name: fullNameField("Full name is required"),
  email: z.string().email("Invalid email address"),
  id_number: userIdField("ID number is required."),
});

type Values = z.infer<typeof schema>;

interface EditUserDialogProps {
  user: AdminUserDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function EditUserDialog({ user, open, onOpenChange }: EditUserDialogProps) {
  const { editUser } = useUserAdmin();
  const values = { full_name: user.full_name, email: user.email, id_number: user.id_number ?? "" };
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: values });

  useEffect(() => {
    if (open) form.reset({ full_name: user.full_name, email: user.email, id_number: user.id_number ?? "" });
  }, [open, user.full_name, user.email, user.id_number, form]);

  const close = (next: boolean) => {
    if (!next) editUser.reset();
    onOpenChange(next);
  };

  const onSubmit = (data: Values) =>
    editUser.mutate(
      { userId: user.id, data },
      {
        onSuccess: () => close(false),
        onError: (err) => fieldErrors(err).forEach((f) => form.setError(f.field, { message: f.message })),
      },
    );

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="max-w-[540px] p-5">
        <Form {...form}>
          <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-3.5" noValidate>
            <DialogHeader>
              <DialogTitle>Edit account</DialogTitle>
              <DialogDescription>Changes apply at once. A new email is used at the next sign-in.</DialogDescription>
            </DialogHeader>
            <FormField
              control={form.control}
              name="full_name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>Full name</FormLabel>
                  <FormControl><Input placeholder="Full name" {...field} /></FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <div className="flex flex-wrap gap-3">
              <FormField
                control={form.control}
                name="email"
                render={({ field }) => (
                  <FormItem className="min-w-0 flex-[1_1_220px]">
                    <FormLabel>Email</FormLabel>
                    <FormControl><Input type="email" placeholder="name@school.sch.id" {...field} /></FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="id_number"
                render={({ field }) => (
                  <FormItem className="min-w-0 flex-[1_1_180px]">
                    <FormLabel>ID</FormLabel>
                    <FormControl><Input placeholder="School-issued ID" {...field} /></FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
            {editUser.error && fieldErrors(editUser.error).length === 0 && (
              <Alert variant="error">{getErrorMessage(editUser.error, "The account could not be saved.")}</Alert>
            )}
            <div className="mt-1 flex flex-wrap items-center justify-between gap-2">
              <Button type="button" variant="secondary" className="h-12" onClick={() => close(false)}>Cancel</Button>
              <Button type="submit" className="h-12 flex-[1_1_200px]" disabled={editUser.isPending}>
                {editUser.isPending ? "Saving..." : "Save changes"}
              </Button>
            </div>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  );
}
