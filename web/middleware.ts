import { NextRequest, NextResponse } from "next/server";

export function middleware(request: NextRequest) {
  const apiUrl = (process.env.API_URL || "http://localhost:8080").replace(
    /\/$/,
    ""
  );
  const { pathname, search } = request.nextUrl;

  if (pathname.startsWith("/api/") || pathname === "/health") {
    return NextResponse.rewrite(new URL(`${apiUrl}${pathname}${search}`));
  }
}

export const config = {
  matcher: ["/api/:path*", "/health"],
};
