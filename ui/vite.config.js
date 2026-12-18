import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";
export default defineConfig({
  plugins: [tailwindcss()],
  build: { outDir: "../cmd/server/dist", emptyOutDir: true },
});
