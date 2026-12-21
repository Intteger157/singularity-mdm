/** Decode a JWT segment without verifying the signature. */
function decodeJwtSegment(segment: string): unknown {
  const normalized = segment.replace(/-/g, '+').replace(/_/g, '/')
  const padded = normalized.padEnd(normalized.length + ((4 - (normalized.length % 4)) % 4), '=')
  return JSON.parse(atob(padded))
}

/** Returns the console JWT expiry in milliseconds, or null for an unrecognized token. */
export function getConsoleJwtExpiresAt(token: string): number | null {
  const parts = token.split('.')
  if (parts.length !== 3 || parts.some((part) => part.length === 0)) {
    return null
  }

  try {
    const header = decodeJwtSegment(parts[0]) as { alg?: string }
    if (header.alg !== 'HS512' && header.alg !== 'HS256') {
      return null
    }

    const payload = decodeJwtSegment(parts[1]) as { sub?: string; exp?: number }
    if (!payload.sub?.trim()) {
      return null
    }

    const exp = payload.exp
    if (typeof exp !== 'number' || !Number.isFinite(exp) || exp < 1_000_000_000 || exp > 99_999_999_999) {
      return null
    }

    return exp * 1000
  } catch {
    return null
  }
}
