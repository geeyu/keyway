import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Check, ChevronDown } from 'lucide-react';
import { triggerHaptic } from '../lib/haptics';

export interface SelectOption<T extends string = string> {
  value: T;
  label: string;
  hint?: string;
}

interface SelectMenuProps<T extends string = string> {
  value: T;
  onChange: (val: T) => void;
  options: SelectOption<T>[];
  ariaLabel: string;
  placeholder?: string;
  align?: 'left' | 'right';
  size?: 'sm' | 'md';
  fullWidth?: boolean;
  className?: string;
}

interface PopoverCoords {
  top?: number;
  bottom?: number;
  left?: number;
  right?: number;
  minWidth: number;
  maxHeight: number;
}

/**
 * Tactile Native Popover Select Menu — replaces raw browser HTML <select> boxes
 * with a DTCG-token button + portaled floating listbox popover.
 */
export function SelectMenu<T extends string = string>({
  value,
  onChange,
  options,
  ariaLabel,
  placeholder = '请选择',
  align = 'left',
  size = 'sm',
  fullWidth = false,
  className = ''
}: SelectMenuProps<T>) {
  const [open, setOpen] = useState(false);
  const [coords, setCoords] = useState<PopoverCoords | null>(null);
  const btnRef = useRef<HTMLButtonElement | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);
  const listId = useId();

  const current = options.find((o) => o.value === value);

  const updatePosition = () => {
    const el = btnRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    const spaceBelow = vh - rect.bottom - 12;
    const spaceAbove = rect.top - 12;
    const openUp = spaceBelow < 180 && spaceAbove > spaceBelow;
    const minWidth = fullWidth ? rect.width : Math.max(rect.width, 176);

    const next: PopoverCoords = {
      minWidth,
      maxHeight: Math.min(264, Math.max(120, openUp ? spaceAbove : spaceBelow))
    };

    if (openUp) {
      next.bottom = vh - rect.top + 6;
    } else {
      next.top = rect.bottom + 6;
    }

    if (fullWidth) {
      next.left = rect.left;
    } else if (align === 'right') {
      next.right = Math.max(8, vw - rect.right);
    } else {
      next.left = Math.max(8, Math.min(rect.left, vw - minWidth - 8));
    }

    setCoords(next);
  };

  useLayoutEffect(() => {
    if (!open) return;
    updatePosition();
  }, [open, options.length, align, fullWidth]);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (btnRef.current?.contains(target) || menuRef.current?.contains(target)) return;
      setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        setOpen(false);
      }
    };
    const onRelayout = () => updatePosition();
    document.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey);
    window.addEventListener('resize', onRelayout);
    window.addEventListener('scroll', onRelayout, true);
    return () => {
      document.removeEventListener('mousedown', onDown);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('resize', onRelayout);
      window.removeEventListener('scroll', onRelayout, true);
    };
  }, [open]);

  const heightCls =
    size === 'md'
      ? 'h-11 md:h-9 px-3.5 text-sm rounded-[var(--radius-sm)]'
      : 'h-11 md:h-9 px-3.5 text-[var(--font-size-meta)] rounded-full';

  return (
    <div className={`relative ${fullWidth ? 'w-full' : 'inline-block'} ${className}`}>
      <button
        ref={btnRef}
        type="button"
        aria-label={ariaLabel}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={listId}
        onClick={() => {
          triggerHaptic('selection');
          setOpen((v) => !v);
        }}
        className={`kw-btn-sec justify-between gap-2 ${heightCls} ${
          fullWidth ? 'w-full' : 'min-w-28 max-w-52'
        } ${open ? 'border-[var(--color-border-strong)]' : ''}`}
      >
        <span className="truncate text-left">{current ? current.label : placeholder}</span>
        <ChevronDown
          className={`h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)] transition-transform duration-150 ${
            open ? 'rotate-180' : ''
          }`}
        />
      </button>

      {open &&
        coords &&
        createPortal(
          <div
            ref={menuRef}
            id={listId}
            role="listbox"
            aria-label={ariaLabel}
            style={{
              position: 'fixed',
              top: coords.top,
              bottom: coords.bottom,
              left: coords.left,
              right: coords.right,
              minWidth: coords.minWidth,
              maxHeight: coords.maxHeight,
              zIndex: 90
            }}
            className="kw-popover kw-scroll-clean overflow-y-auto rounded-[var(--radius-md)] p-1"
          >
            {options.map((opt) => {
              const active = opt.value === value;
              return (
                <button
                  key={opt.value || '__empty'}
                  type="button"
                  role="option"
                  aria-selected={active}
                  onClick={() => {
                    triggerHaptic('selection');
                    onChange(opt.value);
                    setOpen(false);
                  }}
                  className={`flex min-h-9 w-full cursor-pointer items-center justify-between gap-2.5 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-left text-[var(--font-size-meta)] transition-colors ${
                    active
                      ? 'bg-[var(--color-bg-subtle)] font-semibold text-[var(--color-text-primary)]'
                      : 'font-normal text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-canvas)] hover:text-[var(--color-text-primary)]'
                  }`}
                >
                  <span className="min-w-0 flex-1 truncate">
                    <span>{opt.label}</span>
                    {opt.hint && (
                      <span className="ml-1.5 font-mono text-xs text-[var(--color-text-muted)]">
                        {opt.hint}
                      </span>
                    )}
                  </span>
                  {active && (
                    <Check className="h-3.5 w-3.5 shrink-0 text-[var(--color-accent-primary)]" strokeWidth={2.2} />
                  )}
                </button>
              );
            })}
          </div>,
          document.body
        )}
    </div>
  );
}
