"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Form, FormField, FormItem, FormLabel, FormMessage,
} from "@/components/ui/form";
import { PasswordInput } from "@/components/auth/PasswordInput";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { authService } from "@/services/auth.service";
import { getErrorMessage } from "@/lib/errors";
import { cn } from "@/lib/utils";
import { nextFromLocation } from "@/lib/returnTo";
import { newPasswordField } from "@/lib/accountFields";

const schema = z
  .object({
    current_password: z.string().min(1, "Enter your current password"),
    new_password: newPasswordField,
    confirm_password: z.string(),
  })
  .refine((v) => v.new_password !== v.current_password, {
    message: "Choose a password different from the current one",
    path: ["new_password"],
  })
  .refine((v) => v.new_password === v.confirm_password, {
    message: "Passwords do not match",
    path: ["confirm_password"],
  });

type Values = z.infer<typeof schema>;

export function SetPasswordForm() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const { user } = useCurrentUser();
  // The same form serves a voluntary change; the wording follows the account.
  const forced = user?.must_change_password ?? true;
  const currentLabel = forced ? "Temporary password" : "Current password";

  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { current_password: "", new_password: "", confirm_password: "" },
  });

  const mutation = useMutation({
    mutationFn: ({ current_password, new_password }: Values) =>
      authService.changePassword({ current_password, new_password }),
    onSuccess: (updated) => {
      queryClient.setQueryData(["currentUser"], updated);
      router.push(nextFromLocation(window.location.search) ?? "/dashboard");
      router.refresh();
    },
  });

  const [current, next, confirm] = useWatch({
    control: form.control,
    name: ["current_password", "new_password", "confirm_password"],
  });
  const checks = [
    { ok: [...next].length >= 8, label: "At least 8 characters" },
    { ok: /\p{L}/u.test(next) && /\p{N}/u.test(next), label: "Letters and digits" },
    { ok: next.length > 0 && next !== current, label: `Different from the ${forced ? "temporary" : "current"} password` },
    { ok: confirm.length > 0 && next === confirm, label: "Both new passwords match" },
  ];

  return (
    <div className="mx-auto flex w-full max-w-[480px] flex-col gap-[22px] rounded-[20px] border border-border bg-card p-6 sm:p-9">
      <div className="flex flex-col gap-1.5">
        <h1 className="font-display text-[22px] leading-[1.1] font-bold tracking-[-0.02em] text-primary">
          Set a new password
        </h1>
        <p className="text-[14px] leading-normal text-muted-foreground">
          Choose a password only you know before you continue.
        </p>
      </div>

      {forced && (
        <p className="rounded-md bg-accent px-2.5 py-2 leading-normal text-accent-foreground">
          Your admin created or reset this account. You must change the password before you can use
          the platform.
        </p>
      )}

      <Form {...form}>
        <form onSubmit={form.handleSubmit((v) => mutation.mutate(v))} className="flex flex-col gap-[22px]" noValidate>
          <div className="flex flex-col gap-4">
            <FormField
              control={form.control}
              name="current_password"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{currentLabel}</FormLabel>
                  <PasswordInput
                    autoComplete="current-password"
                    placeholder={forced ? "The password from your admin" : "Your current password"}
                    className="h-12"
                    {...field}
                  />
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="new_password"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>New password</FormLabel>
                  <PasswordInput autoComplete="new-password" placeholder="At least 8 characters" className="h-12" {...field} />
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="confirm_password"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>Confirm new password</FormLabel>
                  <PasswordInput autoComplete="new-password" placeholder="Repeat new password" className="h-12" {...field} />
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>

          <ul aria-label="Password requirements" className="flex flex-col gap-1.5 text-ink-body">
            {checks.map((c) => (
              <li key={c.label} className="flex items-center gap-1.5">
                <span aria-hidden="true" className={cn("size-2 rounded-full", c.ok ? "bg-success-dot" : "bg-todo-dot")} />
                {c.label}
                <span className="sr-only">{c.ok ? "(met)" : "(not met yet)"}</span>
              </li>
            ))}
          </ul>

          {mutation.error && (
            <Alert variant="error">
              {getErrorMessage(mutation.error, "Your password could not be changed. Please try again.")}
            </Alert>
          )}

          <Button type="submit" className="h-12 text-[14px]" disabled={mutation.isPending}>
            {mutation.isPending ? "Saving..." : "Save and continue"}
          </Button>
        </form>
      </Form>
    </div>
  );
}
