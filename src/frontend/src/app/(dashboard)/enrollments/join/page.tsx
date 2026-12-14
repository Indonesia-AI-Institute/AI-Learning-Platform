"use client";

import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { catalogService } from "@/services/catalog.service";
import { getErrorMessage } from "@/lib/errors";
import { normalizeInviteCode } from "@/lib/catalog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ArrowLeft } from "lucide-react";

// PRD SS-1: one message for a code that is wrong, unknown or expired.
const BAD_CODE = "This code is not valid. Ask your teacher for a new one.";

export default function JoinClassPage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);

  const enrollMutation = useMutation({
    mutationFn: (value: string) => catalogService.joinWithCode(value),
    // PRD SS-1: a valid code opens the class, also one already joined.
    onSuccess: (enrollment) => {
      queryClient.invalidateQueries({ queryKey: ["myEnrollments"] });
      queryClient.invalidateQueries({ queryKey: ["enrolledClasses"] });
      router.push(`/classes/${enrollment.class_id}`);
    },
    onError: (err: unknown) => {
      setError(getErrorMessage(err, BAD_CODE));
    },
  });

  const handleSubmit = () => {
    if (!code.trim()) {
      setError("Enter the invitation code from your teacher.");
      return;
    }
    const value = normalizeInviteCode(code);
    if (!value) {
      setError(BAD_CODE);
      return;
    }
    setError(null);
    enrollMutation.mutate(value);
  };

  return (
    <DashboardLayout title="Join a Class">
      <div className="max-w-md space-y-6">

        {/* Back */}
        <Button
          variant="ghost"
          size="sm"
          onClick={() => router.push("/classes")}
          className="text-muted-foreground -ml-2"
        >
          <ArrowLeft className="w-4 h-4" />
          Back to classes
        </Button>

        <div>
          <h2 className="text-2xl font-semibold">Join a class</h2>
          <p className="text-muted-foreground text-sm mt-1">
            Enter the 8-character code your teacher gave you.
          </p>
        </div>

        <div className="space-y-4 border rounded-lg p-5">
          <div className="space-y-2">
            <Label htmlFor="class-id">Invitation code</Label>
            <Input
              id="class-id"
              placeholder="ABCD2345"
              autoComplete="off"
              maxLength={12}
              className="font-mono tracking-wider"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && handleSubmit()}
            />
          </div>

          {error && (
            <p className="text-sm text-destructive">{error}</p>
          )}

          <Button
            className="w-full"
            onClick={handleSubmit}
            disabled={enrollMutation.isPending}
          >
            {enrollMutation.isPending ? "Joining..." : "Join class"}
          </Button>
        </div>

      </div>
    </DashboardLayout>
  );
}