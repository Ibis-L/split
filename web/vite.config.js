import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  base: "./", // lets the built page work from any folder
  plugins: [react()],
  server: { proxy: { "/api": "http://127.0.0.1:8420" } },
});
