import { useId } from 'react';

/**
 * Precision 4-layer Machined Obsidian-Sapphire Optical Glass Keyway Emblem.
 * Pure inline SVG — matches the embedded PWA icons with crisp specular bevel,
 * top-left studio bloom, bottom-right sapphire caustic bounce, and floating white arch.
 */
export function KeywayMark({ className = 'h-8 w-8' }: { className?: string }) {
  const uid = useId().replace(/:/g, '');
  return (
    <span
      className={`kw-brand-badge inline-flex shrink-0 items-center justify-center overflow-hidden ${className}`}
      aria-hidden="true"
    >
      <svg viewBox="0 0 64 64" className="h-full w-full" fill="none">
        <defs>
          <linearGradient id={`${uid}-bg`} x1="12%" y1="0%" x2="88%" y2="100%">
            <stop offset="0%" stopColor="#2b3242" />
            <stop offset="100%" stopColor="#0b0e14" />
          </linearGradient>
          <radialGradient id={`${uid}-tl`} cx="24%" cy="10%" r="76%">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.34" />
            <stop offset="42%" stopColor="#93c5fd" stopOpacity="0.14" />
            <stop offset="100%" stopColor="#000000" stopOpacity="0.16" />
          </radialGradient>
          <radialGradient id={`${uid}-cb`} cx="84%" cy="92%" r="58%">
            <stop offset="0%" stopColor="#3b82f6" stopOpacity="0.48" />
            <stop offset="55%" stopColor="#3b82f6" stopOpacity="0.12" />
            <stop offset="100%" stopColor="#3b82f6" stopOpacity="0" />
          </radialGradient>
          <linearGradient id={`${uid}-sh`} x1="0%" y1="0%" x2="100%" y2="100%">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.18" />
            <stop offset="44%" stopColor="#ffffff" stopOpacity="0.03" />
            <stop offset="48%" stopColor="#ffffff" stopOpacity="0" />
            <stop offset="100%" stopColor="#ffffff" stopOpacity="0.06" />
          </linearGradient>
          <linearGradient id={`${uid}-rim`} x1="0%" y1="0%" x2="0%" y2="100%">
            <stop offset="0%" stopColor="#ffffff" stopOpacity="0.56" />
            <stop offset="30%" stopColor="#ffffff" stopOpacity="0.16" />
            <stop offset="100%" stopColor="#000000" stopOpacity="0.24" />
          </linearGradient>
          <linearGradient id={`${uid}-g`} x1="0%" y1="0%" x2="0%" y2="100%">
            <stop offset="0%" stopColor="#ffffff" />
            <stop offset="100%" stopColor="#e5ecf8" />
          </linearGradient>
        </defs>
        <rect width="64" height="64" rx="15" fill={`url(#${uid}-bg)`} />
        <rect width="64" height="64" rx="15" fill={`url(#${uid}-tl)`} />
        <rect width="64" height="64" rx="15" fill={`url(#${uid}-cb)`} />
        <rect width="64" height="64" rx="15" fill={`url(#${uid}-sh)`} />
        <rect
          x="1"
          y="1"
          width="62"
          height="62"
          rx="14"
          stroke={`url(#${uid}-rim)`}
          strokeWidth="1.5"
        />
        <path
          fill={`url(#${uid}-g)`}
          style={{ filter: 'drop-shadow(0 1.4px 1.6px rgba(0,0,0,0.38))' }}
          d="M17 48V29a15 15 0 0 1 30 0v19a2 2 0 0 1-2 2h-7.2a1.5 1.5 0 0 1-1.47-1.18l-1.9-11.5a6 6 0 1 0-4.86 0l-1.9 11.5A1.5 1.5 0 0 1 26.2 50H19a2 2 0 0 1-2-2Z"
        />
      </svg>
    </span>
  );
}
