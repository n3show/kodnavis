import React from 'react';
import ReactDOM from 'react-dom/client';
import { StatusPage } from '@/features/status/status-page';
import './index.css';

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <StatusPage />
  </React.StrictMode>,
);
