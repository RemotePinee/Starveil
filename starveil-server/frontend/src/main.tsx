import { createRoot } from 'react-dom/client';
import { App } from '@/app/App';
import { installTelemetry } from '@/shared/api/telemetry';
import '@/shared/styles/global.css';

installTelemetry();

const root = document.getElementById('root');
if (!root) throw new Error('missing #root');

createRoot(root).render(<App />);
