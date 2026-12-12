import { NavLink, Navigate, Route, Routes } from 'react-router'
import PipelinePage from './pages/PipelinePage'
import ScoresPage from './pages/ScoresPage'

function App() {
  return (
    <>
      <header className="app-header">
        <span className="brand">Atmosfera</span>
        <nav>
          <NavLink to="/pipeline">Pipeline</NavLink>
          <NavLink to="/scores">Trust score</NavLink>
        </nav>
      </header>
      <main>
        <Routes>
          <Route path="/" element={<Navigate to="/pipeline" replace />} />
          <Route path="/pipeline" element={<PipelinePage />} />
          <Route path="/scores" element={<ScoresPage />} />
          <Route path="*" element={<Navigate to="/pipeline" replace />} />
        </Routes>
      </main>
      <footer className="app-footer">
        Sumber data: OpenAQ, CAMS via Open-Meteo, dan World Air Quality Index Project (WAQI). Hak atas data tetap
        milik masing-masing penyedia.
      </footer>
    </>
  )
}

export default App
