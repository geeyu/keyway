import type { MoodKey } from '../lib/types';

export const MOOD_OPTIONS: { key: MoodKey; label: string; lightSwatch: string; darkSwatch: string }[] = [
  { key: 'mist', label: '光学瓷白', lightSwatch: '#edf2f8', darkSwatch: '#0b0c0f' }
];

/**
 * Luminous Optical Studio Backdrop — quiet, static multi-source cool light field
 * that gives frosted glass cards, sidebars, topbars, and pills authentic light refraction.
 */
export function AmbientBackdrop(_props: { mood?: MoodKey; isDark?: boolean; paused?: boolean }) {
  return (
    <div
      aria-hidden="true"
      className="kw-ambient-canvas pointer-events-none fixed inset-0 z-0"
    />
  );
}
