/** @type {import('next').NextConfig} */
const nextConfig = {
  output: "standalone",
  async rewrites() {
    return [
      // Clean URL for the Scalar-powered API reference (static file in public/).
      { source: "/docs", destination: "/docs.html" },
    ];
  },
};

module.exports = nextConfig;
