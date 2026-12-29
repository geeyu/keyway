import React, { useCallback, useEffect, useRef, useState } from 'react';
import { useDrag } from '@use-gesture/react';
import { AnimatePresence, motion, useMotionValue, animate } from 'motion/react';
import { ChevronRight } from 'lucide-react';
import { triggerHaptic } from '../../lib/haptics';

export const IOS_SPRING = {
  type: 'spring' as const,
  stiffness: 420,
  damping: 38,
  mass: 0.9
};

export const IOS_SNAPPY = {
  type: 'spring' as const,
  stiffness: 520,
  damping: 36,
  mass: 0.75
};

interface PullToRefreshProps {
  onRefresh?: () => Promise<void> | void;
  children: React.ReactNode;
  className?: string;
  scrollRef?: React.RefObject<HTMLDivElement | null>;
}

export function PullToRefresh({ children, className = '', scrollRef }: PullToRefreshProps) {
  return (
    <div
      ref={scrollRef}
      className={`relative min-h-0 flex-1 overflow-y-auto kw-native-scroll ${className}`}
    >
      {children}
    </div>
  );
}

export interface SwipeAction {
  key: string;
  label: string;
  tone?: 'neutral' | 'primary' | 'warn' | 'danger' | 'ok';
  icon?: React.ReactNode;
  onAction: () => void;
}

interface SwipeActionRowProps {
  actions: SwipeAction[];
  children: React.ReactNode;
  onPress?: () => void;
  disabled?: boolean;
  className?: string;
}

const ACTION_TONE_CLASS: Record<NonNullable<SwipeAction['tone']>, string> = {
  neutral: 'bg-[var(--color-text-secondary)] text-[var(--color-text-on-accent)]',
  primary: 'bg-[var(--color-accent-primary)] text-[var(--color-text-on-accent)]',
  warn: 'bg-[var(--color-accent-warn)] text-[var(--color-text-on-accent)]',
  danger: 'bg-[var(--color-accent-danger)] text-[var(--color-text-on-accent)]',
  ok: 'bg-[var(--color-accent-ok)] text-[var(--color-text-on-accent)]'
};

export function SwipeActionRow({
  actions,
  children,
  onPress,
  disabled = false,
  className = ''
}: SwipeActionRowProps) {
  const x = useMotionValue(0);
  const [open, setOpen] = useState(false);
  const [revealed, setRevealed] = useState(false);
  const draggingRef = useRef(false);
  const actionWidth = 72;
  const maxReveal = actions.length * actionWidth;

  const close = useCallback(() => {
    setOpen(false);
    animate(x, 0, {
      ...IOS_SNAPPY,
      onComplete: () => setRevealed(false)
    });
  }, [x]);

  const rowRef = useRef<HTMLDivElement | null>(null);
  useDrag(
    ({ movement: [mx], velocity: [vx], active, first, last, tap }) => {
      if (disabled || actions.length === 0 || tap) return;
      if (first) draggingRef.current = true;
      const base = open ? -maxReveal : 0;
      const raw = base + mx;
      const clamped = Math.max(-maxReveal - 20, Math.min(12, raw));
      if (active) {
        if (clamped < -2 && !revealed) setRevealed(true);
        x.set(clamped);
      }
      if (last) {
        setTimeout(() => {
          draggingRef.current = false;
        }, 80);
        const shouldOpen = clamped < -maxReveal * 0.42 || (vx > 0.4 && mx < -18);
        if (shouldOpen) {
          if (!open) triggerHaptic('selection');
          setOpen(true);
          setRevealed(true);
          animate(x, -maxReveal, IOS_SNAPPY);
        } else {
          setOpen(false);
          animate(x, 0, {
            ...IOS_SNAPPY,
            onComplete: () => setRevealed(false)
          });
        }
      }
    },
    {
      target: rowRef,
      axis: 'x',
      filterTaps: true,
      threshold: 16,
      pointer: { touch: true, capture: false }
    }
  );

  return (
    <div className={`relative overflow-hidden ${className}`}>
      {actions.length > 0 && revealed && (
        <div
          className="absolute inset-y-0 right-0 flex items-stretch"
          aria-hidden={!open}
        >
          {actions.map((act) => (
            <button
              key={act.key}
              type="button"
              tabIndex={open ? 0 : -1}
              onClick={(e) => {
                e.stopPropagation();
                triggerHaptic(act.tone === 'danger' ? 'medium' : 'light');
                close();
                act.onAction();
              }}
              style={{ width: actionWidth }}
              className={`flex flex-col items-center justify-center gap-1 px-1 text-xs font-medium transition-opacity active:opacity-80 ${
                ACTION_TONE_CLASS[act.tone || 'neutral']
              }`}
            >
              {act.icon}
              <span className="leading-none">{act.label}</span>
            </button>
          ))}
        </div>
      )}

      <motion.div
        ref={rowRef}
        role={onPress ? 'button' : undefined}
        tabIndex={onPress ? 0 : undefined}
        style={{ x, touchAction: 'pan-y' }}
        onClick={(e) => {
          if (draggingRef.current) return;
          if ((e.target as HTMLElement).closest('button, a, input')) return;
          if (open) {
            close();
            return;
          }
          onPress?.();
        }}
        onKeyDown={(e) => {
          if (!onPress) return;
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onPress();
          }
        }}
        className={`relative z-10 cursor-pointer transition-colors active:bg-[var(--t-bg-subtle)] md:hover:bg-[var(--t-bg-canvas)] ${
          revealed ? 'bg-[var(--t-bg-surface)]' : 'bg-transparent'
        }`}
      >
        {children}
      </motion.div>
    </div>
  );
}

/**
 * Clean Vercel Geist Grouped Card Container (1px hairline border, tight 8px radius).
 */
