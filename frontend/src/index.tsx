import React from 'react';
import ReactDOM from 'react-dom/client';
import './index.css';
import App from './App';
import ExecutionEngineWindow from './components/ExecutionEngineWindow';

const root = ReactDOM.createRoot(
  document.getElementById('root') as HTMLElement
);

// `?popout=execution-engine` opens the Execution engine view as its own
// page (Settings → Execution engine → pop out).
const popout = new URLSearchParams(window.location.search).get('popout');

root.render(
  <React.StrictMode>
    {popout === 'execution-engine' ? <ExecutionEngineWindow /> : <App />}
  </React.StrictMode>
);