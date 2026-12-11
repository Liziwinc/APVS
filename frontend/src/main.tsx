import "@fontsource-variable/manrope";
import "@fontsource/ibm-plex-mono/400.css";
import "@fontsource/ibm-plex-mono/500.css";
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import { QueryClientProvider } from "@tanstack/react-query";
import { queryClient } from "./api/queryClient";

async function enableMocking(): Promise<void> {
    if (
        !import.meta.env.DEV ||
        import.meta.env.VITE_MSW_ENABLED !== "true"
    ) {
        return;
    }

    const { worker } = await import("./mocks/browser");

    await worker.start();
}

enableMocking().then(() => {
    createRoot(document.getElementById("root")!).render(
        <StrictMode>
            <QueryClientProvider client={queryClient}>
                <App />
            </QueryClientProvider>
        </StrictMode>
    );
});
