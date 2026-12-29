import { GlassSheet } from './GlassSheet';
import { useOverlayActions, useOverlayState } from '../../lib/store';

export function ConfirmSheet() {
  const { confirmState } = useOverlayState();
  const { closeConfirm } = useOverlayActions();
  const open = Boolean(confirmState?.open);

  return (
    <GlassSheet
      open={open}
      onOpenChange={(v) => {
        if (!v) closeConfirm(false);
      }}
      title={confirmState?.title || '确认操作'}
      maxWidthClass="max-w-[var(--kw-modal-w-sm)]"
      nested
    >
      <p className="text-sm leading-relaxed text-[var(--t-text-secondary)]">{confirmState?.message}</p>
      <div className="mt-5 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <button
          type="button"
          onClick={() => closeConfirm(false)}
          className="kw-btn-sec h-9 px-4 text-sm"
        >
          取消
        </button>
        <button
          type="button"
          onClick={() => closeConfirm(true)}
          className={
            confirmState?.danger
              ? 'inline-flex h-9 items-center justify-center rounded-[var(--radius-sm)] bg-[var(--t-danger)] px-4 text-sm font-medium text-white transition-opacity hover:opacity-90 active:scale-98'
              : 'kw-btn-primary h-9 px-4 text-sm'
          }
        >
          {confirmState?.confirmLabel || '确认'}
        </button>
      </div>
    </GlassSheet>
  );
}
