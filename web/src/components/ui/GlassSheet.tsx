import React, { useEffect, useState } from 'react';
import { createPortal } from 'react-dom';
import { Drawer } from 'vaul';
import { X } from 'lucide-react';
import { triggerHaptic } from '../../lib/haptics';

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

  const handleOpenChange = (next: boolean) => {
    triggerHaptic('selection');
    onOpenChange(next);
  };

  useEffect(() => {
    if (!isDesktop || !open) return;
    const releaseScrollLock = acquireDesktopScrollLock();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation();
        handleOpenChange(false);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('keydown', onKey);
      releaseScrollLock();
    };
  }, [isDesktop, open]);

  if (isDesktop) {
    if (!open) return null;
    return createPortal(
      <div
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
          className={`kw-overlay relative z-10 flex max-h-screen w-full flex-col overflow-hidden rounded-[var(--radius-lg)] ${maxWidthClass}`}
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

          <div className="relative flex min-h-0 flex-1 flex-col">
            <div className="kw-scroll-clean flex-1 overflow-y-auto overscroll-contain px-5 pt-4 pb-8">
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

          <div className="relative flex min-h-0 flex-1 flex-col">
            <div
              data-vaul-no-drag=""
              className="kw-scroll-clean flex-1 overflow-y-auto overscroll-contain px-5 pt-4"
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
