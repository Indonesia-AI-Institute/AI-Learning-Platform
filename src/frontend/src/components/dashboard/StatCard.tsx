interface StatCardProps {
  title: string;
  value: string | number;
  description?: string;
}

// Label, big number, one-line note.
export function StatCard({ title, value, description }: StatCardProps) {
  return (
    <div className="flex flex-col gap-1 rounded-lg border border-border bg-card px-4 py-3.5">
      <span className="type-label">{title}</span>
      <span className="type-stat">{value}</span>
      {description && (
        <span className="text-xs text-muted-foreground">{description}</span>
      )}
    </div>
  );
}
