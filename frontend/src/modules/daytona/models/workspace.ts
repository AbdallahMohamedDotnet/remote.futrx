export interface WorkspaceEntry {
  name: string;
  isDir: boolean;
  size: number;
}

export interface WorkspacePreview {
  url: string;
  expiresAt: number;
}
