"use client";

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
  Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage,
} from "@/components/ui/form";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";
import { useUserAdmin } from "@/hooks/useUserAdmin";
import { getErrorMessage } from "@/lib/errors";
import type { UserWithPassword } from "@/types/admin.types";

const schema = z.object({
  full_name: z.string().trim().min(1, "Full name is required").max(255),
  email: z.string().email("Invalid email address"),
  role: z.enum(["student", "teacher", "admin"]),
  id_number: z.string().trim().max(64),
});

type Values = z.infer<typeof schema>;

interface CreateUserDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: (result: UserWithPassword) => void;
}

// Adds an active account of any role, admins included. The API generates
// the temporary password; onCreated receives it to show once.
export function CreateUserDialog({ open, onOpenChange, onCreated }: CreateUserDialogProps) {
  const { createUser } = useUserAdmin();
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { full_name: "", email: "", role: "student", id_number: "" },
  });

  const close = (next: boolean) => {
    if (!next) {
      form.reset();
      createUser.reset();
    }
    onOpenChange(next);
  };

  const onSubmit = (values: Values) =>
    createUser.mutate(
      { ...values, id_number: values.id_number || null },
      {
        onSuccess: (result) => {
          close(false);
          onCreated(result);
        },
      }
    );

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="p-5">
        <Form {...form}>
          <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-3.5" noValidate>
            <DialogHeader>
              <DialogTitle>Add a user</DialogTitle>
              <DialogDescription>
                The account is active at once, with a temporary password its owner changes at first
                sign-in.
              </DialogDescription>
            </DialogHeader>
            <FormField
              control={form.control}
              name="full_name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>Full name</FormLabel>
                  <FormControl><Input {...field} /></FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="email"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>Email</FormLabel>
                  <FormControl><Input type="email" placeholder="name@school.sch.id" {...field} /></FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <div className="flex flex-wrap gap-3">
              <FormField
                control={form.control}
                name="role"
                render={({ field }) => (
                  <FormItem className="min-w-0 flex-[1_1_140px]">
                    <FormLabel>Role</FormLabel>
                    <Select value={field.value} onValueChange={field.onChange}>
                      <FormControl>
                        <SelectTrigger className="w-full"><SelectValue /></SelectTrigger>
                      </FormControl>
                      <SelectContent>
                        <SelectItem value="student">Student</SelectItem>
                        <SelectItem value="teacher">Teacher</SelectItem>
                        <SelectItem value="admin">Admin</SelectItem>
                      </SelectContent>
                    </Select>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="id_number"
                render={({ field }) => (
                  <FormItem className="min-w-0 flex-[1_1_200px]">
                    <FormLabel>School ID</FormLabel>
                    <FormControl><Input {...field} /></FormControl>
                    <FormDescription>Optional.</FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
            {createUser.error && (
              <Alert variant="error">{getErrorMessage(createUser.error, "The user could not be created.")}</Alert>
            )}
            <div className="mt-1 flex justify-end gap-2">
              <Button type="button" variant="secondary" onClick={() => close(false)}>Cancel</Button>
              <Button type="submit" disabled={createUser.isPending}>
                {createUser.isPending ? "Adding..." : "Add user"}
              </Button>
            </div>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  );
}
