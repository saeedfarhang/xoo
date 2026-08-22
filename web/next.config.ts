import type { NextConfig } from "next";

const apiProxyTarget =
  process.env.API_PROXY_TARGET || "http://127.0.0.1:8080";
const telegramProxyTarget = process.env.TELEGRAM_API_PROXY_TARGET || "";

const nextConfig: NextConfig = {
  async rewrites() {
    const rules = [
      {
        source: "/backend/:path*",
        destination: `${apiProxyTarget.replace(/\/$/, "")}/:path*`,
      },
    ];
    if (telegramProxyTarget) {
      rules.push({
        source: "/tg-backend/:path*",
        destination: `${telegramProxyTarget.replace(/\/$/, "")}/:path*`,
      });
    }
    return rules;
  },
};

export default nextConfig;
