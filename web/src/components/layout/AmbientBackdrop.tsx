/**
 * Luminous Optical Studio Backdrop — quiet, static multi-source cool light field
 * that gives frosted glass cards, sidebars, topbars, and pills authentic light refraction.
 */
export function AmbientBackdrop() {
  return (
    <div
      aria-hidden="true"
      className="kw-ambient-canvas pointer-events-none fixed inset-0 z-0"
    />
  );
}
