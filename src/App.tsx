import { Routes, Route, Navigate } from 'react-router'
import { AppShell } from './components/AppShell'
import { OverviewPage } from './pages/OverviewPage'
import { FactoriesPage } from './pages/FactoriesPage'
import { FactoryDetailPage } from './pages/FactoryDetailPage'
import { ImportPage } from './pages/ImportPage'

export default function App() {
  return (
    <Routes>
      <Route element={<AppShell />}>
        <Route path="/" element={<OverviewPage />} />
        <Route path="/factories" element={<FactoriesPage />} />
        <Route path="/factories/import" element={<ImportPage />} />
        <Route path="/factories/:name" element={<FactoryDetailPage />} />
        <Route path="/factories/:name/:tab" element={<FactoryDetailPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}
