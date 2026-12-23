export interface RebrandOptions {
  botName: string;
  repoName: string;
  githubUsername: string;
  ownerUsername: string;
  supportChat: string;
  supportChannel: string;
  dbName: string;
  serviceName: string;
  branchName: string;
  startImageUrl: string;
}

export interface FileChangePreview {
  path: string;
  category: 'Config' | 'Docs' | 'Deploy' | 'Go Code' | 'GitHub' | 'Asset';
  replacements: number;
  summary: string;
  beforeSample: string;
  afterSample: string;
}

export interface PreviewResponse {
  totalFilesScanned: number;
  totalFilesModified: number;
  totalReplacements: number;
  repoUrl: string;
  changes: FileChangePreview[];
  sampleEnvPreview: string;
  renderYamlPreview: string;
  readmePreview: string;
  envChecklist: Array<{
    key: string;
    required: boolean;
    valueState: 'Blank (Fill on Render)' | 'Default Set';
    defaultValue: string;
    note: string;
  }>;
}

export const DEFAULT_REBRAND_OPTIONS: RebrandOptions = {
  botName: 'Prime X Music',
  repoName: 'Premxmusic2m',
  githubUsername: 'PremKumar829',
  ownerUsername: '@PREMGUPTA2M',
  supportChat: 'https://t.me/PrimeXChat07',
  supportChannel: 'https://t.me/PrimeXmusicupdates',
  dbName: 'PrimeXMusic',
  serviceName: 'primexmusic2m',
  branchName: 'main',
  startImageUrl: '',
};

export const GENERATED_BANNER_PATH = '/src/assets/images/prime_x_music_start_1798006875732.jpg';
export const EXPORTED_BANNER_REPO_PATH = 'assets/prime-x-music-start.jpg';

export function sanitizeSlug(value: string, fallback: string): string {
  const cleaned = value.trim().replace(/[^a-zA-Z0-9._-]/g, '');
  return cleaned || fallback;
}

export function extractTelegramHandle(input: string, fallback: string): string {
  const trimmed = input.trim();
  if (!trimmed) return fallback;
  const withoutUrl = trimmed
    .replace(/^https?:\/\/(www\.)?t\.me\//i, '')
    .replace(/^@+/, '')
    .split(/[/?#]/)[0];
  return withoutUrl.replace(/[^a-zA-Z0-9_]/g, '') || fallback;
}

export function isSafeHttpUrl(url: string): boolean {
  if (!url.trim()) return true;
  try {
    const parsed = new URL(url.trim());
    return parsed.protocol === 'https:' || parsed.protocol === 'http:';
  } catch {
    return false;
  }
}
