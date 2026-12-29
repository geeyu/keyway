import { lazy, Suspense, useEffect, useState, type ReactNode } from 'react';
import { MotionConfig } from 'motion/react';
import { Toaster } from 'sonner';
import { AmbientBackdrop } from './components/layout/AmbientBackdrop';
import { AppWorkspaceView } from './views/AppWorkspaceView';
import { DesktopSidebar } from './components/layout/DesktopSidebar';
import { MobileHeader } from './components/layout/MobileHeader';
import { MobileTabBar } from './components/layout/MobileTabBar';
import { TopBar } from './components/layout/TopBar';
import { KeywayProvider, useNavigation, useOverlayState } from './lib/store';
import { AppsView } from './views/AppsView';

// Route-level lazy loading for secondary tabs
const SharesView = lazy(() => import('./views/SharesView').then((m) => ({ default: m.SharesView })));
const PulseView = lazy(() => import('./views/PulseView').then((m) => ({ default: m.PulseView })));
const LogsView = lazy(() => import('./views/LogsView').then((m) => ({ default: m.LogsView })));
const MeView = lazy(() => import('./views/MeView').then((m) => ({ default: m.MeView })));

// On-demand lazy loading for off-screen modals & sheets (zero cost on first paint)
const CommandPalette = lazy(() =>
  import('./components/layout/CommandPalette').then((m) => ({ default: m.CommandPalette }))
);
const ConfirmSheet = lazy(() =>
  import('./components/ui/ConfirmSheet').then((m) => ({ default: m.ConfirmSheet }))
);
const InstallPWASheet = lazy(() =>
  import('./sheets/InstallPWASheet').then((m) => ({ default: m.InstallPWASheet }))
);
const PushSheet = lazy(() =>
  import('./sheets/PushSheet').then((m) => ({ default: m.PushSheet }))
);
const ServiceActionSheet = lazy(() =>
  import('./sheets/ServiceActionSheet').then((m) => ({ default: m.ServiceActionSheet }))
);
const ServiceDetailSheet = lazy(() =>
  import('./sheets/ServiceDetailSheet').then((m) => ({ default: m.ServiceDetailSheet }))
);
const ServiceEditorSheet = lazy(() =>
  import('./sheets/ServiceEditorSheet').then((m) => ({ default: m.ServiceEditorSheet }))
);
const ShareSheet = lazy(() =>
  import('./sheets/ShareSheet').then((m) => ({ default: m.ShareSheet }))
);

/**
 * Defers downloading and mounting a lazy overlay until its first open, then keeps
 * it mounted so Vaul / Framer Motion close animations finish cleanly without flicker.
 */
function LazyMount({ active, children }: { active: boolean; children: ReactNode }) {
  const [mounted, setMounted] = useState(active);
  useEffect(() => {
    if (active && !mounted) setMounted(true);
  }, [active, mounted]);
  if (!mounted) return null;
  return <Suspense fallback={null}>{children}</Suspense>;
}

function GlobalOverlays({
  pushOpen,
  setPushOpen
}: {
  pushOpen: boolean;
  setPushOpen: (v: boolean) => void;
}) {
  const {
    cmdOpen,
    editorState,
    actionSvc,
    detailSvc,
    shareCreatorState,
    installOpen,
    confirmState
  } = useOverlayState();

  return (
    <>
      <LazyMount active={cmdOpen}>
        <CommandPalette />
      </LazyMount>
      <LazyMount active={Boolean(actionSvc)}>
        <ServiceActionSheet />
      </LazyMount>
      <LazyMount active={Boolean(detailSvc)}>
        <ServiceDetailSheet />
      </LazyMount>
      <LazyMount active={editorState.open}>
        <ServiceEditorSheet />
      </LazyMount>
      <LazyMount active={shareCreatorState.open}>
        <ShareSheet />
      </LazyMount>
      <LazyMount active={pushOpen}>
        <PushSheet open={pushOpen} onOpenChange={setPushOpen} />
      </LazyMount>
      <LazyMount active={installOpen}>
        <InstallPWASheet />
      </LazyMount>
      <LazyMount active={Boolean(confirmState?.open)}>
        <ConfirmSheet />
      </LazyMount>
    </>
  );
}

