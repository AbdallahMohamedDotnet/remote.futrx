import { ApiError } from "@/core/errors/apiError.ts";

export const requestOutcomeService = {
  /**
   * Whether a failed request may still have taken effect. The server rejecting
   * it (any 4xx, or 503 for "not available") means it did not; a lost answer
   * or a gateway or server fault leaves it unknown.
   */
  isUnconfirmed(cause: unknown): boolean {
    if (!(cause instanceof ApiError)) return true;
    return cause.status >= 500 && cause.status !== 503;
  },

  isNotFound(cause: unknown): boolean {
    return cause instanceof ApiError && cause.status === 404;
  },
};
