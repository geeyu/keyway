import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Preloader } from '../components/Spinner';
import {
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  FileText,
  Folder,
  Layers,
  Search,
  Share2,
  X
} from 'lucide-react';
import { toast } from 'sonner';
import { GlassIconTile } from '../components/ServiceAvatar';
import { triggerHaptic } from '../lib/haptics';
import {
  InsetGroup,
  InsetRow,
  NativePushLayer,
  PullToRefresh,
  SpringSegmented,
  SwipeActionRow,
  type SwipeAction
} from '../components/native/NativePrimitives';
import type { NativeModuleProps } from './types';

interface ReportMeta {
  id: string;
  title?: string;
  summary?: string;
  status?: string;
  tags?: string[];
  updatedAt?: string;
  stages?: Record<string, number>;
}

interface ReportItem {
  name: string;
  title: string;
  broken?: boolean;
  mtime: number;
  size: number;
  kind: 'file' | 'dir';
  meta?: ReportMeta;
}

type KindFilter = 'all' | 'structured' | 'file' | 'dir';

const PAGE_STEP = 40;

function fmtSize(n: number): string {
  if (!n || n <= 0) return '';
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

function fmtDate(sec: number): string {
  if (!sec) return '';
  const d = new Date(sec * 1000);
  if (isNaN(d.getTime())) return '';
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  const hh = String(d.getHours()).padStart(2, '0');
  const mi = String(d.getMinutes()).padStart(2, '0');
  return `${d.getFullYear()}-${mm}-${dd} ${hh}:${mi}`;
}

function itemCategory(it: ReportItem): Exclude<KindFilter, 'all'> {
  if (it.kind === 'dir' && it.meta) return 'structured';
  return it.kind === 'dir' ? 'dir' : 'file';
}

function itemPath(it: ReportItem): string {
  const encoded = encodeURIComponent(it.name);
  return it.kind === 'dir' ? `/${encoded}/` : `/${encoded}`;
}

export function ReportsNativeView({
  basePath,
  reloadTick,
  backSignal,
  onNavChange,
  onRequestShare
}: NativeModuleProps) {
  const [items, setItems] = useState<ReportItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [kind, setKind] = useState<KindFilter>('all');
  const [limit, setLimit] = useState(PAGE_STEP);
  const [readingName, setReadingName] = useState<string | null>(null);
  const [frameLoaded, setFrameLoaded] = useState(false);

  const lastBackRef = useRef(backSignal);

  const fetchItems = useCallback(async () => {
    try {
      const res = await fetch(`${basePath}/api/items`);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = (await res.json()) as ReportItem[];
      setItems(Array.isArray(data) ? data : []);
      setError(null);
    } catch (e: any) {
      setError(e.message || '加载失败');
      toast.error(`读取报告列表失败：${e.message}`);
    } finally {
      setLoading(false);
    }
  }, [basePath]);

  useEffect(() => {
    void fetchItems();
  }, [fetchItems]);

  useEffect(() => {
    if (reloadTick > 0) void fetchItems();
  }, [reloadTick, fetchItems]);

  useEffect(() => {
    if (backSignal !== lastBackRef.current) {
      lastBackRef.current = backSignal;
      if (readingName) setReadingName(null);
    }
  }, [backSignal, readingName]);

  const validItems = useMemo(() => items.filter((it) => !it.broken), [items]);
  const structuredCount = useMemo(
    () => validItems.filter((it) => itemCategory(it) === 'structured').length,
    [validItems]
  );

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return items.filter((it) => {
      if (it.broken && !q) return false;
      if (kind !== 'all' && itemCategory(it) !== kind) return false;
      if (!q) return true;
      const hay = `${it.title} ${it.name} ${(it.meta?.tags || []).join(' ')} ${it.meta?.summary || ''}`.toLowerCase();
      return hay.includes(q);
    });
  }, [items, query, kind]);

  const visible = useMemo(() => filtered.slice(0, limit), [filtered, limit]);
  const currentIndex = useMemo(
    () => (readingName ? filtered.findIndex((it) => it.name === readingName) : -1),
    [filtered, readingName]
  );
  const readingItem = currentIndex >= 0 ? filtered[currentIndex] : null;

  useEffect(() => {
    if (readingItem) {
      onNavChange({
        subTitle: readingItem.title || readingItem.name,
        canBack: true,
        backLabel: '报告列表',
        currentPath: itemPath(readingItem)
      });
    } else {
      onNavChange({
        subTitle: `${validItems.length} 份报告`,
        canBack: false,
        currentPath: ''
      });
    }
  }, [readingItem, validItems.length, onNavChange]);

  const openItem = (it: ReportItem) => {
    if (it.broken) {
      triggerHaptic('error');
      toast.error('该软链已失效');
      return;
    }
    triggerHaptic('selection');
    setFrameLoaded(false);
    setReadingName(it.name);
  };

  const frameUrl = useMemo(() => {
    if (!readingItem) return 'about:blank';
    const rel = itemPath(readingItem);
    const isStruct = itemCategory(readingItem) === 'structured';
    return `${basePath}${rel}${isStruct ? '?embed=1' : ''}`;
  }, [basePath, readingItem]);

  return (
    <div className="relative flex min-h-0 flex-1 flex-col overflow-hidden bg-[var(--t-bg-canvas)]">
      {/* Level 1: Searchable Grouped Report List */}
      <PullToRefresh onRefresh={fetchItems}>
        <div className="mx-auto w-full max-w-[var(--size-container-max)] px-4 pt-3 pb-8 lg:px-6 lg:pt-5">
          {/* Search + Spring Segmented Filter */}
          <div className="mb-3.5 flex flex-col gap-2.5 sm:flex-row sm:items-center sm:justify-between">
            <div className="relative flex-1 sm:max-w-sm">
              <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--t-text-muted)]" />
              <input
                type="search"
                enterKeyHint="search"
                value={query}
                onChange={(e) => {
                  setQuery(e.target.value);
                  setLimit(PAGE_STEP);
                }}
                placeholder="搜索报告标题、标签或文件名…"
                className="kw-search-input pr-14 pl-8.5"
              />
              {query ? (
                <button
                  type="button"
                  onClick={() => setQuery('')}
                  aria-label="清空搜索"
                  className="kw-btn-ghost absolute top-1/2 right-1.5 h-6 w-6 -translate-y-1/2"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              ) : (
                <span className="pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2 rounded-[var(--radius-xs)] bg-[var(--t-bg-subtle)] px-1.5 py-0.5 font-mono text-xs text-[var(--t-text-muted)] tabular">
                  {filtered.length}
                </span>
              )}
            </div>

            <SpringSegmented<KindFilter>
              layoutId="reports-kind-filter"
              value={kind}
              onChange={(v) => {
                setKind(v);
                setLimit(PAGE_STEP);
              }}
              ariaLabel="报告分类"
              options={[
                { value: 'all', label: `全部 ${validItems.length}` },
                { value: 'structured', label: `结构化 ${structuredCount}` },
                { value: 'file', label: 'HTML' },
                { value: 'dir', label: '目录' }
              ]}
            />
          </div>

          {loading ? (
            <div className="flex items-center justify-center gap-2 py-12 text-sm text-[var(--t-text-muted)]">
              <Preloader className="h-4 w-4" />
              <span>读取报告索引…</span>
            </div>
          ) : error ? (
            <div className="rounded-[var(--radius-md)] border border-red-200 bg-[var(--t-danger-soft)] p-4 text-sm text-[var(--t-danger)]">
              加载失败：{error}
            </div>
          ) : visible.length === 0 ? (
            <div className="kw-surface rounded-[var(--radius-md)] py-12 text-center text-sm text-[var(--t-text-muted)]">
              没有匹配的报告
            </div>
          ) : (
            <>
              <InsetGroup
                header="报告列表"
                headerRight={`显示 ${visible.length} / ${filtered.length} · 左滑分享`}
              >
                {visible.map((it) => {
                  const cat = itemCategory(it);
                  const rel = itemPath(it);
                  const swipeActions: SwipeAction[] = [
                    {
                      key: 'share',
                      label: '分享',
                      tone: 'primary',
                      icon: <Share2 className="h-4 w-4" />,
                      onAction: () => onRequestShare(rel, it.title || it.name)
                    },
                    {
                      key: 'ext',
                      label: '新标签',
                      tone: 'neutral',
                      icon: <ExternalLink className="h-4 w-4" />,
                      onAction: () => window.open(`${basePath}${rel}`, '_blank', 'noopener,noreferrer')
                    }
                  ];

                  return (
                    <SwipeActionRow
                      key={it.name}
                      actions={swipeActions}
                      onPress={() => openItem(it)}
                    >
                      <InsetRow
                        lead={
                          <GlassIconTile
                            icon={cat === 'structured' ? Layers : cat === 'dir' ? Folder : FileText}
                            tone={cat === 'structured' ? 'violet' : cat === 'dir' ? 'amber' : 'sapphire'}
                            variant="jewel"
                            size="md"
                          />
                        }
                        title={it.title || it.name}
                        badge={
                          cat === 'structured' ? (
                            <span className="shrink-0 rounded-full bg-violet-500/[0.11] px-2 py-0.5 text-xs font-semibold text-violet-700">
                              结构化
                            </span>
                          ) : null
                        }
                        subtitle={
                          <span className="font-mono text-xs tabular">
                            {[fmtDate(it.mtime), fmtSize(it.size)].filter(Boolean).join(' · ')}
                          </span>
                        }
                      />
                    </SwipeActionRow>
                  );
                })}
              </InsetGroup>

              {visible.length < filtered.length && (
                <div className="flex justify-center pt-1">
                  <button
                    type="button"
                    onClick={() => {
                      triggerHaptic('selection');
                      setLimit((prev) => prev + PAGE_STEP);
                    }}
                    className="kw-btn-sec h-9 px-5 text-[var(--font-size-meta)]"
                  >
                    加载更多（剩余 {filtered.length - visible.length} 份）
                  </button>
                </div>
              )}
            </>
          )}
        </div>
      </PullToRefresh>

      {/* Level 2: Pushed Immersive Report Reader */}
      <NativePushLayer
        open={Boolean(readingItem)}
        onBack={() => setReadingName(null)}
        layerKey={`report-reader-${readingName || 'none'}`}
      >
        {readingItem && (
          <div className="flex min-h-0 flex-1 flex-col bg-[var(--t-bg-surface)]">
            {/* Compact Reader Action Bar */}
            <div className="flex shrink-0 items-center justify-between gap-2 border-b border-[var(--t-border-subtle)] bg-white/92 px-3 py-2 backdrop-blur-md">
              <div className="kw-surface flex h-8 items-center gap-0.5 rounded-[var(--radius-sm)] px-1">
                <button
                  type="button"
                  disabled={currentIndex <= 0}
                  onClick={() => {
                    if (currentIndex > 0) openItem(filtered[currentIndex - 1]);
                  }}
                  aria-label="上一份报告"
                  className="kw-btn-ghost h-6 w-7 disabled:opacity-35"
                >
                  <ChevronLeft className="h-4 w-4" />
                </button>
                <span className="px-1.5 font-mono text-xs font-medium text-[var(--t-text-secondary)] tabular">
                  {currentIndex + 1}/{filtered.length}
                </span>
                <button
                  type="button"
                  disabled={currentIndex < 0 || currentIndex >= filtered.length - 1}
                  onClick={() => {
                    if (currentIndex >= 0 && currentIndex < filtered.length - 1) {
                      openItem(filtered[currentIndex + 1]);
                    }
                  }}
                  aria-label="下一份报告"
                  className="kw-btn-ghost h-6 w-7 disabled:opacity-35"
                >
                  <ChevronRight className="h-4 w-4" />
                </button>
              </div>

              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => {
                    triggerHaptic('light');
                    onRequestShare(itemPath(readingItem), readingItem.title || readingItem.name);
                  }}
                  className="kw-btn-primary h-8 px-3 text-[var(--font-size-meta)]"
                >
                  <Share2 className="h-3.5 w-3.5" />
                  <span>分享此页</span>
                </button>
                <a
                  href={`${basePath}${itemPath(readingItem)}`}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="kw-btn-sec hidden h-8 px-3 text-[var(--font-size-meta)] sm:inline-flex"
                >
                  <ExternalLink className="h-3.5 w-3.5" />
                  <span>新标签</span>
                </a>
              </div>
            </div>

            {/* Report Content Stage */}
            <div className="relative min-h-0 flex-1 bg-[var(--t-bg-surface)]">
              {!frameLoaded && (
                <div className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center gap-2 bg-[var(--t-bg-surface)] text-[var(--font-size-meta)] text-[var(--t-text-muted)]">
                  <Preloader className="h-4 w-4" />
                  <span>正在载入报告…</span>
                </div>
              )}
              <iframe
                key={frameUrl}
                src={frameUrl}
                title={readingItem.title || readingItem.name}
                onLoad={() => setFrameLoaded(true)}
                className="block h-full w-full border-0 bg-white"
              />
            </div>
          </div>
        )}
      </NativePushLayer>
    </div>
  );
}
