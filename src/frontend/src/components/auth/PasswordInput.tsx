"use client";

import { useState } from "react";
import { Eye, EyeOff } from "lucide-react";

import { Input } from "@/components/ui/input";
import { FormControl } from "@/components/ui/form";
import { cn } from "@/lib/utils";

// A password field with a show/hide toggle. FormControl wraps only the
// input, never the wrapper div (frontend Critical Rule 5).
export function PasswordInput({
  className,
  ...props
}: Omit<React.ComponentProps<"input">, "type">) {
  const [visible, setVisible] = useState(false);
  return (
    <div className="relative">
      <FormControl>
        <Input type={visible ? "text" : "password"} className={cn("pr-12", className)} {...props} />
      </FormControl>
      <button
        type="button"
        onClick={() => setVisible(!visible)}
        aria-label={visible ? "Hide password" : "Show password"}
        className="absolute top-1/2 right-1 flex h-8 w-10 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground transition-colors hover:text-foreground"
      >
        {visible ? <EyeOff className="size-5" /> : <Eye className="size-5" />}
      </button>
    </div>
  );
}
