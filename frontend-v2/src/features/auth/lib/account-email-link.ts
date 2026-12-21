const accountEmailToken = /^[A-Za-z0-9_-]{20,50}$/

export function readAccountEmailToken(hash: string): string {
  const token = hash.replace(/^#/, '')
  return accountEmailToken.test(token) ? token : ''
}

export function readLegacyAccountEmailLink(hash: string) {
  const match = /^(?:#)?\/(passwordReset|signupComplete)\/(.*)$/.exec(hash)
  if (!match) return null

  return {
    to: match[1] === 'passwordReset' ? '/password-reset' as const : '/signup/complete' as const,
    hash: readAccountEmailToken(match[2]),
  }
}
