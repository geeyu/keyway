import type { ReactNode } from 'react';
import { Sparkles } from 'lucide-react';
import { AnimatePresence, motion } from 'motion/react';
import { GlassIconTile } from '../../components/service/ServiceAvatar';
import { ICON_CATEGORIES, VECTOR_PRESETS, type IconCategoryKey } from '../../lib/icons';

export function EditorChip({
  active,
  onClick,
  children
}: {
  active: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`inline-flex h-7 shrink-0 cursor-pointer items-center gap-1 whitespace-nowrap rounded-[var(--radius-sm)] border px-3 text-xs font-medium transition-colors ${
        active
          ? 'border-[var(--color-accent-primary)] bg-[var(--color-accent-primary)] text-[var(--color-text-on-accent)]'
          : 'border-[var(--t-border-control)] bg-[var(--color-bg-surface)] text-[var(--t-text-secondary)] hover:border-[var(--t-border-strong)] hover:text-[var(--t-text-primary)]'
      }`}
    >
      {children}
    </button>
  );
}

export function IconPickerPanel({
  open,
  iconVal,
  iconCat,
  onSelectIcon,
  onSelectCategory,
  onClose
}: {
  open: boolean;
  iconVal: string;
  iconCat: IconCategoryKey;
  onSelectIcon: (val: string) => void;
  onSelectCategory: (cat: IconCategoryKey) => void;
  onClose: () => void;
}) {
  return (
    <AnimatePresence initial={false}>
      {open && (
        <motion.div
          initial={{ opacity: 0, height: 0 }}
          animate={{ opacity: 1, height: 'auto' }}
          exit={{ opacity: 0, height: 0 }}
          transition={{ duration: 0.16, ease: [0.2, 0, 0, 1] }}
          className="overflow-hidden"
        >
          <div className="space-y-3 rounded-[var(--radius-md)] border border-[var(--color-border-subtle)] bg-[var(--color-bg-canvas)] p-3.5">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-1.5">
                <EditorChip active={iconVal === ''} onClick={() => onSelectIcon('')}>
                  <Sparkles className="mr-1 inline h-3 w-3" />
                  自动匹配
                </EditorChip>
                <EditorChip active={iconVal === 'none'} onClick={() => onSelectIcon('none')}>
                  首字母
                </EditorChip>
              </div>
              <button
                type="button"
                onClick={onClose}
                className="kw-btn-ghost h-7 rounded-full px-2.5 text-xs text-[var(--color-text-primary)]"
              >
                完成
              </button>
            </div>

            {/* Single-row scrollable category pills */}
            <div className="kw-scroll-mask-x no-scrollbar flex flex-nowrap items-center gap-1.5 overflow-x-auto pr-5">
              {ICON_CATEGORIES.map((cat) => {
                const active = iconCat === cat.key;
                return (
                  <button
                    key={cat.key}
                    type="button"
                    onClick={() => onSelectCategory(cat.key)}
                    className={`h-7 shrink-0 cursor-pointer rounded-full border px-2.5 text-xs font-medium transition-colors ${
                      active
                        ? 'border-[var(--color-accent-primary)] bg-[var(--color-bg-surface)] font-semibold text-[var(--color-accent-primary)] shadow-[var(--shadow-sm)]'
                        : 'border-transparent bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-surface)]'
                    }`}
                  >
                    {cat.label}
                  </button>
                );
              })}
            </div>

            <div className="kw-scroll-clean grid max-h-52 grid-cols-6 gap-2 overflow-y-auto pr-0.5">
              {VECTOR_PRESETS.filter((p) => iconCat === 'all' || p.category === iconCat).map(
                ({ key, label, examples, Icon, tone }) => {
                  const val = `preset:${key}`;
                  const active = iconVal === val;
                  return (
                    <button
                      key={key}
                      type="button"
                      title={`${label}（${examples}）`}
                      aria-label={label}
                      onClick={() => {
                        onSelectIcon(val);
                        onClose();
                      }}
                      className={`flex h-12 cursor-pointer flex-col items-center justify-center rounded-[var(--radius-sm)] border transition-colors ${
                        active
                          ? 'border-[var(--color-accent-primary)] bg-[var(--color-accent-primary-soft)] ring-2 ring-[var(--color-accent-primary)]/25'
                          : 'border-transparent bg-[var(--color-bg-surface)] hover:border-[var(--color-border-control)]'
                      }`}
                    >
                      <GlassIconTile presetKey={key} icon={Icon} tone={tone} variant="jewel" size="sm" className="h-9 w-9" />
                    </button>
                  );
                }
              )}
            </div>
          </div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
