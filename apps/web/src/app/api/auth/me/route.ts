import { cookies } from 'next/headers';
import { NextResponse } from 'next/server';
import { getUserById } from '@/lib/authStore';
import { AUTH_COOKIE_NAME, verifyAccessToken } from '@/lib/jwt';

function extractBearerToken(req: Request): string | null {
    const authorization = req.headers.get('authorization');
    if (!authorization?.startsWith('Bearer ')) {
        return null;
    }
    const token = authorization.slice('Bearer '.length).trim();
    return token || null;
}

export async function GET(req: Request) {
    const cookieStore = await cookies();
    const token = extractBearerToken(req) ?? cookieStore.get(AUTH_COOKIE_NAME)?.value ?? '';

    // No session at all is a normal signed-out STATE, not an error. Returning
    // 401 here made every anonymous visit log "Failed to load resource: 401"
    // in the browser console (browser-level network logging cannot be
    // suppressed from JS), so "no session" answers 200 with an explicit
    // authenticated:false. A token that is PRESENT but invalid/expired is a
    // genuine auth failure and keeps its 401 so stale or corrupt sessions
    // still surface loudly. (2026-12-07 audit: logged-out 401 console noise.)
    if (!token) {
        return NextResponse.json({ ok: false, authenticated: false, user: null });
    }

    const payload = verifyAccessToken(token);

    if (!payload) {
        return NextResponse.json({ ok: false, error: 'Unauthorized.' }, { status: 401 });
    }

    const user = await getUserById(payload.sub);
    if (!user) {
        return NextResponse.json({ ok: false, error: 'Unauthorized.' }, { status: 401 });
    }

    return NextResponse.json({ ok: true, authenticated: true, user });
}
