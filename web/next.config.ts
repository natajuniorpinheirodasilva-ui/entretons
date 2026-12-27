import type { NextConfig } from "next";
import { PHASE_DEVELOPMENT_SERVER } from "next/constants";

// The build is plain files in out/, served by the Go program together with /api.
// Only "npm run dev" has a server of its own, which forwards /api to the Go program.
export default function config(phase: string): NextConfig {
  const shared: NextConfig = { turbopack: { root: __dirname } };
  if (phase !== PHASE_DEVELOPMENT_SERVER) return { ...shared, output: "export" };
  return {
    ...shared,
    // Next cuts proxied uploads at 10 MB by default. Kept just above the API limit (200 MB).
    experimental: { proxyClientMaxBodySize: "210mb" },
    async rewrites() {
      return [{ source: "/api/:path*", destination: "http://127.0.0.1:3000/api/:path*" }];
    },
  };
}
