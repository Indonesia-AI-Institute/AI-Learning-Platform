"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useParams, useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { classService } from "@/services/class.service";
import { getErrorMessage } from "@/lib/errors";
import { Class } from "@/types/class.types";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ArrowLeft, AlertCircle } from "lucide-react";

// Split from the page component so its form fields can initialize their
// state directly from the already-loaded `cls` prop (a lazy useState
// initializer) instead of syncing it in via a useEffect — the effect
// version triggers an extra render every time the query resolves.
function EditClassForm({ cls }: { cls: Class }) {
  const { classId } = useParams<{ classId: string }>();
  const router = useRouter();
  const queryClient = useQueryClient();

  const [name, setName] = useState(cls.name ?? "");
  const [description, setDescription] = useState(cls.description ?? "");
  const [startDate, setStartDate] = useState(cls.start_date);
  const [endDate, setEndDate] = useState(cls.end_date);
  const [nameError, setNameError] = useState("");
  const [formError, setFormError] = useState("");

  const updateMutation = useMutation({
    mutationFn: () =>
      classService.updateClass(classId, {
        name: name.trim(),
        description: description.trim() || null,
        start_date: startDate,
        end_date: endDate,
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["class", classId] });
      queryClient.invalidateQueries({ queryKey: ["myClasses"] });
      router.push(`/classes/${classId}`);
    },
    onError: (err: unknown) => {
      setFormError(getErrorMessage(err, "Failed to update class. Please try again."));
    },
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setFormError("");
    setNameError("");

    const trimmed = name.trim();
    if (trimmed.length < 3 || trimmed.length > 80) {
      setNameError("Name must be 3 to 80 characters.");
      return;
    }
    if (description.trim().length > 300) {
      setFormError("Description must be 300 characters or fewer.");
      return;
    }
    if (!startDate || !endDate || endDate < startDate) {
      setFormError("End date must be on or after the start date.");
      return;
    }

    updateMutation.mutate();
  };

  return (
    <DashboardLayout title={`Edit: ${cls.name}`}>
      <div className="max-w-2xl space-y-6">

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
          <h2 className="text-2xl font-semibold">Edit Class</h2>
          <p className="text-sm text-muted-foreground mt-1">
            Update class details and dates
          </p>
        </div>

        <form onSubmit={handleSubmit} className="space-y-5 border rounded-lg p-6">

          <div className="space-y-2">
            <Label htmlFor="name">
              Class Name <span className="text-destructive">*</span>
            </Label>
            <Input
              id="name"
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                if (e.target.value.trim()) setNameError("");
              }}
              placeholder="Enter class name"
              maxLength={80}
              className={nameError ? "border-destructive focus-visible:ring-destructive" : ""}
            />
            {nameError && (
              <p className="text-xs text-destructive flex items-center gap-1">
                <AlertCircle className="w-3 h-3" />
                {nameError}
              </p>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="description">Description</Label>
            <textarea
              id="description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Class description (optional)"
              maxLength={300}
              className="w-full border rounded-md p-3 text-sm resize-none focus:outline-none focus:ring-2 focus:ring-ring min-h-[100px]"
              rows={4}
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

          {formError && (
            <div className="flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2">
              <AlertCircle className="w-4 h-4 text-destructive shrink-0 mt-0.5" />
              <p className="text-sm text-destructive">{formError}</p>
            </div>
          )}

          <div className="flex gap-3 pt-2">
            <Button type="submit" disabled={updateMutation.isPending}>
              {updateMutation.isPending ? (
                <span className="flex items-center gap-2">
                  <span className="w-4 h-4 border-2 border-current border-t-transparent rounded-full animate-spin" />
                  Saving...
                </span>
              ) : (
                "Save changes"
              )}
            </Button>
            <Button
              type="button"
              variant="secondary"
              onClick={() => router.back()}
              disabled={updateMutation.isPending}
            >
              Cancel
            </Button>
          </div>

        </form>
      </div>
    </DashboardLayout>
  );
}

export default function EditClassPage() {
  const { classId } = useParams<{ classId: string }>();

  const { data: cls, isLoading } = useQuery({
    queryKey: ["class", classId],
    queryFn: () => classService.getClassDetail(classId),
  });

  if (isLoading) {
    return (
      <DashboardLayout title="Edit Class">
        <div className="flex items-center gap-2 py-8">
          <div className="w-5 h-5 border-2 border-primary border-t-transparent rounded-full animate-spin" />
          <p className="text-muted-foreground text-sm">Loading...</p>
        </div>
      </DashboardLayout>
    );
  }

  if (!cls) {
    return (
      <DashboardLayout title="Edit Class">
        <p className="text-muted-foreground text-sm py-8">Class not found.</p>
      </DashboardLayout>
    );
  }

  return <EditClassForm key={cls.id} cls={cls} />;
}
