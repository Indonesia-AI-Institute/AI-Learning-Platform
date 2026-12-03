"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { adminService, type StatusAction } from "@/services/admin.service";
import type { CreateUserRequest } from "@/types/admin.types";

// The admin's account actions. Each one changes both the user lists and the
// counts, so all of them refresh both.
export function useUserAdmin() {
  const queryClient = useQueryClient();
  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ["adminUsers"] });
    queryClient.invalidateQueries({ queryKey: ["adminSummary"] });
  };

  const changeStatus = useMutation({
    mutationFn: ({ userId, action }: { userId: string; action: StatusAction }) =>
      adminService.changeStatus(userId, action),
    onSettled: refresh,
  });

  const resetPassword = useMutation({
    mutationFn: (userId: string) => adminService.resetPassword(userId),
    onSettled: refresh,
  });

  const createUser = useMutation({
    mutationFn: (data: CreateUserRequest) => adminService.createUser(data),
    onSuccess: refresh,
  });

  return { changeStatus, resetPassword, createUser };
}