function ViewSkeleton() {
  return (
    <div
      className="mx-auto w-full max-w-[var(--size-container-max)] space-y-4 px-4 py-4 lg:px-0"
      aria-label="正在加载页面"
    >
      <div className="flex items-center justify-between border-b border-[var(--color-border-subtle)] pb-3">
        <div className="h-6 w-28 rounded-[var(--radius-sm)] bg-[var(--color-bg-subtle)]" />
        <div className="h-8 w-20 rounded-[var(--radius-sm)] bg-[var(--color-bg-subtle)]" />
      </div>
      <div className="kw-surface divide-y divide-[var(--color-border-subtle)] overflow-hidden rounded-[var(--radius-lg)]">
        {[0, 1, 2, 3].map((n) => (
          <div key={n} className="flex items-center gap-3 px-4 py-3.5">
            <div className="h-9 w-9 rounded-[var(--radius-md)] bg-[var(--color-bg-subtle)]" />
            <div className="flex-1 space-y-1.5">
              <div className="h-3.5 w-36 rounded bg-[var(--color-bg-subtle)]" />
              <div className="h-3 w-52 rounded bg-[var(--color-bg-subtle)]" />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

function KeywayShell() {
  const { tab, activeServiceId, workspaceFocused } = useNavigation();
  const [pushOpen, setPushOpen] = useState(false);
  const [railExpanded, setRailExpanded] = useState(false);

  const inApp = Boolean(activeServiceId);
  const hideSidebar = inApp && workspaceFocused;
  const sidebarCompact = inApp && !railExpanded;

  const padLeftClass = hideSidebar
    ? 'lg:pl-0'
    : sidebarCompact
      ? 'lg:pl-[var(--size-rail)]'
      : 'lg:pl-[var(--size-sidebar)]';

  return (
    <MotionConfig reducedMotion="user">
      <div className="fixed inset-0 flex flex-col overflow-hidden bg-[var(--color-bg-canvas)] text-[var(--color-text-primary)] lg:static lg:inset-auto lg:min-h-dvh lg:overflow-visible">
        <AmbientBackdrop />

        {!hideSidebar && (
          <DesktopSidebar
            compact={sidebarCompact}
            onToggleCompact={() => setRailExpanded((v) => !v)}
          />
        )}

        <div
          className={`relative z-10 flex min-h-0 flex-1 flex-col lg:min-h-dvh ${padLeftClass}`}
        >
          <div className={inApp ? 'hidden' : 'contents'}>
            <TopBar onOpenPush={() => setPushOpen(true)} />
            <MobileHeader onOpenPush={() => setPushOpen(true)} />
          </div>

          {/* Keep-Alive Native + Iframe Workspace View */}
          <AppWorkspaceView />

          <main
            id="main-content"
            className={`min-h-0 flex-1 overflow-y-auto kw-native-scroll lg:overflow-visible lg:px-8 lg:pt-6 ${
              inApp ? 'hidden' : 'block'
            }`}
          >
            <div className="kw-main-pad">
              {tab === 'apps' && <AppsView />}
              {tab !== 'apps' && (
                <div className="px-4 pt-3 lg:px-0 lg:pt-0">
                  <Suspense fallback={<ViewSkeleton />}>
                    {tab === 'shares' && <SharesView />}
                    {tab === 'pulse' && <PulseView />}
                    {tab === 'logs' && <LogsView />}
                    {tab === 'me' && <MeView onOpenPush={() => setPushOpen(true)} />}
                  </Suspense>
                </div>
              )}
            </div>
          </main>

          <div className={inApp ? 'hidden' : 'contents'}>
            <MobileTabBar />
          </div>
        </div>

        <GlobalOverlays pushOpen={pushOpen} setPushOpen={setPushOpen} />

        <Toaster
          position="top-center"
          theme="light"
          offset={{ top: 16 }}
          mobileOffset={{ top: 'calc(env(safe-area-inset-top, 0px) + 12px)', left: 16, right: 16 }}
          toastOptions={{
            className: 'kw-toast-card'
          }}
        />
      </div>
    </MotionConfig>
  );
}

export default function App() {
  return (
    <KeywayProvider>
      <KeywayShell />
    </KeywayProvider>
  );
}
