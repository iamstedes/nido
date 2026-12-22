import type { PermissionRequest } from '$contract/desk-api';
import { secondsLeft } from './derive';

/**
 * How much of a permission request's life is left, from 1 down to 0, for the
 * countdown bar. Uses `secondsLeft` for the clock, so the bar and the text
 * «scade tra N s» can never disagree about whether the request is over.
 */
export function expiryFraction(
  request: Pick<PermissionRequest, 'createdAt' | 'expiresAt'>,
  now: number,
): number {
  if (secondsLeft(request, now) <= 0) return 0;
  const total = Math.max(1, (Date.parse(request.expiresAt) - Date.parse(request.createdAt)) / 1000);
  return Math.min(1, Math.max(0, secondsLeft(request, now) / total));
}
