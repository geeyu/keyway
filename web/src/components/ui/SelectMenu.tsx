import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Check, ChevronDown } from 'lucide-react';
import { pushEscapeHandler } from '../../lib/escapeStack';
import { triggerHaptic } from '../../lib/haptics';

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
  maxWidth: number;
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

  const updatePosition = useCallback(() => {
    const el = btnRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    const spaceBelow = vh - rect.bottom - 12;
    const spaceAbove = rect.top - 12;
    const openUp = spaceBelow < 180 && spaceAbove > spaceBelow;
    const maxWidth = Math.max(160, vw - 16);
    const minWidth = Math.min(Math.max(rect.width, 176), maxWidth);

    const next: PopoverCoords = {
      minWidth,
      maxWidth,
      maxHeight: Math.min(264, Math.max(120, openUp ? spaceAbove : spaceBelow))
    };

    if (openUp) {
      next.bottom = vh - rect.top + 6;
    } else {
      next.top = rect.bottom + 6;
    }

    if (fullWidth && rect.width >= minWidth) {
      next.left = Math.max(8, Math.min(rect.left, vw - minWidth - 8));
    } else if (align === 'right' && rect.right >= minWidth + 8) {
      next.right = Math.max(8, vw - rect.right);
    } else {
      next.left = Math.max(8, Math.min(rect.left, vw - minWidth - 8));
    }

    setCoords(next);
  }, [align, fullWidth]);

  useLayoutEffect(() => {
    if (!open) return;
    updatePosition();
  }, [open, options.length, updatePosition]);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      const target = e.target as Node;
      if (btnRef.current?.contains(target) || menuRef.current?.contains(target)) return;
      setOpen(false);
    };
    const popEscape = pushEscapeHandler(() => {
      setOpen(false);
      btnRef.current?.focus({ preventScroll: true });
    });
    const onKeyNav = (e: KeyboardEvent) => {
      if (e.key === 'Tab') {
        setOpen(false);
        return;
      }
      if (!menuRef.current) return;
      if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp' && e.key !== 'Home' && e.key !== 'End') return;
      const items = Array.from(menuRef.current.querySelectorAll<HTMLButtonElement>('[role="option"]'));
      if (items.length === 0) return;
      e.preventDefault();
      const idx = items.findIndex((el) => el === document.activeElement);
      let nextIdx = 0;
      if (e.key === 'ArrowDown') nextIdx = idx < 0 ? 0 : (idx + 1) % items.length;
      else if (e.key === 'ArrowUp') nextIdx = idx <= 0 ? items.length - 1 : idx - 1;
      else if (e.key === 'Home') nextIdx = 0;
      else if (e.key === 'End') nextIdx = items.length - 1;
      items[nextIdx]?.focus();
    };
    const onRelayout = () => updatePosition();
    document.addEventListener('pointerdown', onDown);
    window.addEventListener('keydown', onKeyNav);
    window.addEventListener('resize', onRelayout);
    window.addEventListener('scroll', onRelayout, true);
    return () => {
      document.removeEventListener('pointerdown', onDown);
      window.removeEventListener('keydown', onKeyNav);
      popEscape();
      window.removeEventListener('resize', onRelayout);
      window.removeEventListener('scroll', onRelayout, true);
    };
  }, [open, updatePosition]);

  const heightCls =
    size === 'md'
      ? 'h-11 md:h-9 px-3.5 text-sm rounded-[var(--radius-sm)]'
      : 'h-11 md:h-9 px-3.5 kw-text-meta rounded-full';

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
          fullWidth ? 'w-full min-w-28' : 'min-w-28 max-w-52'
        } ${open ? 'border-[var(--color-border-strong)]' : ''}`}
      >
        <span className="truncate whitespace-nowrap text-left">{current ? current.label : placeholder}</span>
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
            data-kw-popover="true"
            style={{
              position: 'fixed',
              top: coords.top,
              bottom: coords.bottom,
              left: coords.left,
              right: coords.right,
              minWidth: coords.minWidth,
              maxWidth: coords.maxWidth,
              maxHeight: coords.maxHeight,
              zIndex: 90
            }}
            className="kw-popover kw-scroll-clean pointer-events-auto overflow-y-auto rounded-[var(--radius-md)] p-1"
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
                    btnRef.current?.focus({ preventScroll: true });
                  }}
                  className={`flex min-h-9 w-full cursor-pointer items-center justify-between gap-2.5 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-left kw-text-meta transition-colors ${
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
