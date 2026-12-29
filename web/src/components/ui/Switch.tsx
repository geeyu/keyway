interface SwitchProps {
  checked: boolean;
  onChange: () => void;
  disabled?: boolean;
  ariaLabel?: string;
  stopPropagation?: boolean;
}

export function Switch({ checked, onChange, disabled, ariaLabel, stopPropagation }: SwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={ariaLabel}
      disabled={disabled}
      onClick={(e) => {
        if (stopPropagation) e.stopPropagation();
        onChange();
      }}
      className={`relative inline-flex h-6 w-11 shrink-0 cursor-pointer items-center rounded-full border transition-colors duration-150 disabled:cursor-not-allowed disabled:opacity-45 ${
        checked
          ? 'border-transparent bg-[var(--t-ink-bg)]'
          : 'border-[var(--t-border-control)] bg-[var(--t-bg-subtle)]'
      }`}
    >
      <span
        className={`pointer-events-none block h-4 w-4 rounded-full transition-transform duration-150 ${
          checked
            ? 'translate-x-5 bg-[var(--t-ink-fg)]'
            : 'translate-x-1 bg-[var(--t-text-muted)]'
        }`}
      />
    </button>
  );
}