export function InsetGroup({
  header,
  headerRight,
  footer,
  children,
  className = ''
}: {
  header?: React.ReactNode;
  headerRight?: React.ReactNode;
  footer?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <section className={`mb-5 ${className}`}>
      {(header || headerRight) && (
        <div className="mb-2 flex items-center justify-between gap-2 px-0.5">
          <div className="kw-text-meta font-medium text-[var(--color-text-secondary)]">
            {header}
          </div>
          {headerRight && (
            <div className="font-mono text-xs text-[var(--color-text-muted)] tabular">{headerRight}</div>
          )}
        </div>
      )}
      <div className="kw-ios-group overflow-hidden rounded-[var(--radius-lg)]">
        {children}
      </div>
      {footer && <div className="mt-2 px-0.5 text-xs text-[var(--color-text-muted)]">{footer}</div>}
    </section>
  );
}

export function InsetRow({
  lead,
  title,
  subtitle,
  badge,
  after,
  chevron = true,
  onClick,
  className = ''
}: {
  lead?: React.ReactNode;
  title: React.ReactNode;
  subtitle?: React.ReactNode;
  badge?: React.ReactNode;
  after?: React.ReactNode;
  chevron?: boolean;
  onClick?: () => void;
  className?: string;
}) {
  const interactive = Boolean(onClick);
  const Comp = interactive ? 'button' : 'div';
  return (
    <Comp
      type={interactive ? 'button' : undefined}
      onClick={
        interactive
          ? () => {
              triggerHaptic('selection');
              onClick?.();
            }
          : undefined
      }
      className={`flex min-h-14 w-full items-center gap-3 px-3.5 py-3 text-left transition-colors ${
        interactive ? 'cursor-pointer active:bg-[var(--color-bg-subtle)] md:hover:bg-[var(--color-bg-canvas)]' : ''
      } ${className}`}
    >
      {lead && <div className="shrink-0">{lead}</div>}
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5">
          <span className="truncate text-sm font-medium tracking-tight text-[var(--color-text-primary)]">
            {title}
          </span>
          {badge && <span className="shrink-0">{badge}</span>}
        </div>
        {subtitle && (
          <div className="mt-0.5 truncate text-xs leading-snug text-[var(--color-text-muted)]">
            {subtitle}
          </div>
        )}
      </div>
      {after && <div className="shrink-0 text-right">{after}</div>}
      {chevron && <ChevronRight className="h-4 w-4 shrink-0 text-[var(--t-text-muted)] opacity-60" strokeWidth={1.8} />}
    </Comp>
  );
}

export interface SegmentOption<T extends string> {
  value: T;
  label: React.ReactNode;
}

/**
 * Crisp Vercel Geist Segmented Filter Bar — explicit CSS padding & gap, zero overlap.
 */
export function SpringSegmented<T extends string>({
  options,
  value,
  onChange,
  className = '',
  buttonClassName = '',
  ariaLabel
}: {
  options: SegmentOption<T>[];
  value: T;
  onChange: (val: T) => void;
  layoutId?: string;
  className?: string;
  buttonClassName?: string;
  ariaLabel?: string;
}) {
  return (
    <div
      role="tablist"
      aria-label={ariaLabel}
      className={`kw-segmented no-scrollbar ${className}`}
    >
      {options.map((opt) => {
        const active = opt.value === value;
        return (
          <button
            key={opt.value}
            type="button"
            role="tab"
            aria-selected={active}
            data-active={active ? 'true' : 'false'}
            onClick={() => {
              if (!active) {
                triggerHaptic('selection');
                onChange(opt.value);
              }
            }}
            className={`kw-seg-btn ${buttonClassName}`}
          >
            {opt.label}
          </button>
        );
      })}
    </div>
  );
}

export function NativePushLayer({
  open,
  onBack,
  children,
  layerKey
}: {
  open: boolean;
  onBack: () => void;
  children: React.ReactNode;
  layerKey: string;
}) {
  const dragX = useMotionValue(0);
  const edgeActiveRef = useRef(false);

  useEffect(() => {
    if (!open) dragX.set(0);
  }, [open, dragX]);

  const layerRef = useRef<HTMLDivElement | null>(null);
  useDrag(
    ({ movement: [mx], velocity: [vx], xy: [cx], initial: [ix], active, first, last, cancel }) => {
      if (first) {
        if (ix > 40) {
          edgeActiveRef.current = false;
          cancel();
          return;
        }
        edgeActiveRef.current = true;
      }
      if (!edgeActiveRef.current) return;
      const clamped = Math.max(0, mx);
      if (active) {
        dragX.set(clamped);
      }
      if (last) {
        edgeActiveRef.current = false;
        const w = window.innerWidth || 390;
        if (clamped > w * 0.28 || (vx > 0.45 && cx > 60)) {
          triggerHaptic('selection');
          onBack();
        } else {
          animate(dragX, 0, IOS_SPRING);
        }
      }
    },
    {
      target: layerRef,
      axis: 'x',
      filterTaps: true,
      pointer: { touch: true, capture: false }
    }
  );

  return (
    <AnimatePresence>
      {open && (
        <>
          <motion.div
            key={`${layerKey}-scrim`}
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.16 }}
            className="pointer-events-none absolute inset-0 z-20 bg-black/10"
          />
          <motion.div
            key={layerKey}
            ref={layerRef}
            initial={{ x: '100%' }}
            animate={{ x: 0 }}
            exit={{ x: '100%' }}
            transition={IOS_SPRING}
            style={{ x: dragX, touchAction: 'pan-y' }}
            className="absolute inset-0 z-30 flex flex-col bg-[var(--color-bg-canvas)] shadow-lg"
          >
            {children}
          </motion.div>
        </>
      )}
    </AnimatePresence>
  );
}
