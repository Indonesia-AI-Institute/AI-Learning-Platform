"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { authService } from "@/services/auth.service";
import { accountCodePath, getAccountCode } from "@/lib/errors";
import { nextFromLocation } from "@/lib/returnTo";
import { LoginRequest, RegisterRequest } from "@/types/auth.types";

export function useAuth() {
  const router = useRouter();
  const queryClient = useQueryClient();

  const loginMutation = useMutation({
    mutationFn: (data: LoginRequest) => authService.login(data),
    onSuccess: (token) => {
      queryClient.invalidateQueries({ queryKey: ["currentUser"] });
      // An account an admin created or reset must get a password only its
      // owner knows before anything else works.
      // PRD p.35: a signed-out user goes back to the page they were on.
      const next = nextFromLocation(window.location.search);
      if (token.must_change_password) {
        router.push(next ? `/set-password?next=${encodeURIComponent(next)}` : "/set-password");
      } else {
        router.push(next ?? "/dashboard");
      }
      router.refresh();
    },
    onError: (error) => {
      // Right password, but the account is pending, rejected or suspended:
      // its own page explains what happens next.
      const code = getAccountCode(error);
      if (code) router.push(accountCodePath(code));
    },
  });

  // A registration only requests an account: no session starts, so the
  // caller shows the "request sent" state instead of navigating.
  const registerMutation = useMutation({
    mutationFn: (data: RegisterRequest) => authService.register(data),
  });

  const logoutMutation = useMutation({
    mutationFn: () => authService.logout(),
    onSuccess: () => {
      queryClient.clear();
      router.push("/login");
      router.refresh();
    },
  });

  return {
    login: loginMutation.mutate,
    register: registerMutation.mutate,
    resetRegister: registerMutation.reset,
    logout: logoutMutation.mutate,

    isLoginLoading: loginMutation.isPending,
    isRegisterLoading: registerMutation.isPending,
    isLogoutLoading: logoutMutation.isPending,

    // An account-status error is answered by navigating, not by a message.
    loginError: getAccountCode(loginMutation.error) ? null : loginMutation.error,
    registerError: registerMutation.error,
  };
}
