/** Returns an HTTP(S) URL safe for use in an external link. */
export function externalUrl(value: string | null | undefined): string | undefined {
  if (!value) return undefined
  try {
    const url = new URL(value)
    if (!['https:', 'http:'].includes(url.protocol) || url.username || url.password)
      return undefined
    return url.href
  } catch {
    return undefined
  }
}

export function externalHost(value: string | null | undefined): string {
  const safe = externalUrl(value)
  return safe ? new URL(safe).hostname : ''
}
