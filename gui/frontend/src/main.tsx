import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import type { Api } from './api';
import { announceToHost, isNativeHost } from './nativeHost';
import { Root } from './Root';
import '@fontsource-variable/inter/wght.css';
import '@fontsource-variable/murecho/wght.css';
import './styles.css';

// The mock serves a plain browser (pnpm dev) or ?mock; the Go app's webview
// gets the real backend. The mock is bundled only in dev or with VITE_MOCK=1
// (the screenshot capture build), so production builds leave it out.
const canMock = import.meta.env.DEV || import.meta.env.VITE_MOCK === '1';

// Imported on demand, so the mock never loads @wailsio/runtime
async function wailsApi(): Promise<Api> {
  const { createWailsApi } = await import('./api');
  return createWailsApi();
}

async function chooseApi(): Promise<Api> {
  const params = new URLSearchParams(window.location.search);
  if (canMock && (!isNativeHost() || params.has('mock'))) {
    await announceToHost();
    const { createMockApi, markShot, mockSetupFrom } = await import('./mock');
    const setup = mockSetupFrom(window.location.search);
    markShot(setup, document.documentElement);
    return createMockApi(setup);
  }
  return wailsApi();
}

function render(api: Api): void {
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <Root api={api} />
    </StrictMode>,
  );
}

// If the mock fails to load (or the Wails bindings throw), fall back to the
// real backend rather than leaving the window blank; if that throws too, show
// the error instead.
chooseApi()
  .catch((err: unknown) => {
    console.error('could not set up the API, falling back to the Go backend:', err);
    return wailsApi();
  })
  .then(render)
  .catch((err: unknown) => {
    console.error('could not start the app:', err);
    document.getElementById('root')!.textContent = `Could not start the app: ${String(err)}`;
  });
