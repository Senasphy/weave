/**
 * Translates raw technical, network, CORS, and HTTP error messages into clear,
 * human-friendly, and polite user-facing messages.
 */
export function humanizeErrorMessage(error: unknown, statusCode?: number): string {
  if (!error) {
    return 'An unexpected issue occurred. Please try again.';
  }

  const raw =
    typeof error === 'string'
      ? error
      : error instanceof Error
      ? error.message
      : typeof error === 'object' && error !== null && 'message' in error
      ? String((error as { message: unknown }).message)
      : String(error);

  const trimmed = raw.trim();
  const lower = trimmed.toLowerCase();

  // 1. Upstream gateway or service availability issues (e.g. Render spin-up / 502 / 503)
  if (
    statusCode === 502 ||
    statusCode === 503 ||
    statusCode === 504 ||
    lower.includes('bad gateway') ||
    lower.includes('service unavailable') ||
    lower.includes('gateway timeout') ||
    lower.includes('502 bad gateway') ||
    lower.includes('failed to proxy')
  ) {
    return 'The server is temporarily starting up or waking from sleep. Please give it a few seconds and try again.';
  }

  // 2. Authentication & Authorization
  if (
    statusCode === 401 ||
    lower.includes('unauthorized') ||
    lower.includes('invalid credentials') ||
    lower.includes('session expired') ||
    lower.includes('not authenticated')
  ) {
    return 'Your session has expired or the credentials provided are incorrect. Please sign in again.';
  }

  if (
    statusCode === 403 ||
    lower.includes('forbidden') ||
    lower.includes('not allowed to access') ||
    lower.includes('permission denied')
  ) {
    return 'You do not have permission to view or modify this resource.';
  }

  // 3. Not found
  if (statusCode === 404 || lower === 'not found' || lower.startsWith('not found:')) {
    return 'The requested resource was not found. It may have been removed or moved.';
  }

  // 4. Network, fetch, or CORS errors across browsers
  // Safari/WebKit: "Network error while fetching resource", "Load failed"
  // Firefox: "NetworkError when attempting to fetch resource."
  // Chrome: "Failed to fetch", "net::ERR_*"
  if (
    lower.includes('network error') ||
    lower.includes('networkerror') ||
    lower.includes('fetching resource') ||
    lower.includes('failed to fetch') ||
    lower.includes('load failed') ||
    lower.includes('cors') ||
    lower.includes('cross-origin') ||
    lower.includes('connection refused') ||
    lower.includes('err_connection_refused') ||
    lower.includes('aborterror') ||
    lower.includes('the user aborted a request')
  ) {
    return 'Unable to reach the Weave backend service. Please check your internet connection or verify the backend server is running.';
  }

  // 5. Code splitting or build redeploy chunk load errors
  if (
    lower.includes('chunkloaderror') ||
    lower.includes('loading chunk') ||
    lower.includes('dynamically imported module')
  ) {
    return 'A newer version of Weave is available. Please refresh the page to continue.';
  }

  // 6. Generic request failure fallback
  if (lower.startsWith('request failed with status 5')) {
    return 'The server encountered an unexpected issue while processing your request. Please try again shortly.';
  }

  return trimmed;
}
