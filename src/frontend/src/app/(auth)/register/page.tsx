import { LoginScreen } from "@/components/auth/LoginScreen";

// Registration is a request an admin approves: the same sign-in page, with
// the request dialog already open.
export default function RegisterPage() {
  return <LoginScreen requestOpen />;
}
