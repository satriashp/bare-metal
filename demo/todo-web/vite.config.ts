import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In development, Vite plays the role nginx plays in production: it serves
// the app and forwards /api/* to todo-core with the /api prefix stripped.
// Point it elsewhere with: API_TARGET=http://host:port npm run dev
const apiTarget = process.env.API_TARGET ?? "http://localhost:8080";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api/": {
        target: apiTarget,
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/api/, ""),
      },
    },
  },
});
