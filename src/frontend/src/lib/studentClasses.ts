import type { Class, ClassState } from "@/types/class.types";
import type { Task } from "@/types/task.types";

/** One tile on the student's My classes page (PRD S-3). */
export interface StudentClassTile {
  cls: Class;
  tasks: number;
  completed: number;
  open: number;
}

/** A class's task counts from the student's own task statuses. */
export function tileOf(cls: Class, tasks: Pick<Task, "my_status">[]): StudentClassTile {
  const completed = tasks.filter((t) => t.my_status === "completed").length;
  return { cls, tasks: tasks.length, completed, open: tasks.length - completed };
}

/** Search by class name, teacher or description, case ignored. */
export function matchesStudentClass(tile: StudentClassTile, term: string): boolean {
  const needle = term.trim().toLowerCase();
  if (!needle) return true;
  const { cls } = tile;
  return [cls.name, cls.owner?.full_name ?? "", cls.description ?? ""].some((v) => v.toLowerCase().includes(needle));
}

export type ClassFilter = "all" | ClassState;

export function countByState(tiles: StudentClassTile[]): Record<ClassFilter, number> {
  const n = (s: ClassState) => tiles.filter((t) => t.cls.state === s).length;
  return { all: tiles.length, upcoming: n("upcoming"), active: n("active"), ended: n("ended") };
}
