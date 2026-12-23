import React from 'react'
import ReactDOM from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import '@patternfly/react-core/dist/styles/base.css'
import './index.css'
import App from './App'
import { ThemeProvider, initTheme } from './lib/theme'

initTheme()

const el = document.getElementById('root')
if (!el) throw new Error('#root missing')
ReactDOM.createRoot(el).render(
  <React.StrictMode>
    <ThemeProvider>
      <BrowserRouter><App /></BrowserRouter>
    </ThemeProvider>
  </React.StrictMode>,
)
