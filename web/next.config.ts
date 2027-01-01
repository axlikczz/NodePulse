import type { NextConfig } from "next";

// The Go server serves the exported files, so the whole app is one container.
const config: NextConfig = { output: "export", reactStrictMode: true };

export default config;
