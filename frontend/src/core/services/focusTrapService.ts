export const focusTrapService = {
  /**
   * Where Tab must jump to stay inside a dialog, or null when the browser's
   * own move already stays inside. `active` is the index of the focused
   * control, or -1 when focus is not on one of them.
   */
  wrap(active: number, count: number, backwards: boolean): number | null {
    if (count === 0) return null;
    if (backwards) return active <= 0 ? count - 1 : null;
    return active === -1 || active === count - 1 ? 0 : null;
  },
};
