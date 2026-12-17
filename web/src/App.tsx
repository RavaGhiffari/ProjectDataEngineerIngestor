import { NavLink, Navigate, Route, Routes } from 'react-router'
import { cn } from '@/lib/utils'
import { buttonVariants } from '@/components/ui/button'
import DataPage from './pages/DataPage'
import PipelinePage from './pages/PipelinePage'
import ScoresPage from './pages/ScoresPage'

const NAV = [
  { to: '/pipeline', label: 'Pipeline' },
  { to: '/scores', label: 'Trust score' },
  { to: '/data', label: 'Data' },
]

function App() {
  return (
    <div className="mx-auto flex min-h-svh max-w-[1200px] flex-col gap-6 px-4 py-4 sm:px-6">
      <header className="flex flex-wrap items-center gap-x-6 gap-y-2 border-b pb-3">
        <span className="text-lg font-semibold tracking-tight text-brand">Atmosfera</span>
        <nav className="flex gap-1">
          {NAV.map((n) => (
            <NavLink
              key={n.to}
              to={n.to}
              className={({ isActive }) =>
                cn(buttonVariants({ variant: isActive ? 'secondary' : 'ghost', size: 'sm' }), isActive && 'font-semibold')
              }
            >
              {n.label}
            </NavLink>
          ))}
        </nav>
      </header>
      <main className="flex flex-1 flex-col gap-4">
        <Routes>
          <Route path="/" element={<Navigate to="/pipeline" replace />} />
          <Route path="/pipeline" element={<PipelinePage />} />
          <Route path="/scores" element={<ScoresPage />} />
          <Route path="/data" element={<DataPage />} />
          <Route path="*" element={<Navigate to="/pipeline" replace />} />
        </Routes>
      </main>
      <footer className="border-t pt-3 text-xs text-muted-foreground">
        Sumber data: OpenAQ, CAMS via Open-Meteo, dan World Air Quality Index Project (WAQI). Hak atas data tetap
        milik masing-masing penyedia.
      </footer>
    </div>
  )
}

export default App
