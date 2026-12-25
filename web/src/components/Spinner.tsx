import { Loader2 } from 'lucide-react';

export function Preloader({ className = 'h-4 w-4' }: { className?: string }) {
  return <Loader2 className={`animate-spin text-[var(--t-text-muted)] ${className}`} aria-hidden="true" />;
}
