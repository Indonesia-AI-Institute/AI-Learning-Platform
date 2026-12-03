// Recharts props for the design system. Charts here are single-series: each
// bar is named by its axis label, so every bar takes the accent rather than
// a color per category. Grid and axes stay recessive; text uses text tokens.
export const chartTheme = {
  series: "var(--chart-1)",
  grid: "var(--border)",
  axisLine: { stroke: "var(--border)" },
  tick: { fontSize: 11, fill: "var(--muted-foreground)" },
  tooltip: {
    contentStyle: {
      background: "var(--card)",
      border: "1px solid var(--border)",
      borderRadius: 8,
      fontSize: 12,
      color: "var(--foreground)",
    },
    labelStyle: { color: "var(--foreground)", fontWeight: 600 },
    itemStyle: { color: "var(--ink-body)" },
    cursor: { fill: "var(--muted)" },
  },
} as const;
