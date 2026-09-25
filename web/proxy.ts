import { NextResponse } from 'next/server'
import type { NextRequest } from 'next/server'

export function proxy(request: NextRequest) {
  const token = request.cookies.get('telegent_session')?.value
  const { pathname } = request.nextUrl

  // Protect /me
  if (pathname.startsWith('/me')) {
    if (!token) {
      return NextResponse.redirect(new URL('/', request.url))
    }
  }

  // Redirect / to /me if already logged in
  if (pathname === '/') {
    if (token) {
      return NextResponse.redirect(new URL('/me', request.url))
    }
  }

  return NextResponse.next()
}

export const config = {
  matcher: ['/', '/me/:path*'],
}
