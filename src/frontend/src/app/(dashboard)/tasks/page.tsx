import { redirect } from "next/navigation";

// Tasks live in their class (D-030 Q-4): teachers on the class detail's
// Tasks tab, students on their class page.
export default function TasksPage() {
  redirect("/classes");
}
