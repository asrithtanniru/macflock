import type { NextConfig } from "next";

// On GitHub Pages the site lives under /macflock; the deploy workflow sets
// PAGES_BASE_PATH. Locally it's served from the root.
const basePath = process.env.PAGES_BASE_PATH || "";

const nextConfig: NextConfig = {
  output: "export",
  images: { unoptimized: true },
  basePath,
};

export default nextConfig;
