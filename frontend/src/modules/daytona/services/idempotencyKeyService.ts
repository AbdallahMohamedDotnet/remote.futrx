interface RandomSource {
  randomUUID?: () => string;
  getRandomValues<T extends ArrayBufferView>(array: T): T;
}

/** A random request key. randomUUID is missing on pages served over http. */
export const idempotencyKeyService = {
  create(source: RandomSource = globalThis.crypto): string {
    if (typeof source.randomUUID === "function") return source.randomUUID();
    const bytes = source.getRandomValues(new Uint8Array(16));
    return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join(
      "",
    );
  },
};
