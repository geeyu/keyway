export function Sparkline({ history }: { history?: number[] }) {
  const slots = 10;
  const samples = Array.isArray(history) ? history.slice(-slots) : [];
  if (samples.length === 0) {
    return <span className="text-xs text-[var(--kw-text-3)]">—</span>;
  }
  const pad = Math.max(0, slots - samples.length);
  const maxMs = Math.max(10, ...samples);
  return (
    <span
      className="inline-flex h-5 items-end gap-0.5 rounded-full bg-[var(--kw-well)] px-2 py-1 align-middle"
      role="img"
      aria-label={`最近 ${samples.length} 次探活延迟趋势`}
    >
      {Array.from({ length: pad }).map((_, idx) => (
        <span
          key={`p-${idx}`}
          className="h-1 w-1 rounded-full bg-slate-900/12 dark:bg-white/14"
        />
      ))}
      {samples.map((v, i) => {
        if (v < 0) {
          return (
            <span
              key={i}
              title="离线"
              className="h-1.5 w-1 rounded-full bg-red-500/90"
            />
          );
        }
        const h = Math.max(5, Math.min(14, Math.round(5 + (v / maxMs) * 9)));
        return (
          <span
            key={i}
            title={v < 1 ? '<1 ms' : `${v} ms`}
            style={{ height: `${h}px` }}
            className="w-1 rounded-full bg-emerald-500/90 dark:bg-emerald-400"
          />
        );
      })}
    </span>
  );
}
