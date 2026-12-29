import React, { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Drawer } from 'vaul';
import { X } from 'lucide-react';
import { pushEscapeHandler } from '../../lib/escapeStack';
import { triggerHaptic } from '../../lib/haptics';

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled]):not([tabindex="-1"])',
  'input:not([disabled]):not([type="hidden"]):not([tabindex="-1"])',
  'select:not([disabled]):not([tabindex="-1"])',
  'textarea:not([disabled]):not([tabindex="-1"])',
  '[tabindex]:not([tabindex="-1"])'
].join(', ');

function getVisibleFocusable(root: HTMLElement): HTMLElement[] {
  return Array.from(root.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter((el) => {
    if (el.getAttribute('aria-hidden') === 'true') return false;
    if (el.getClientRects().length === 0) return false;
    const style = window.getComputedStyle(el);
    return style.display !== 'none' && style.visibility !== 'hidden';
  });
}

interface GlassSheetProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title?: React.ReactNode;
  subtitle?: React.ReactNode;
  lead?: React.ReactNode;
  footer?: React.ReactNode;
  children: React.ReactNode;
  maxWidthClass?: string;
  hideHeader?: boolean;
  nested?: boolean;
}

let desktopScrollLockCount = 0;

export function acquireDesktopScrollLock() {
  if (typeof document === 'undefined') return () => {};
  desktopScrollLockCount += 1;
  if (desktopScrollLockCount === 1) {
    document.documentElement.style.overflowY = 'hidden';
  }
  let released = false;
  return () => {
    if (released) return;
    released = true;
    desktopScrollLockCount = Math.max(0, desktopScrollLockCount - 1);
    if (desktopScrollLockCount === 0) {
      document.documentElement.style.overflowY = '';
    }
  };
}

