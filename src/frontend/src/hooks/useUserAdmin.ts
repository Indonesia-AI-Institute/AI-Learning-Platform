"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { adminService, type StatusAction } from "@/services/admin.service";
import type { CreateUserRequest, EditUserRequest } from "@/types/admin.types";
import type { UserRole } from "@/types/auth.types";

// The admin's account actions. Each one changes both the user lists and the
// counts, so all of them refresh both — and the detail header of a single
// account, which repeats the same status, role and totals.
export function useUserAdmin() {
  const queryClient = useQueryClient();
  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ["adminUsers"] });
    queryClient.invalidateQueries({ queryKey: ["adminSummary"] });
    queryClient.invalidateQueries({ queryKey: ["adminUser"] });
    queryClient.invalidateQueries({ queryKey: ["adminDashboard"] });
  };

  const changeStatus = useMutation({
    mutationFn: ({ userId, action }: { userId: string; action: StatusAction }) =>
      adminService.changeStatus(userId, action),
    onSettled: refresh,
  });

  // Approval with the role the admin confirmed or changed. A role change
  // can be refused with a 409 naming what to fix, as on the detail page.
  const approve = useMutation({
    mutationFn: ({ userId, role }: { userId: string; role?: UserRole }) =>
      adminService.approve(userId, role),
    onSettled: refresh,
  });

  const resetPassword = useMutation({
    mutationFn: (userId: string) => adminService.resetPassword(userId),
    onSettled: refresh,
  });

  // A role change can be refused with a 409 whose message names what to
  // fix first, so call sites read it off the error rather than reporting a
  // failure of their own.
  const changeRole = useMutation({
    mutationFn: ({ userId, role }: { userId: string; role: UserRole }) =>
      adminService.changeRole(userId, role),
    onSuccess: refresh,
  });

  const editUser = useMutation({
    mutationFn: ({ userId, data }: { userId: string; data: EditUserRequest }) => adminService.editUser(userId, data),
    onSuccess: refresh,
  });

  const createUser = useMutation({
    mutationFn: (data: CreateUserRequest) => adminService.createUser(data),
    onSuccess: refresh,
  });

  // A dry run of a CSV import: it creates nothing, so there is nothing to
  // refresh afterwards.
  const validateImport = useMutation({
    mutationFn: (csv: string) => adminService.validateImport(csv),
  });

  // The real CSV import. It refreshes on settle rather than on success
  // because the API does not roll back: a request that fails partway can
  // still have created accounts, and the lists must show them.
  const importUsers = useMutation({
    mutationFn: (csv: string) => adminService.commitImport(csv),
    onSettled: refresh,
  });

  return { changeStatus, approve, resetPassword, changeRole, createUser, editUser, validateImport, importUsers };
}
