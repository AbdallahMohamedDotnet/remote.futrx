const AREA = "/settings/daytona";
const SECTION_PATHS = new Set([
  AREA,
  `${AREA}/images`,
  `${AREA}/usage`,
  `${AREA}/connection`,
]);
const SANDBOX_PATH = /^\/settings\/daytona\/sandboxes\/([^/]+)$/;
// Control characters never occur in an id and would make an unsafe address.
const CONTROL_CHARACTER = /[\u0000-\u001f\u007f]/;

function sandbox(id: string): string {
  return `${AREA}/sandboxes/${encodeURIComponent(id)}`;
}

/**
 * The address a Daytona settings path stands for, or null when it is not one
 * of the pages. A sandbox id is one non-empty segment; a malformed escape or
 * an encoded separator makes it unusable rather than throwing.
 */
function canonical(pathname: string): string | null {
  const path =
    pathname.length > 1 && pathname.endsWith("/")
      ? pathname.slice(0, -1)
      : pathname;
  if (SECTION_PATHS.has(path)) return path;
  const match = SANDBOX_PATH.exec(path);
  if (!match) return null;
  let id: string;
  try {
    id = decodeURIComponent(match[1]);
  } catch {
    return null;
  }
  if (!id || id.includes("/") || CONTROL_CHARACTER.test(id)) return null;
  return sandbox(id);
}

/** Addresses of the Daytona settings pages: the one place they are built. */
export const daytonaPathService = {
  sandboxes: AREA,
  images: `${AREA}/images`,
  usage: `${AREA}/usage`,
  connection: `${AREA}/connection`,
  sandbox,
  canonical,
};
