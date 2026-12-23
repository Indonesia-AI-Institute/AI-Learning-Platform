"use client";

import { useForm, useWatch } from "react-hook-form";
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
import { SegmentedControl } from "@/components/ui/segmented-control";
import { useUserAdmin } from "@/hooks/useUserAdmin";
import { PASSWORD_RULE, passwordFits } from "@/lib/adminUsers";
import { getErrorMessage } from "@/lib/errors";
import type { UserWithPassword } from "@/types/admin.types";
import { fieldErrors, fullNameField, userIdField } from "@/lib/accountFields";

const ROLE_OPTIONS = [
  { value: "teacher", label: "Teacher" },
  { value: "student", label: "Student" },
  { value: "admin", label: "Admin" },
] as const;

const PASSWORD_OPTIONS = [
  { value: "generate", label: "Generate" },
  { value: "type", label: "Type a password" },
] as const;

// AS-1: ID, name, email, role and a default password, or Generate.
// D-021: Generate is the default. D-022 Q-3: the ID is required for every
// new account.
const schema = z
  .object({
    full_name: fullNameField("Full name is required"),
    email: z.string().email("Invalid email address"),
    role: z.enum(["student", "teacher", "admin"]),
    id_number: userIdField("ID number is required."),
    password_mode: z.enum(["generate", "type"]),
    password: z.string().max(128),
  })
  .refine((v) => v.password_mode === "generate" || passwordFits(v.password), {
    path: ["password"],
    message: PASSWORD_RULE,
  });

type Values = z.infer<typeof schema>;

interface CreateUserDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: (result: UserWithPassword) => void;
}

// Adds an Active account of any role, admins included, that must change
// its password at first sign-in. onCreated receives the password to show
// once, typed or generated.
export function CreateUserDialog({ open, onOpenChange, onCreated }: CreateUserDialogProps) {
  const { createUser } = useUserAdmin();
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { full_name: "", email: "", role: "student", id_number: "", password_mode: "generate", password: "" },
  });
  const mode = useWatch({ control: form.control, name: "password_mode" });

  const close = (next: boolean) => {
    if (!next) {
      form.reset();
      createUser.reset();
    }
    onOpenChange(next);
  };

  const onSubmit = ({ password_mode, password, ...values }: Values) =>
    createUser.mutate(
      { ...values, ...(password_mode === "type" ? { password } : {}) },
      {
        onSuccess: (result) => {
          close(false);
          onCreated(result);
        },
        // AS-1: a taken email or ID shows under its field.
        onError: (err) => fieldErrors(err).forEach((f) => form.setError(f.field, { message: f.message })),
      }
    );

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="max-w-[540px] p-5">
        <Form {...form}>
          <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-3.5" noValidate>
            <DialogHeader>
              <DialogTitle>Add user</DialogTitle>
              <DialogDescription>
                The account is active at once. Its owner must change the password at first sign-in.
              </DialogDescription>
            </DialogHeader>
            <FormField
              control={form.control}
              name="role"
              render={({ field }) => (
                <FormItem>
                  <span id="add-role-label" className="text-sm font-semibold">Role</span>
                  <SegmentedControl
                    value={field.value}
                    onValueChange={field.onChange}
                    options={ROLE_OPTIONS}
                    labelledBy="add-role-label"
                  />
                </FormItem>
              )}
            />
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
            <FormField
              control={form.control}
              name="password_mode"
              render={({ field }) => (
                <FormItem>
                  <span id="add-password-label" className="text-sm font-semibold">Default password</span>
                  <SegmentedControl
                    value={field.value}
                    onValueChange={(v) => { field.onChange(v); form.clearErrors("password"); }}
                    options={PASSWORD_OPTIONS}
                    labelledBy="add-password-label"
                    size="sm"
                  />
                </FormItem>
              )}
            />
            {mode === "type" ? (
              <FormField
                control={form.control}
                name="password"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>Password</FormLabel>
                    <FormControl><Input type="text" autoComplete="off" spellCheck={false} {...field} /></FormControl>
                    <FormDescription>At least 8 characters, with letters and digits.</FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            ) : (
              <p className="text-xs text-muted-foreground">
                We generate a random password and show it once after the account is created.
              </p>
            )}
            {createUser.error && fieldErrors(createUser.error).length === 0 && (
              <Alert variant="error">{getErrorMessage(createUser.error, "The user could not be created.")}</Alert>
            )}
            <div className="mt-1 flex flex-wrap items-center justify-between gap-2">
              <Button type="button" variant="secondary" className="h-12" onClick={() => close(false)}>Cancel</Button>
              <Button type="submit" className="h-12 flex-[1_1_200px]" disabled={createUser.isPending}>
                {createUser.isPending ? "Creating..." : "Create account"}
              </Button>
            </div>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  );
}