function useIsDesktop(): boolean {
  const [isDesktop, setIsDesktop] = useState(() =>
    typeof window !== 'undefined' ? window.matchMedia('(min-width: 768px)').matches : true
  );
  useEffect(() => {
    const mq = window.matchMedia('(min-width: 768px)');
    const onChange = (e: MediaQueryListEvent) => setIsDesktop(e.matches);
    setIsDesktop(mq.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);
  return isDesktop;
}

/**
 * Responsive Keyway Modal / Mobile Bottom Sheet:
 * - Desktop (>= 768px): Centered narrow-tall modal with semantic backdrop close button.
 * - Mobile (< 768px): Native swipe-to-dismiss Vaul drawer with >=44px close button.
 */
export function GlassSheet({
  open,
  onOpenChange,
  title,
  subtitle,
  lead,
  footer,
  children,
  maxWidthClass = 'max-w-[var(--kw-modal-w-lg)]',
  hideHeader = false,
  nested = false
}: GlassSheetProps) {
  const isDesktop = useIsDesktop();
  const dialogRef = useRef<HTMLDivElement | null>(null);
  const panelRef = useRef<HTMLDivElement | null>(null);
  const previousFocusRef = useRef<HTMLElement | null>(null);
  const onOpenChangeRef = useRef(onOpenChange);
  onOpenChangeRef.current = onOpenChange;

  const handleOpenChange = (next: boolean) => {
    triggerHaptic('selection');
    onOpenChangeRef.current(next);
  };

  useEffect(() => {
    if (!isDesktop || !open) return;
    previousFocusRef.current = document.activeElement as HTMLElement | null;
    const releaseScrollLock = acquireDesktopScrollLock();
    const popEscape = pushEscapeHandler(() => handleOpenChange(false));

    const rafId = window.requestAnimationFrame(() => {
      const panel = panelRef.current;
      if (!panel) return;
      if (panel.contains(document.activeElement)) return;
      const autoEl = panel.querySelector<HTMLElement>('[data-autofocus]');
      if (autoEl) {
        autoEl.focus({ preventScroll: true });
        return;
      }
      const firstInput = panel.querySelector<HTMLElement>(
        'input:not([disabled]):not([type="hidden"]), textarea:not([disabled]), select:not([disabled])'
      );
      if (firstInput) {
        firstInput.focus({ preventScroll: true });
      } else {
        panel.focus({ preventScroll: true });
      }
    });

    const onTab = (e: KeyboardEvent) => {
      if (e.key !== 'Tab') return;
      const dialog = dialogRef.current;
      const panel = panelRef.current;
      if (!dialog || !panel) return;
      const dialogs = document.querySelectorAll('[role="dialog"]');
      if (dialogs.length > 0 && dialogs[dialogs.length - 1] !== dialog) return;
      const focusables = getVisibleFocusable(panel);
      if (focusables.length === 0) {
        e.preventDefault();
        panel.focus({ preventScroll: true });
        return;
      }
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const active = document.activeElement as HTMLElement | null;
      if (e.shiftKey) {
        if (!active || active === first || !panel.contains(active)) {
          e.preventDefault();
          last.focus();
        }
      } else if (!active || active === last || !panel.contains(active)) {
        e.preventDefault();
        first.focus();
      }
    };
    window.addEventListener('keydown', onTab);

    return () => {
      window.cancelAnimationFrame(rafId);
      window.removeEventListener('keydown', onTab);
      popEscape();
      releaseScrollLock();
      const prev = previousFocusRef.current;
      previousFocusRef.current = null;
      if (prev && prev.isConnected) {
        window.requestAnimationFrame(() => {
          const remainingDialogs = document.querySelectorAll('[role="dialog"]');
          const topDialog =
            remainingDialogs.length > 0 ? remainingDialogs[remainingDialogs.length - 1] : null;
          if ((!topDialog || topDialog.contains(prev)) && prev.isConnected) {
            prev.focus({ preventScroll: true });
          }
        });
      }
    };
  }, [isDesktop, open]);

  if (isDesktop) {
    if (!open) return null;
    return createPortal(
      <div
        ref={dialogRef}
        className="fixed inset-0 z-50 flex items-center justify-center p-6"
        role="dialog"
        aria-modal="true"
        aria-label={typeof title === 'string' ? title : '对话框'}
      >
        <button
          type="button"
          tabIndex={-1}
          aria-label="关闭对话框"
          className="kw-scrim fixed inset-0 cursor-default border-0 p-0"
          onClick={() => handleOpenChange(false)}
        />
        <div
          ref={panelRef}
          tabIndex={-1}
          className={`kw-overlay relative z-10 flex max-h-screen w-full flex-col overflow-hidden rounded-[var(--radius-lg)] focus:outline-none ${maxWidthClass}`}
          style={{ maxHeight: '85vh' }}
        >
          {!hideHeader && (
            <div className="flex shrink-0 items-center justify-between gap-3 border-b border-[var(--color-border-subtle)] px-5 py-4">
              <div className="flex min-w-0 flex-1 items-center gap-3">
                {lead}
                <div className="min-w-0 flex-1">
                  <h2 className="truncate text-base font-semibold tracking-tight text-[var(--color-text-primary)]">
                    {title || '详情'}
                  </h2>
                  {subtitle && (
                    <p className="mt-0.5 line-clamp-2 kw-text-meta text-[var(--color-text-muted)]">
                      {subtitle}
                    </p>
                  )}
                </div>
              </div>
              <button
                type="button"
                onClick={() => handleOpenChange(false)}
                aria-label="关闭"
                className="kw-btn-ghost h-8 w-8 shrink-0 rounded-full"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
          )}

          <div className="relative flex min-h-0 flex-auto flex-col">
            <div className="kw-scroll-clean min-h-0 flex-auto overflow-y-auto overscroll-contain px-5 pt-4 pb-8">
              {children}
            </div>
            {footer && (
              <div
                aria-hidden="true"
                className="kw-sheet-fade pointer-events-none absolute inset-x-0 bottom-0 h-6"
              />
            )}
          </div>

          {footer && (
            <div className="shrink-0 border-t border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)] px-5 py-3.5">
              {footer}
            </div>
          )}
        </div>
      </div>,
      document.body
    );
  }

  const Root = nested ? Drawer.NestedRoot : Drawer.Root;

  return (
    <Root open={open} onOpenChange={handleOpenChange} shouldScaleBackground={false}>
      <Drawer.Portal>
        <Drawer.Overlay className="kw-scrim fixed inset-0 z-50" />
        <Drawer.Content
          onPointerDownOutside={(e) => {
            if ((e.target as HTMLElement | null)?.closest?.('[data-kw-popover="true"]')) {
              e.preventDefault();
            }
          }}
          onInteractOutside={(e) => {
            if ((e.target as HTMLElement | null)?.closest?.('[data-kw-popover="true"]')) {
              e.preventDefault();
            }
          }}
          className={`kw-overlay fixed inset-x-0 bottom-0 z-50 mx-auto flex w-full flex-col overflow-hidden rounded-t-[var(--radius-lg)] ${maxWidthClass}`}
          style={{ maxHeight: '90dvh' }}
        >
          <div className="flex shrink-0 justify-center pt-2.5 pb-1">
            <div className="h-1 w-9 rounded-full bg-[var(--color-border-control)]" />
          </div>

          {!hideHeader && (
            <div className="flex shrink-0 items-center justify-between gap-3 border-b border-[var(--color-border-subtle)] px-5 py-3">
              <div className="flex min-w-0 flex-1 items-center gap-3">
                {lead}
                <div className="min-w-0 flex-1">
                  <Drawer.Title className="truncate text-base font-semibold tracking-tight text-[var(--color-text-primary)]">
                    {title || '详情'}
                  </Drawer.Title>
                  {subtitle && (
                    <Drawer.Description className="mt-0.5 line-clamp-2 kw-text-meta text-[var(--color-text-muted)]">
                      {subtitle}
                    </Drawer.Description>
                  )}
                </div>
              </div>
              <button
                type="button"
                onClick={() => handleOpenChange(false)}
                aria-label="关闭"
                className="kw-btn-ghost h-11 w-11 shrink-0 rounded-full"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
          )}

          {hideHeader && (
            <Drawer.Title className="sr-only">{typeof title === 'string' ? title : '菜单'}</Drawer.Title>
          )}

          <div className="relative flex min-h-0 flex-auto flex-col">
            <div
              data-vaul-no-drag=""
              className="kw-scroll-clean min-h-0 flex-auto overflow-y-auto overscroll-contain px-5 pt-4"
              style={{ paddingBottom: footer ? '28px' : 'calc(24px + env(safe-area-inset-bottom, 0px))' }}
            >
              {children}
            </div>
            {footer && (
              <div
                aria-hidden="true"
                className="kw-sheet-fade pointer-events-none absolute inset-x-0 bottom-0 h-6"
              />
            )}
          </div>

          {footer && (
            <div
              className="shrink-0 border-t border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)] px-5 pt-3"
              style={{ paddingBottom: 'calc(14px + env(safe-area-inset-bottom, 0px))' }}
            >
              {footer}
            </div>
          )}
        </Drawer.Content>
      </Drawer.Portal>
    </Root>
  );
}
