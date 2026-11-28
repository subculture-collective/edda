import { lazy, Suspense, type ComponentType } from 'react';
import { Navigate, Route, Routes } from 'react-router';

import { PageLoading } from './components/layout/PageLoading';
import { useAuth } from './context/auth';

// Each page is its own chunk, fetched when its route is first shown. A fetch
// that fails, as for a chunk that a newer deploy removed, reaches
// AppErrorBoundary, which asks for a reload.
const CampaignCreatePage = lazyPage(async () => (await import('./pages/CampaignCreatePage')).CampaignCreatePage);
const CampaignListPage = lazyPage(async () => (await import('./pages/CampaignListPage')).CampaignListPage);
const CampaignPlayPage = lazyPage(async () => (await import('./pages/CampaignPlayPage')).CampaignPlayPage);
const LoginPage = lazyPage(async () => (await import('./pages/LoginPage')).LoginPage);
const RegisterPage = lazyPage(async () => (await import('./pages/RegisterPage')).RegisterPage);
const ReplayPage = lazyPage(async () => (await import('./pages/ReplayPage')).ReplayPage);
const SettingsPage = lazyPage(async () => (await import('./pages/SettingsPage')).SettingsPage);

function lazyPage(load: () => Promise<ComponentType>) {
  const Page = lazy(async () => ({ default: await load() }));

  // Each page has its own boundary. The router changes routes in a transition,
  // so a shared one would keep showing the old page while the next one loads.
  return function LazyPage() {
    return (
      <Suspense fallback={<PageLoading />}>
        <Page />
      </Suspense>
    );
  };
}

function RequireAuth({ children }: { children: React.ReactNode }) {
  const { isAuthenticated, isLoading } = useAuth();

  if (isLoading) return <PageLoading />;

  if (!isAuthenticated) {
    return <Navigate to="/login" replace />;
  }

  return <>{children}</>;
}

function RedirectIfAuth({ children }: { children: React.ReactNode }) {
  const { isAuthenticated, isLoading } = useAuth();

  if (isLoading) return null;
  if (isAuthenticated) return <Navigate to="/" replace />;

  return <>{children}</>;
}

function App() {
  return (
    <Routes>
      <Route path="/login" element={<RedirectIfAuth><LoginPage /></RedirectIfAuth>} />
      <Route path="/register" element={<RedirectIfAuth><RegisterPage /></RedirectIfAuth>} />
      <Route path="/" element={<RequireAuth><CampaignListPage /></RequireAuth>} />
      <Route path="/new" element={<RequireAuth><CampaignCreatePage /></RequireAuth>} />
      <Route path="/play/:id" element={<RequireAuth><CampaignPlayPage /></RequireAuth>} />
      <Route path="/replay/:id" element={<RequireAuth><ReplayPage /></RequireAuth>} />
      <Route path="/settings" element={<RequireAuth><SettingsPage /></RequireAuth>} />
    </Routes>
  );
}

export default App;
