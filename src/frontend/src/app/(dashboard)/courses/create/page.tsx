"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { DashboardLayout } from "@/components/layout/DashboardLayout";
import { courseService } from "@/services/course.service";
import { getErrorMessage } from "@/lib/errors";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";
import { ArrowLeft } from "lucide-react";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { isAdmin } from "@/lib/roles";
import { adminService } from "@/services/admin.service";

export default function CreateCoursePage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [error, setError] = useState<string | null>(null);
  const { user } = useCurrentUser();
  // An admin creates a course on behalf of an active teacher.
  const forTeacher = isAdmin(user);
  const [teacherId, setTeacherId] = useState("");
  const { data: teachers } = useQuery({
    queryKey: ["adminUsers", { role: "teacher", status: "active" }],
    queryFn: () => adminService.listUsers({ role: "teacher", status: "active" }),
    enabled: forTeacher,
  });

  const createMutation = useMutation({
    mutationFn: () =>
      courseService.createCourse({
        title,
        description: description || undefined,
        ...(forTeacher ? { teacher_id: teacherId } : {}),
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["myCourses"] });
      router.push("/courses");
    },
    onError: (err: unknown) => {
      setError(getErrorMessage(err, "Failed to create course."));
    },
  });

  const handleSubmit = () => {
    if (!title.trim()) { setError("Course title is required."); return; }
    if (forTeacher && !teacherId) { setError("Choose the teacher who runs this course."); return; }
    setError(null);
    createMutation.mutate();
  };

  return (
    <DashboardLayout title="Create Course">
      <div className="max-w-md space-y-6">

        <Button
          variant="ghost"
          size="sm"
          onClick={() => router.push("/courses")}
          className="text-muted-foreground -ml-2"
        >
          <ArrowLeft className="w-4 h-4" />
          Back to courses
        </Button>

        <div>
          <h2 className="text-2xl font-semibold">Create a course</h2>
          <p className="text-muted-foreground text-sm mt-1">
            A course contains tasks for your students.
          </p>
        </div>

        <div className="space-y-4 border rounded-lg p-5">
          <div className="space-y-2">
            <Label htmlFor="title">Course title</Label>
            <Input
              id="title"
              placeholder="e.g. Introduction to AI"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
          </div>

          {forTeacher && (
            <div className="space-y-2">
              <Label htmlFor="teacher">Teacher</Label>
              <Select value={teacherId} onValueChange={setTeacherId}>
                <SelectTrigger id="teacher" className="w-full">
                  <SelectValue placeholder={teachers?.length === 0 ? "No active teachers yet" : "Choose a teacher"} />
                </SelectTrigger>
                <SelectContent>
                  {teachers?.map((t) => (
                    <SelectItem key={t.id} value={t.id}>
                      {t.full_name} · {t.email}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          )}

          <div className="space-y-2">
            <Label htmlFor="description">Description (optional)</Label>
            <Input
              id="description"
              placeholder="What will students learn?"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>

          {error && <p className="text-sm text-destructive">{error}</p>}

          <Button
            className="w-full"
            onClick={handleSubmit}
            disabled={createMutation.isPending}
          >
            {createMutation.isPending ? "Creating..." : "Create course"}
          </Button>
        </div>

      </div>
    </DashboardLayout>
  );
}