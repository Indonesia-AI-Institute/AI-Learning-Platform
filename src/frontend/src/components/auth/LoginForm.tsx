"use client";

import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Alert } from "@/components/ui/alert";
import { SegmentedControl } from "@/components/ui/segmented-control";
import {
  Form, FormControl, FormField, FormItem, FormLabel, FormMessage,
} from "@/components/ui/form";
import { PasswordInput } from "@/components/auth/PasswordInput";
import { useAuth } from "@/hooks/useAuth";
import { getErrorMessage } from "@/lib/errors";
import type { UserRole } from "@/types/auth.types";

const loginSchema = z.object({
  email: z.string().email("Invalid email address"),
  password: z.string().min(1, "Password is required"),
});

type LoginFormValues = z.infer<typeof loginSchema>;

const ROLES = [
  { value: "teacher", label: "Teacher" },
  { value: "student", label: "Student" },
  { value: "admin", label: "Admin" },
] as const;

// The role only picks the wording here: the account's own role decides
// where the user lands after signing in.
const COPY: Record<UserRole, { intro: string; submit: string; altText: string; altLink: string | null; note: string }> = {
  teacher: {
    intro: "Sign in to review how your students use AI in class.",
    submit: "Sign in as teacher",
    altText: "New teacher?",
    altLink: "Request an account",
    note: "An admin approves new accounts. Forgot your password? Ask your admin to reset it.",
  },
  student: {
    intro: "Sign in to pick up your tutoring sessions where you left them.",
    submit: "Sign in as student",
    altText: "New student?",
    altLink: "Request an account",
    note: "An admin approves new accounts. Forgot your password? Ask your admin to reset it.",
  },
  admin: {
    intro: "Sign in to manage users, classes and AI settings.",
    submit: "Sign in as admin",
    altText: "Forgot your password? Ask another admin to reset it.",
    altLink: null,
    note: "Admin accounts are not open for registration. Only an admin can create one.",
  },
};

interface LoginFormProps {
  /** Called when the visitor switches role, to change the showcase panel. */
  onRoleChange?: (role: UserRole) => void;
  /** Opens the request-an-account dialog for a teacher or student. */
  onRequestAccount?: (role: Exclude<UserRole, "admin">) => void;
}

export function LoginForm({ onRoleChange, onRequestAccount }: LoginFormProps) {
  const { login, isLoginLoading, loginError } = useAuth();
  const [role, setRole] = useState<UserRole>("teacher");
  const copy = COPY[role];

  const form = useForm<LoginFormValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: "", password: "" },
  });

  const pickRole = (next: UserRole) => {
    setRole(next);
    onRoleChange?.(next);
  };

  const onSubmit = (values: LoginFormValues) => login(values);

  return (
    <Form {...form}>
      <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4" noValidate>
        <div className="flex flex-col gap-2">
          <span id="login-role-label" className="font-semibold">I am a</span>
          <SegmentedControl
            value={role}
            onValueChange={pickRole}
            options={ROLES}
            labelledBy="login-role-label"
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <h1 className="font-display text-[28px] leading-[1.05] font-bold tracking-[-0.02em] text-balance text-primary">
            Welcome back
          </h1>
          <p className="text-[14px] leading-normal text-muted-foreground">{copy.intro}</p>
        </div>

        <FormField
          control={form.control}
          name="email"
          render={({ field }) => (
            <FormItem>
              <FormLabel>Email</FormLabel>
              <FormControl>
                <Input type="email" autoComplete="email" placeholder="you@school.sch.id" className="h-12" {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={form.control}
          name="password"
          render={({ field }) => (
            <FormItem>
              <FormLabel>Password</FormLabel>
              <PasswordInput autoComplete="current-password" placeholder="Enter your password" className="h-12" {...field} />
              <FormMessage />
            </FormItem>
          )}
        />

        {loginError && (
          <Alert variant="error">
            {getErrorMessage(loginError, "Login failed. Please try again.")}
          </Alert>
        )}

        <Button type="submit" size="lg" className="h-12 w-full text-[14px]" disabled={isLoginLoading}>
          {isLoginLoading ? "Signing in..." : copy.submit}
        </Button>

        <div className="flex flex-col gap-[5px] text-muted-foreground">
          <p>
            {copy.altText}{" "}
            {copy.altLink && role !== "admin" && (
              <button
                type="button"
                onClick={() => onRequestAccount?.(role)}
                className="font-semibold text-primary underline"
              >
                {copy.altLink}
              </button>
            )}
          </p>
          <p className="text-xs">{copy.note}</p>
        </div>
      </form>
    </Form>
  );
}
