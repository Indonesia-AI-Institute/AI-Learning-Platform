import { cn } from "@/lib/utils";

interface StatCardProps {
  title: string;
  value: string | number;
  description?: string;
  valueClassName?: string;
}

// Label, big number, one-line note.
export function StatCard({ title, value, description, valueClassName }: StatCardProps) {
  return (
    <div className="flex flex-col gap-1 rounded-lg border border-border bg-card px-4 py-3.5">
      <span className="type-label">{title}</span>
      <span className={cn("type-stat tabular-nums", valueClassName)}>{value}</span>
      {description && (
        <span className="text-xs text-muted-foreground">{description}</span>
      )}
    </div>
  );
}
