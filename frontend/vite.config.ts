import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In local development the frontend runs on :5173 and the Go backend on
// :8080. The proxy forwards /api and /health so the browser sees a single
// origin (no CORS issues while developing). In production, VITE_API_URL
// points at the deployed backend instead.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api": "http://localhost:8080",
      "/health": "http://localhost:8080",
    },
  },
});
