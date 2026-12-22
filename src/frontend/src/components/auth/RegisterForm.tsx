"use client";

import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Check } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Alert } from "@/components/ui/alert";
import { SegmentedControl } from "@/components/ui/segmented-control";
import {
  Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage,
} from "@/components/ui/form";
import { AuthIcon } from "@/components/auth/AuthShell";
import { useAuth } from "@/hooks/useAuth";
import { getErrorMessage } from "@/lib/errors";
import { cn } from "@/lib/utils";
import type { RegistrationRole } from "@/types/auth.types";
import { fieldErrors, fullNameField, newPasswordField, userIdField } from "@/lib/accountFields";

const registerSchema = z
  .object({
    role: z.enum(["teacher", "student"]),
    full_name: fullNameField("Full name is required"),
    email: z.string().email("Invalid email address"),
    id_number: userIdField("Your school ID is required"),
    password: newPasswordField,
    confirm_password: z.string(),
  })
  .refine((v) => v.password === v.confirm_password, {
    message: "Passwords do not match",
    path: ["confirm_password"],
  });

type RegisterFormValues = z.infer<typeof registerSchema>;

const ROLES = [
  { value: "teacher", label: "Teacher" },
  { value: "student", label: "Student" },
] as const;

interface RegisterFormProps {
  defaultRole?: RegistrationRole;
  /** Back to the sign-in form: Cancel, or after the request was sent. */
  onClose?: () => void;
  /** Renders the heading; the dialog passes its own accessible title. */
  heading?: (title: string, description: string) => React.ReactNode;
}

// Requests an account. Nothing signs in: the account stays pending until an
// admin approves it, so success shows what happens next.
export function RegisterForm({ defaultRole = "student", onClose, heading }: RegisterFormProps) {
  const { register, resetRegister, isRegisterLoading, registerError } = useAuth();
  const [sent, setSent] = useState(false);

  const form = useForm<RegisterFormValues>({
    resolver: zodResolver(registerSchema),
    defaultValues: {
      role: defaultRole,
      full_name: "",
      email: "",
      id_number: "",
      password: "",
      confirm_password: "",
    },
  });

  const role = useWatch({ control: form.control, name: "role" });
  const roleName = role === "teacher" ? "teacher" : "student";

  const onSubmit = ({ confirm_password: _, ...values }: RegisterFormValues) =>
    register(values, {
      onSuccess: () => setSent(true),
      // AS-1: a taken email or ID shows under its field.
      onError: (err) => fieldErrors(err).forEach((f) => form.setError(f.field, { message: f.message })),
    });

  const startOver = () => {
    form.reset({ ...form.getValues(), full_name: "", email: "", id_number: "", password: "", confirm_password: "" });
    resetRegister();
    setSent(false);
  };

  const renderHeading = heading ?? ((title: string, description: string) => (
    <div className="flex flex-col gap-1">
      <h2 className="font-display text-xl leading-tight font-bold tracking-[-0.015em] text-primary">{title}</h2>
      <p className="leading-normal text-muted-foreground">{description}</p>
    </div>
  ));

  if (sent) {
    return (
      <div className="flex flex-col items-center gap-3 px-7 py-8 text-center">
        <AuthIcon><Check /></AuthIcon>
        {renderHeading(
          "Request sent",
          "Your admin will check your ID and approve your account. You can sign in after that."
        )}
        <ol className="mt-2 flex w-full max-w-[400px] flex-col gap-2 rounded-md border border-border bg-background p-3 text-left text-ink-body">
          <Step done>Request submitted</Step>
          <Step current>Waiting for admin approval</Step>
          <Step>You can sign in</Step>
        </ol>
        <div className="flex flex-wrap justify-center gap-2 pt-2">
          <Button type="button" variant="secondary" className="h-12" onClick={startOver}>
            Submit another request
          </Button>
          {onClose && (
            <Button type="button" className="h-12 px-[18px]" onClick={onClose}>
              Back to sign in
            </Button>
          )}
        </div>
      </div>
    );
  }

  return (
    <Form {...form}>
      <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-3.5 px-[22px] pt-5 pb-[22px]" noValidate>
        {renderHeading("Request an account", "An admin reviews every request before you can sign in.")}

        <FormField
          control={form.control}
          name="role"
          render={({ field }) => (
            <div className="flex flex-col gap-1.5">
              <span id="register-role-label" className="font-semibold">I am a</span>
              <SegmentedControl
                value={field.value}
                onValueChange={field.onChange}
                options={ROLES}
                labelledBy="register-role-label"
                size="sm"
              />
            </div>
          )}
        />

        <FormField
          control={form.control}
          name="full_name"
          render={({ field }) => (
            <FormItem>
              <FormLabel>Full name</FormLabel>
              <FormControl>
                <Input autoComplete="name" placeholder="Your full name" {...field} />
              </FormControl>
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
              <FormControl>
                <Input type="email" autoComplete="email" placeholder="you@school.sch.id" {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="id_number"
          render={({ field }) => (
            <FormItem>
              <FormLabel>{role === "teacher" ? "Teacher ID" : "Student ID"}</FormLabel>
              <FormControl>
                <Input placeholder={`Your school ${roleName} ID`} {...field} />
              </FormControl>
              <FormDescription>
                Enter it exactly as your school issues it. The admin uses it to check your request.
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <div className="flex flex-wrap gap-3">
          <FormField
            control={form.control}
            name="password"
            render={({ field }) => (
              <FormItem className="min-w-0 flex-[1_1_200px]">
                <FormLabel>Password</FormLabel>
                <FormControl>
                  <Input type="password" autoComplete="new-password" placeholder="8+ characters, letters and digits" {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="confirm_password"
            render={({ field }) => (
              <FormItem className="min-w-0 flex-[1_1_200px]">
                <FormLabel>Confirm password</FormLabel>
                <FormControl>
                  <Input type="password" autoComplete="new-password" placeholder="Repeat password" {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        </div>

        {registerError && fieldErrors(registerError).length === 0 && (
          <Alert variant="error">
            {getErrorMessage(registerError, "Your request could not be sent. Please try again.")}
          </Alert>
        )}

        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          {onClose && (
            <Button type="button" variant="secondary" className="h-12" onClick={onClose}>
              Cancel
            </Button>
          )}
          <Button type="submit" className="h-12 flex-[1_1_220px] text-[14px]" disabled={isRegisterLoading}>
            {isRegisterLoading ? "Sending..." : `Send ${roleName} request`}
          </Button>
        </div>
      </form>
    </Form>
  );
}

function Step({ done, current, children }: { done?: boolean; current?: boolean; children: React.ReactNode }) {
  return (
    <li className={cn("flex items-center gap-2", !done && !current && "text-muted-foreground")}>
      <span
        aria-hidden="true"
        className={cn(
          "size-2 rounded-full",
          done ? "bg-success-dot" : current ? "bg-warning-dot" : "bg-todo-dot"
        )}
      />
      {children}
      <span className="sr-only">{done ? "(done)" : current ? "(current step)" : "(not yet)"}</span>
    </li>
  );
}
