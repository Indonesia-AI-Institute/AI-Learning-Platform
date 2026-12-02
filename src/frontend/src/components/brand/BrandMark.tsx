import { cn } from "@/lib/utils";

// The product logo: two chat bubbles on the accent square, and the name.
export function BrandMark({ className }: { className?: string }) {
  return (
    <div className={cn("flex items-center gap-2", className)}>
      <svg width="36" height="36" viewBox="0 0 36 36" fill="none" aria-hidden="true">
        <rect width="36" height="36" rx="9" className="fill-primary" />
        <path
          d="M9 11.5C9 10.67 9.67 10 10.5 10H20.5C21.33 10 22 10.67 22 11.5V17.5C22 18.33 21.33 19 20.5 19H15L11.5 22V19H10.5C9.67 19 9 18.33 9 17.5V11.5Z"
          fill="#FFFFFF"
        />
        <path
          d="M24 15H25.5C26.33 15 27 15.67 27 16.5V22.5C27 23.33 26.33 24 25.5 24H24.5V27L21 24H16.5C15.67 24 15 23.33 15 22.5V21.5"
          stroke="#FFFFFF"
          strokeWidth="1.8"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
      <span className="font-display text-base font-bold tracking-[-0.01em]">AI Learning</span>
    </div>
  );
}
