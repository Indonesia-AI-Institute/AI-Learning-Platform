"use client";

import { useEffect, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Check } from "lucide-react";

import { AuthIcon, AuthShell, ShowcaseIntro } from "@/components/auth/AuthShell";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Form, FormControl, FormField, FormItem, FormLabel, FormMessage,
} from "@/components/ui/form";
import { setupService } from "@/services/setup.service";
import { getErrorMessage } from "@/lib/errors";
import { cn } from "@/lib/utils";
import { fieldErrors, fullNameField, newPasswordField, userIdField } from "@/lib/accountFields";

type Step = 1 | 2 | 3;

const STEPS = [
  { title: "Verify installation", sub: "Enter the setup code" },
  { title: "Create admin account", sub: "Name, email, ID and password" },
  { title: "Ready", sub: "Sign in and add your users" },
];

const adminSchema = z
  .object({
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

type AdminValues = z.infer<typeof adminSchema>;

// First-run setup: whoever holds the server's setup code creates the first
// admin. The API closes it for good once an admin exists.
export function SetupWizard() {
  const router = useRouter();
  const [step, setStep] = useState<Step>(1);
  const [code, setCode] = useState("");

  const { data: status } = useQuery({
    queryKey: ["setupStatus"],
    queryFn: setupService.getStatus,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const locked = status?.setup_required === false && step !== 3;
  useEffect(() => {
    if (locked) router.replace("/login");
  }, [locked, router]);

  const verify = useMutation({
    mutationFn: () => setupService.verifyCode(code),
    onSuccess: () => setStep(2),
  });

  const create = useMutation({
    mutationFn: ({ confirm_password: _, ...values }: AdminValues) =>
      setupService.createAdmin({ ...values, setup_code: code }),
    onSuccess: () => setStep(3),
  });

  const form = useForm<AdminValues>({
    resolver: zodResolver(adminSchema),
    defaultValues: { full_name: "", email: "", id_number: "", password: "", confirm_password: "" },
  });

  const aside = (
    <>
      <ShowcaseIntro kicker="First-time setup" title="Set up your school in two minutes.">
        One admin account controls the platform. Teachers and students request an account or are
        added by the admin.
      </ShowcaseIntro>
      <ol className="flex flex-col gap-2.5">
        {STEPS.map((s, i) => {
          const n = i + 1;
          const active = n === step;
          const done = n < step;
          return (
            <li
              key={s.title}
              aria-current={active ? "step" : undefined}
              className={cn(
                "flex items-center gap-2.5 rounded-md px-3.5 py-2.5",
                active && "bg-showcase-raised",
                active || done ? "text-showcase-foreground" : "text-showcase-muted"
              )}
            >
              <span
                className={cn(
                  "flex h-7 w-8 shrink-0 items-center justify-center rounded-full text-sm font-bold text-white",
                  active ? "bg-highlight" : done ? "bg-success-dot" : "bg-showcase-raised"
                )}
              >
                {done ? <Check className="size-4" aria-label="Done" /> : n}
              </span>
              <span className="flex flex-col gap-0.5">
                <span className="text-[14px] font-semibold">{s.title}</span>
                <span className="text-xs opacity-80">{s.sub}</span>
              </span>
            </li>
          );
        })}
      </ol>
    </>
  );

  return (
    <AuthShell aside={aside}>
      {step === 1 && (
        <form
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            if (code.trim()) verify.mutate();
          }}
        >
          <Heading title="Welcome to AI Learning">
            This installation has no admin yet. Enter the setup code from the server log to prove you
            own this installation.
          </Heading>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="setup-code">Setup code</Label>
            <Input
              id="setup-code"
              autoComplete="off"
              spellCheck={false}
              placeholder="XXXX-XXXX-XXXX"
              value={code}
              onChange={(e) => setCode(e.target.value.toUpperCase())}
              aria-describedby="setup-code-hint"
              aria-invalid={verify.isError || undefined}
              className="h-12 font-mono text-[14px] tracking-[0.06em]"
            />
            <span id="setup-code-hint" className="text-xs leading-normal text-muted-foreground">
              Find it in the backend log on first start, or set it with the SETUP_CODE environment
              variable.
            </span>
          </div>
          {verify.error && (
            <Alert variant="error">{getErrorMessage(verify.error, "The code could not be checked.")}</Alert>
          )}
          <Button type="submit" className="h-12 text-[14px]" disabled={!code.trim() || verify.isPending}>
            {verify.isPending ? "Checking..." : "Continue"}
          </Button>
        </form>
      )}

      {step === 2 && (
        <Form {...form}>
          <form onSubmit={form.handleSubmit((v) => create.mutate(v, {
            onError: (err) => fieldErrors(err).forEach((f) => form.setError(f.field, { message: f.message })),
          }))} className="flex flex-col gap-3.5" noValidate>
            <Heading title="Create the admin account">
              This first admin can create other admins, approve registrations and manage all users.
            </Heading>
            <FormField
              control={form.control}
              name="full_name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>Full name</FormLabel>
                  <FormControl>
                    <Input autoComplete="name" placeholder="Your full name" className="h-12" {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <div className="flex flex-wrap gap-3">
              <FormField
                control={form.control}
                name="email"
                render={({ field }) => (
                  <FormItem className="min-w-0 flex-[1_1_240px]">
                    <FormLabel>Email</FormLabel>
                    <FormControl>
                      <Input type="email" autoComplete="email" placeholder="admin@school.sch.id" className="h-12" {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="id_number"
                render={({ field }) => (
                  <FormItem className="min-w-0 flex-[1_1_200px]">
                    <FormLabel>Admin ID</FormLabel>
                    <FormControl>
                      <Input placeholder="Your school ID" className="h-12" {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
            <div className="flex flex-wrap gap-3">
              <FormField
                control={form.control}
                name="password"
                render={({ field }) => (
                  <FormItem className="min-w-0 flex-[1_1_240px]">
                    <FormLabel>Password</FormLabel>
                    <FormControl>
                      <Input type="password" autoComplete="new-password" placeholder="8+ characters, letters and digits" className="h-12" {...field} />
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
                      <Input type="password" autoComplete="new-password" placeholder="Repeat password" className="h-12" {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
            {create.error && fieldErrors(create.error).length === 0 && (
              <Alert variant="error">{getErrorMessage(create.error, "The admin account could not be created.")}</Alert>
            )}
            <div className="flex flex-wrap items-center gap-2">
              <Button type="button" variant="secondary" className="h-12" onClick={() => setStep(1)}>
                Back
              </Button>
              <Button type="submit" className="h-12 flex-[1_1_220px] text-[14px]" disabled={create.isPending}>
                {create.isPending ? "Creating..." : "Create admin account"}
              </Button>
            </div>
          </form>
        </Form>
      )}

      {step === 3 && (
        <div className="flex flex-col gap-4">
          <AuthIcon><Check /></AuthIcon>
          <Heading title="You are all set">
            The admin account is ready and this setup page is now locked. It cannot be opened again.
          </Heading>
          <div className="flex flex-col gap-2 rounded-md border border-border bg-card p-3 text-ink-body">
            <span className="font-semibold">Next steps after you sign in</span>
            <span>1. Add teachers and students from Users, or let them request an account.</span>
            <span>2. Approve registration requests as they arrive.</span>
          </div>
          <Button className="h-12 text-[14px]" onClick={() => router.push("/login")}>
            Go to sign in
          </Button>
        </div>
      )}
    </AuthShell>
  );
}

function Heading({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <h1 className="font-display text-[28px] leading-[1.05] font-bold tracking-[-0.02em] text-balance text-primary">
        {title}
      </h1>
      <p className="text-[14px] leading-normal text-muted-foreground">{children}</p>
    </div>
  );
}
