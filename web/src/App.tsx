import { lazy, Suspense, useState } from 'react';
import { MotionConfig } from 'motion/react';
import { Toaster } from 'sonner';
import { AmbientBackdrop } from './components/AmbientBackdrop';
import { AppWorkspaceView } from './components/AppWorkspaceView';
import { CommandPalette } from './components/CommandPalette';
import { ConfirmSheet } from './components/ConfirmSheet';
import { DesktopSidebar } from './components/DesktopSidebar';
import { MobileHeader } from './components/MobileHeader';
import { MobileTabBar } from './components/MobileTabBar';
import { TopBar } from './components/TopBar';
import { KeywayProvider, useKeyway } from './lib/store';
import { InstallPWASheet } from './sheets/InstallPWASheet';
import { PushSheet } from './sheets/PushSheet';
import { ServiceActionSheet } from './sheets/ServiceActionSheet';
import { ServiceDetailSheet } from './sheets/ServiceDetailSheet';
import { ServiceEditorSheet } from './sheets/ServiceEditorSheet';
import { ShareSheet } from './sheets/ShareSheet';
import { AppsView } from './views/AppsView';

// Route-level lazy loading for secondary tabs (keeps initial bundle lean)
const SharesView = lazy(() => import('./views/SharesView').then((m) => ({ default: m.SharesView })));
const PulseView = lazy(() => import('./views/PulseView').then((m) => ({ default: m.PulseView })));
const LogsView = lazy(() => import('./views/LogsView').then((m) => ({ default: m.LogsView })));
const MeView = lazy(() => import('./views/MeView').then((m) => ({ default: m.MeView })));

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
  const { tab, activeServiceId, workspaceFocused } = useKeyway();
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

        {/* Modals & Sheets */}
        <CommandPalette />
        <ServiceActionSheet />
        <ServiceDetailSheet />
        <ServiceEditorSheet />
        <ShareSheet />
        <PushSheet open={pushOpen} onOpenChange={setPushOpen} />
        <InstallPWASheet />
        <ConfirmSheet />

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
