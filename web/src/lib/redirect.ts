/**
 * Restricts post-auth redirects to safe relative paths on the same origin.
 */
export function sanitizeCallbackUrl(raw: string | null | undefined): string {
  if (!raw) return '/';
  const trimmed = raw.trim();
  if (!trimmed.startsWith('/') || trimmed.startsWith('//') || trimmed.startsWith('/\\')) {
    return '/';
  }
  return trimmed;
}
