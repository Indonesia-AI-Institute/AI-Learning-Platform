"use client";

import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";

import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { classService } from "@/services/class.service";
import { getErrorMessage } from "@/lib/errors";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

import { ArrowLeft } from "lucide-react";

export default function CreateClassContent() {
  const router = useRouter();
  const queryClient = useQueryClient();

  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [startDate, setStartDate] = useState("");
  const [endDate, setEndDate] = useState("");
  const [error, setError] = useState<string | null>(null);

  const createMutation = useMutation({
    mutationFn: () =>
      classService.createClass({
        name: name.trim(),
        description: description.trim() || null,
        start_date: startDate,
        end_date: endDate,
      }),

    onSuccess: (cls) => {
      queryClient.invalidateQueries({
        queryKey: ["myClasses"],
      });

      router.push(`/classes/${cls.id}`);
    },

    onError: (err: unknown) => {
      setError(getErrorMessage(err, "Failed to create class."));
    },
  });

  const handleSubmit = () => {
    const trimmed = name.trim();
    if (trimmed.length < 3 || trimmed.length > 80) {
      setError("Name must be 3 to 80 characters.");
      return;
    }

    if (description.trim().length > 300) {
      setError("Description must be 300 characters or fewer.");
      return;
    }

    if (!startDate || !endDate) {
      setError("Choose the start and end dates.");
      return;
    }

    if (endDate < startDate) {
      setError("End date must be on or after the start date.");
      return;
    }

    setError(null);
    createMutation.mutate();
  };

  return (
    <DashboardLayout title="Create Class">
      <div className="max-w-md space-y-6">
        <Button
          variant="ghost"
          size="sm"
          onClick={() => router.back()}
          className="text-muted-foreground -ml-2"
        >
          <ArrowLeft className="w-4 h-4" />
          Back
        </Button>

        <div>
          <h2 className="text-2xl font-semibold">
            Create a class
          </h2>

          <p className="text-muted-foreground text-sm mt-1">
            Set up a new class for your students.
          </p>
        </div>

        <div className="space-y-4 border rounded-lg p-5">
          <div className="space-y-2">
            <Label htmlFor="name">
              Class name
            </Label>

            <Input
              id="name"
              placeholder="e.g. AI Fundamentals — Batch 1"
              maxLength={80}
              value={name}
              onChange={(e) =>
                setName(e.target.value)
              }
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="description">
              Description (optional)
            </Label>

            <Input
              id="description"
              placeholder="Brief description"
              value={description}
              maxLength={300}
              onChange={(e) =>
                setDescription(e.target.value)
              }
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-2">
              <Label htmlFor="start_date">Start date</Label>
              <Input id="start_date" type="date" value={startDate} onChange={(e) => setStartDate(e.target.value)} />
            </div>
            <div className="space-y-2">
              <Label htmlFor="end_date">End date</Label>
              <Input id="end_date" type="date" value={endDate} onChange={(e) => setEndDate(e.target.value)} />
            </div>
          </div>

          {error && (
            <p className="text-sm text-destructive">
              {error}
            </p>
          )}

          <Button
            className="w-full"
            onClick={handleSubmit}
            disabled={createMutation.isPending}
          >
            {createMutation.isPending
              ? "Creating..."
              : "Create class"}
          </Button>
        </div>
      </div>
    </DashboardLayout>
  );
}