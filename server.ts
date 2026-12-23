import express from 'express';
import fs from 'fs';
import path from 'path';
import {fileURLToPath} from 'url';
import JSZip from 'jszip';
import {
  DEFAULT_REBRAND_OPTIONS,
  EXPORTED_BANNER_REPO_PATH,
  extractTelegramHandle,
  isSafeHttpUrl,
  sanitizeSlug,
  type FileChangePreview,
  type PreviewResponse,
  type RebrandOptions,
} from './shared/rebrandConfig.ts';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

const REPO_TEMPLATE_DIR = path.resolve(__dirname, 'repo-template');
const BANNER_DISK_PATH = path.resolve(
  __dirname,
  'src/assets/images/prime_x_music_start_1798006875732.jpg',
);
const DIST_DIR = path.resolve(__dirname, 'dist');

const TEXT_EXTENSIONS = new Set([
  '.go',
  '.mod',
  '.md',
  '.yml',
  '.yaml',
  '.json',
  '.sh',
  '.env',
  '.txt',
  '.toml',
  '.gitignore',
  '.dockerignore',
]);

const TEXT_FILENAMES = new Set([
  'Dockerfile',
  'Procfile',
  'CODEOWNERS',
  'sample.env',
  '.gitignore',
  '.dockerignore',
  '.koyeb.yaml',
]);

function stripControlChars(input: string, maxLen = 160): string {
  return input
    .replace(/[\r\n\t\0]/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, maxLen);
}

function escapeGoString(input: string): string {
  return input.replace(/\\/g, '\\\\').replace(/"/g, '\\"');
}

function normalizeOptions(raw: unknown): RebrandOptions {
  const input = (raw && typeof raw === 'object' ? raw : {}) as Partial<RebrandOptions>;

  const botName = stripControlChars(
    typeof input.botName === 'string' && input.botName.trim()
      ? input.botName
      : DEFAULT_REBRAND_OPTIONS.botName,
    60,
  );

  const repoName = sanitizeSlug(
    typeof input.repoName === 'string' ? input.repoName : DEFAULT_REBRAND_OPTIONS.repoName,
    DEFAULT_REBRAND_OPTIONS.repoName,
  );

  const githubUsername = sanitizeSlug(
    typeof input.githubUsername === 'string'
      ? input.githubUsername
      : DEFAULT_REBRAND_OPTIONS.githubUsername,
    DEFAULT_REBRAND_OPTIONS.githubUsername,
  );

  const ownerHandle = extractTelegramHandle(
    typeof input.ownerUsername === 'string'
      ? input.ownerUsername
      : DEFAULT_REBRAND_OPTIONS.ownerUsername,
    'PREMGUPTA2M',
  );
  const ownerUsername = `@${ownerHandle}`;

  const rawSupportChat =
    typeof input.supportChat === 'string' && input.supportChat.trim()
      ? stripControlChars(input.supportChat, 160)
      : DEFAULT_REBRAND_OPTIONS.supportChat;
  const supportChatHandle = extractTelegramHandle(rawSupportChat, 'PrimeXChat07');
  const supportChat = isSafeHttpUrl(rawSupportChat) && rawSupportChat.startsWith('http')
    ? rawSupportChat
    : `https://t.me/${supportChatHandle}`;

  const rawSupportChannel =
    typeof input.supportChannel === 'string' && input.supportChannel.trim()
      ? stripControlChars(input.supportChannel, 160)
      : DEFAULT_REBRAND_OPTIONS.supportChannel;
  const supportChannelHandle = extractTelegramHandle(rawSupportChannel, 'PrimeXmusicupdates');
  const supportChannel = isSafeHttpUrl(rawSupportChannel) && rawSupportChannel.startsWith('http')
    ? rawSupportChannel
    : `https://t.me/${supportChannelHandle}`;

  const dbName = sanitizeSlug(
    typeof input.dbName === 'string' ? input.dbName : DEFAULT_REBRAND_OPTIONS.dbName,
    DEFAULT_REBRAND_OPTIONS.dbName,
  );

  const serviceName = sanitizeSlug(
    typeof input.serviceName === 'string'
      ? input.serviceName.toLowerCase()
      : repoName.toLowerCase(),
    'primexmusic',
  ).toLowerCase();

  const branchName = sanitizeSlug(
    typeof input.branchName === 'string'
      ? input.branchName
      : DEFAULT_REBRAND_OPTIONS.branchName,
    'main',
  );

  const rawStartImage =
    typeof input.startImageUrl === 'string' ? stripControlChars(input.startImageUrl, 300) : '';
  const startImageUrl = rawStartImage && isSafeHttpUrl(rawStartImage) ? rawStartImage : '';

  return {
    botName,
    repoName,
    githubUsername,
    ownerUsername,
    supportChat,
    supportChannel,
    dbName,
    serviceName,
    branchName,
    startImageUrl,
  };
}

function listFilesRecursively(baseDir: string, currentDir = baseDir): string[] {
  const entries = fs.readdirSync(currentDir, {withFileTypes: true});
  const results: string[] = [];
  for (const entry of entries) {
    if (entry.name === '.git') continue;
    const fullPath = path.resolve(currentDir, entry.name);
    if (!fullPath.startsWith(baseDir + path.sep)) continue;
    if (entry.isDirectory()) {
      results.push(...listFilesRecursively(baseDir, fullPath));
    } else if (entry.isFile()) {
      results.push(fullPath);
    }
  }
  return results.sort();
}

function isTextFile(relPath: string): boolean {
  const baseName = path.basename(relPath);
  if (TEXT_FILENAMES.has(baseName)) return true;
  if (baseName === 'LICENSE' || baseName === 'go.sum') return false;
  const ext = path.extname(relPath).toLowerCase();
  return TEXT_EXTENSIONS.has(ext);
}

function categorizeFile(relPath: string): FileChangePreview['category'] {
  if (relPath === 'README.md') return 'Docs';
  if (relPath.startsWith('.github/')) return 'GitHub';
  if (
    relPath === 'render.yaml' ||
    relPath === 'docker-compose.yml' ||
    relPath === '.koyeb.yaml' ||
    relPath === 'Dockerfile' ||
    relPath === 'railway.json' ||
    relPath === 'heroku.yml' ||
    relPath.endsWith('.sh')
  ) {
    return 'Deploy';
  }
  if (
    relPath === 'sample.env' ||
    relPath === 'app.json' ||
    relPath === 'config/config.go' ||
    relPath === 'go.mod'
  ) {
    return 'Config';
  }
  if (relPath.startsWith('assets/')) return 'Asset';
  return 'Go Code';
}

function countOccurrences(text: string, needle: string): number {
  if (!needle) return 0;
  let count = 0;
  let idx = 0;
  while ((idx = text.indexOf(needle, idx)) !== -1) {
    count++;
    idx += needle.length;
  }
  return count;
}

function getEffectiveBannerUrl(opts: RebrandOptions): string {
  if (opts.startImageUrl) return opts.startImageUrl;
  return `https://raw.githubusercontent.com/${opts.githubUsername}/${opts.repoName}/${opts.branchName}/${EXPORTED_BANNER_REPO_PATH}`;
}

function buildReadme(opts: RebrandOptions): string {
  const repoPath = `${opts.githubUsername}/${opts.repoName}`;
  const repoUrl = `https://github.com/${repoPath}`;
  const ownerHandle = extractTelegramHandle(opts.ownerUsername, 'PREMGUPTA2M');
  const ownerUrl = `https://t.me/${ownerHandle}`;
  const bannerRef = opts.startImageUrl || `./${EXPORTED_BANNER_REPO_PATH}`;

  return `<p align="center">
  <img src="${bannerRef}" alt="${opts.botName}" width="100%" />
</p>

<h1 align="center">${opts.botName}</h1>

<p align="center">
  High-Performance, Ultra-Low Latency Telegram Voice Chat Music Bot written in <b>Go</b>.
</p>

<p align="center">
  <a href="${repoUrl}/stargazers">
    <img src="https://img.shields.io/github/stars/${repoPath}?style=for-the-badge&logo=github&color=00E5FF&labelColor=0D1117" alt="GitHub Stars" />
  </a>
  <a href="${repoUrl}/network/members">
    <img src="https://img.shields.io/github/forks/${repoPath}?style=for-the-badge&logo=github&color=6366F1&labelColor=0D1117" alt="GitHub Forks" />
  </a>
  <a href="${repoUrl}/blob/${opts.branchName}/LICENSE">
    <img src="https://img.shields.io/badge/License-GPL--3.0-22C55E?style=for-the-badge&labelColor=0D1117" alt="GPL-3.0 License" />
  </a>
  <a href="${opts.supportChat}">
    <img src="https://img.shields.io/badge/Telegram-Support%20Group-26A69A?style=for-the-badge&logo=telegram&logoColor=white&labelColor=0D1117" alt="Support Group" />
  </a>
  <a href="${opts.supportChannel}">
    <img src="https://img.shields.io/badge/Telegram-Updates%20Channel-0288D1?style=for-the-badge&logo=telegram&logoColor=white&labelColor=0D1117" alt="Updates Channel" />
  </a>
  <a href="${ownerUrl}">
    <img src="https://img.shields.io/badge/Owner-${encodeURIComponent(opts.ownerUsername)}-4F46E5?style=for-the-badge&logo=telegram&logoColor=white&labelColor=0D1117" alt="Owner" />
  </a>
</p>

---

## Features

- **Go + Native \`ntgcalls\` Audio Engine:** Ultra-low latency Telegram voice chat playback with low RAM usage.
- **Multi-Assistant Load Balancing:** Supports multiple assistant sessions concurrently across groups.
- **Multi-Platform Streaming:** Plays audio from YouTube, Spotify, SoundCloud, and direct Telegram audio files.
- **Localized Interface:** Built-in English and Hindi locale strings with inline playback controls.
- **Cloud-Ready Deployment:** Pre-configured for Render, Docker, Koyeb, Railway, Heroku, and VPS (\`systemd\`).

## One-Click Deploy

<p align="center">
  <a href="https://render.com/deploy?repo=${repoUrl}">
    <img src="https://render.com/images/deploy-to-render-button.svg" alt="Deploy to Render" />
  </a>
  <a href="https://heroku.com/deploy?template=${repoUrl}">
    <img src="https://www.herokucdn.com/deploy/button.svg" alt="Deploy to Heroku" />
  </a>
  <a href="https://railway.com/new/template?template=${repoUrl}">
    <img src="https://railway.com/button.svg" alt="Deploy on Railway" />
  </a>
  <a href="https://app.koyeb.com/deploy?type=git&repository=${repoPath}&branch=${opts.branchName}&name=${opts.serviceName}&service_type=worker&env[API_ID]=&env[API_HASH]=&env[TOKEN]=&env[MONGO_DB_URI]=&env[STRING_SESSION]=&env[OWNER_ID]=">
    <img src="https://www.koyeb.com/static/images/deploy/button.svg" alt="Deploy to Koyeb" />
  </a>
</p>

## Environment Variables (Render / Docker / VPS)

All sensitive credentials in \`sample.env\`, \`app.json\`, and \`render.yaml\` are intentionally left **blank**. Fill them securely in your hosting dashboard's Environment Variables panel:

| Variable | Required | Default | Description |
| :--- | :---: | :--- | :--- |
| \`API_ID\` | **Yes** | *(blank)* | Telegram API ID from [my.telegram.org](https://my.telegram.org) |
| \`API_HASH\` | **Yes** | *(blank)* | Telegram API Hash from [my.telegram.org](https://my.telegram.org) |
| \`TOKEN\` | **Yes** | *(blank)* | Telegram Bot Token from [@BotFather](https://t.me/BotFather) |
| \`MONGO_DB_URI\` | **Yes** | *(blank)* | MongoDB connection string |
| \`STRING_SESSION\` | **Yes** | *(blank)* | Assistant Pyrogram string session |
| \`OWNER_ID\` | **Yes** | *(blank)* | Your numeric Telegram User ID (fill on Render) |
| \`OWNER_USERNAME\` | No | \`${ownerHandle}\` | Owner Telegram username |
| \`DB_NAME\` | No | \`${opts.dbName}\` | MongoDB database name |
| \`LOGGER_ID\` | No | *(blank)* | Log group/channel ID |
| \`SUPPORT_CHAT\` | No | \`${opts.supportChat}\` | Telegram support group link |
| \`SUPPORT_CHANNEL\` | No | \`${opts.supportChannel}\` | Telegram updates channel link |
| \`START_IMAGES\` | No | Banner asset URL | Custom start command banner URL |

## Quick Start (Docker / VPS)

\`\`\`bash
git clone ${repoUrl}.git
cd ${opts.repoName}
cp sample.env .env
# Fill in your secret values inside .env
docker compose up -d --build
docker compose logs -f ${opts.serviceName}
\`\`\`

## Community & Maintainer

- **Owner:** [${opts.ownerUsername}](${ownerUrl})
- **Updates Channel:** [${opts.supportChannel}](${opts.supportChannel})
- **Support Group:** [${opts.supportChat}](${opts.supportChat})

## License & Attribution

This repository is distributed under the **GNU General Public License v3.0 (GPL-3.0)** — see [LICENSE](./LICENSE).
Based on upstream open-source work by [Kanha-Team/KanhaMusic](https://github.com/Kanha-Team/KanhaMusic) (Copyright (C) 2026 Kanha). Customized and maintained for **${opts.botName}** by **${opts.ownerUsername}**.
`;
}

function buildSampleEnv(opts: RebrandOptions): string {
  const ownerHandle = extractTelegramHandle(opts.ownerUsername, 'PREMGUPTA2M');
  const bannerUrl = getEffectiveBannerUrl(opts);

  return `# ===== REQUIRED (Fill these in Render / .env — NEVER commit real secrets) =====
API_ID=
API_HASH=
TOKEN=
MONGO_DB_URI=
DB_NAME=${opts.dbName}
STRING_SESSIONS=
SESSION_TYPE=pyrogram

# ===== OWNER / LOGS =====
LOGGER_ID=
OWNER_ID=
OWNER_USERNAME=${ownerHandle}
DEV_URL=https://t.me/${ownerHandle}

# ===== LIMITS =====
DURATION_LIMIT=42000
QUEUE_LIMIT=24
MAX_AUTH_USERS=25

# ===== BEHAVIOUR =====
LEAVE_ON_DEMOTED=false
SET_CMDS=false
DEFAULT_LANG=en
DISABLE_COLOUR=false
ENABLE_SPOILER=false
ENABLE_PPROF=false
EFFECT_IDS=

# ===== IMAGES =====
START_IMAGES=${bannerUrl}
PING_IMG_URL=${bannerUrl}
REPO_IMG_URL=${bannerUrl}

# ===== SUPPORT =====
SUPPORT_CHAT=${opts.supportChat}
SUPPORT_CHANNEL=${opts.supportChannel}

# ===== API / COOKIES =====
COOKIES_LINK=
RITESH_API_URL=https://api.riteshyt.in
RITESH_API_KEY=
`;
}

function buildRenderYaml(opts: RebrandOptions): string {
  const ownerHandle = extractTelegramHandle(opts.ownerUsername, 'PREMGUPTA2M');
  const bannerUrl = getEffectiveBannerUrl(opts);

  return `services:
  - type: worker
    name: ${opts.serviceName}
    env: docker
    dockerfilePath: Dockerfile
    dockerContext: .
    autoDeploy: false
    envVars:
      - key: API_ID
        sync: false
      - key: API_HASH
        sync: false
      - key: TOKEN
        sync: false
      - key: MONGO_DB_URI
        sync: false
      - key: STRING_SESSION
        sync: false
      - key: OWNER_ID
        sync: false
      - key: LOGGER_ID
        sync: false
      - key: OWNER_USERNAME
        value: ${ownerHandle}
      - key: DEV_URL
        value: https://t.me/${ownerHandle}
      - key: DB_NAME
        value: ${opts.dbName}
      - key: SUPPORT_CHAT
        value: ${opts.supportChat}
      - key: SUPPORT_CHANNEL
        value: ${opts.supportChannel}
      - key: START_IMAGES
        value: ${bannerUrl}
      - key: PING_IMG_URL
        value: ${bannerUrl}
      - key: REPO_IMG_URL
        value: ${bannerUrl}
      - key: DURATION_LIMIT
        value: "4200"
      - key: QUEUE_LIMIT
        value: "24"
`;
}

function buildAppJson(originalContent: string, opts: RebrandOptions): string {
  const parsed = JSON.parse(originalContent) as {
    name: string;
    description: string;
    keywords: string[];
    repository: string;
    website: string;
    stack: string;
    env: Record<string, {description: string; value: string; required?: boolean}>;
  };

  const repoUrl = `https://github.com/${opts.githubUsername}/${opts.repoName}`;
  const ownerHandle = extractTelegramHandle(opts.ownerUsername, 'PREMGUPTA2M');
  const bannerUrl = getEffectiveBannerUrl(opts);

  parsed.name = opts.repoName;
  parsed.description = `${opts.botName} — high-performance Telegram voice chat music bot written in Go.`;
  parsed.repository = repoUrl;
  parsed.website = opts.supportChannel;

  if (parsed.env.API_ID) parsed.env.API_ID.value = '';
  if (parsed.env.API_HASH) parsed.env.API_HASH.value = '';
  if (parsed.env.TOKEN) parsed.env.TOKEN.value = '';
  if (parsed.env.MONGO_DB_URI) parsed.env.MONGO_DB_URI.value = '';
  if (parsed.env.STRING_SESSION) parsed.env.STRING_SESSION.value = '';
  if (parsed.env.OWNER_ID) parsed.env.OWNER_ID.value = '';
  if (parsed.env.LOGGER_ID) parsed.env.LOGGER_ID.value = '';
  if (parsed.env.RITESH_API_KEY) parsed.env.RITESH_API_KEY.value = '';
  if (parsed.env.DB_NAME) parsed.env.DB_NAME.value = opts.dbName;
  if (parsed.env.START_IMAGES) parsed.env.START_IMAGES.value = bannerUrl;
  if (parsed.env.PING_IMG_URL) parsed.env.PING_IMG_URL.value = bannerUrl;
  if (parsed.env.REPO_IMG_URL) parsed.env.REPO_IMG_URL.value = bannerUrl;
  if (parsed.env.SUPPORT_CHAT) parsed.env.SUPPORT_CHAT.value = opts.supportChat;
  if (parsed.env.SUPPORT_CHANNEL) parsed.env.SUPPORT_CHANNEL.value = opts.supportChannel;
  if (parsed.env.OWNER_USERNAME) parsed.env.OWNER_USERNAME.value = ownerHandle;
  if (parsed.env.DEV_URL) parsed.env.DEV_URL.value = `https://t.me/${ownerHandle}`;

  return JSON.stringify(parsed, null, 4) + '\n';
}

interface RebrandResult {
  files: Array<{relPath: string; content: Buffer | string}>;
  preview: PreviewResponse;
}

function runRebrand(opts: RebrandOptions): RebrandResult {
  const repoPath = `${opts.githubUsername}/${opts.repoName}`;
  const repoUrl = `https://github.com/${repoPath}`;
  const ownerHandle = extractTelegramHandle(opts.ownerUsername, 'PREMGUPTA2M');
  const supportChannelHandle = extractTelegramHandle(opts.supportChannel, 'PrimeXmusicupdates');
  const bannerUrl = getEffectiveBannerUrl(opts);

  const absFiles = listFilesRecursively(REPO_TEMPLATE_DIR);
  const outputFiles: Array<{relPath: string; content: Buffer | string}> = [];
  const changes: FileChangePreview[] = [];

  let totalReplacements = 0;

  for (const absPath of absFiles) {
    const relPath = path.relative(REPO_TEMPLATE_DIR, absPath).replace(/\\/g, '/');

    if (!isTextFile(relPath)) {
      // Keep LICENSE, go.sum, and any binary assets intact (GPL-3.0 compliant)
      outputFiles.push({relPath, content: fs.readFileSync(absPath)});
      continue;
    }

    const original = fs.readFileSync(absPath, 'utf8');
    let updated = original;
    let fileCount = 0;
    let summary = 'Updated branding references';
    let beforeSample = '';
    let afterSample = '';

    const replaceAllTracked = (from: string, to: string) => {
      const c = countOccurrences(updated, from);
      if (c > 0) {
        if (!beforeSample) {
          beforeSample = from;
          afterSample = to;
        }
        updated = updated.split(from).join(to);
        fileCount += c;
      }
    };

    if (relPath === 'README.md') {
      updated = buildReadme(opts);
      fileCount = 1;
      summary = 'Rebuilt README with banner, badges, deploy links & GPL-3.0 credit';
      beforeSample = 'Kanha-Team/KanhaMusic · MeowClone';
      afterSample = `${repoPath} · ${opts.botName}`;
    } else if (relPath === 'sample.env') {
      updated = buildSampleEnv(opts);
      fileCount = 8;
      summary = 'Blanked API_ID, API_HASH, OWNER_ID & set Prime X Music defaults';
      beforeSample = 'OWNER_ID=8617644501 · DB_NAME=MeowMusic';
      afterSample = `OWNER_ID= · DB_NAME=${opts.dbName}`;
    } else if (relPath === 'render.yaml') {
      updated = buildRenderYaml(opts);
      fileCount = 6;
      summary = 'Updated service name, DB_NAME, support links & banner env vars';
      beforeSample = 'name: kanhamusic · value: MeowMusic';
      afterSample = `name: ${opts.serviceName} · value: ${opts.dbName}`;
    } else if (relPath === 'app.json') {
      updated = buildAppJson(original, opts);
      fileCount = 9;
      summary = 'Cleared sample secrets & updated repo/support/banner metadata';
      beforeSample = '"name": "KanhaMusic" · "value": "8617644501"';
      afterSample = `"name": "${opts.repoName}" · "value": ""`;
    } else if (relPath === '.koyeb.yaml') {
      replaceAllTracked('repository: Kanha-Team/KanhaMusic', `repository: ${repoPath}`);
      replaceAllTracked('branch: dev', `branch: ${opts.branchName}`);
      replaceAllTracked('name: kanhamusic', `name: ${opts.serviceName}`);
      summary = 'Updated Koyeb service name, branch & repository';
    } else if (relPath === 'docker-compose.yml') {
      replaceAllTracked('kanhamusic:', `${opts.serviceName}:`);
      replaceAllTracked('container_name: kanhamusic', `container_name: ${opts.serviceName}`);
      summary = 'Renamed Docker Compose service and container';
    } else if (relPath === 'go.mod') {
      replaceAllTracked('module KanhaMusic', `module ${opts.repoName}`);
      summary = 'Renamed Go module declaration (kept local Meow alias intact)';
    } else if (relPath === 'config/config.go') {
      replaceAllTracked(
        'DBName        = getEnv("DB_NAME", "MeowMusic")',
        `DBName        = getEnv("DB_NAME", "${escapeGoString(opts.dbName)}")`,
      );
      replaceAllTracked(
        'OwnerUsername = getEnv("OWNER_USERNAME", "")',
        `OwnerUsername = getEnv("OWNER_USERNAME", "${escapeGoString(ownerHandle)}")`,
      );
      replaceAllTracked(
        'DevURL        = getEnv("DEV_URL", getEnv("DEVELOPER_URL", ""))',
        `DevURL        = getEnv("DEV_URL", getEnv("DEVELOPER_URL", "https://t.me/${escapeGoString(ownerHandle)}"))`,
      );
      replaceAllTracked(
        'SupportChat    = getEnv("SUPPORT_CHAT", "https://t.me/MeowClone")',
        `SupportChat    = getEnv("SUPPORT_CHAT", "${escapeGoString(opts.supportChat)}")`,
      );
      replaceAllTracked(
        'SupportChannel = getEnv("SUPPORT_CHANNEL", "https://t.me/Meowcloner")',
        `SupportChannel = getEnv("SUPPORT_CHANNEL", "${escapeGoString(opts.supportChannel)}")`,
      );
      replaceAllTracked(
        '"https://telegra.ph/file/91533956c91d0fd7c9f20.jpg"',
        `"${escapeGoString(bannerUrl)}"`,
      );
      replaceAllTracked(
        '"https://yukiapi.site/file/6RldzdNt"',
        `"${escapeGoString(bannerUrl)}"`,
      );
      replaceAllTracked('https://github.com/Kanha-Team/KanhaMusic', repoUrl);
      replaceAllTracked('"KanhaMusic/', `"${opts.repoName}/`);
      replaceAllTracked('● KanhaMusic', `● ${opts.botName}`);
      summary = 'Updated DB_NAME, owner, support links, banner fallback & imports';
    } else if (relPath === 'kanha/core/clients.go') {
      replaceAllTracked(
        'assistant.Client.JoinChannel("MeowMusic")',
        `assistant.Client.JoinChannel("${escapeGoString(supportChannelHandle)}")`,
      );
      replaceAllTracked('https://github.com/Kanha-Team/KanhaMusic', repoUrl);
      replaceAllTracked('"KanhaMusic/', `"${opts.repoName}/`);
      replaceAllTracked('● KanhaMusic', `● ${opts.botName}`);
      summary = 'Updated assistant auto-join channel & module imports';
    } else if (relPath === 'kanha/modules/download.go') {
      replaceAllTracked(
        'devURL = "https://t.me/Team-Kanha"',
        `devURL = "https://t.me/${escapeGoString(ownerHandle)}"`,
      );
      replaceAllTracked(
        'botName := "Kanha Music"',
        `botName := "${escapeGoString(opts.botName)}"`,
      );
      replaceAllTracked('https://t.me/MeowCloner', opts.supportChannel);
      replaceAllTracked('https://t.me/MeowClone', opts.supportChat);
      replaceAllTracked('https://github.com/Kanha-Team/KanhaMusic', repoUrl);
      replaceAllTracked('"KanhaMusic/', `"${opts.repoName}/`);
      replaceAllTracked('● KanhaMusic', `● ${opts.botName}`);
      replaceAllTracked('Love From KanhaMusic', `Love From ${opts.botName}`);
      summary = 'Updated bot name fallback, developer URL & module imports';
    } else if (relPath === '.github/CODEOWNERS') {
      replaceAllTracked('KanhaMusic', opts.repoName);
      replaceAllTracked('@Kanha-Team', `@${opts.githubUsername}`);
      summary = 'Updated repository code owners';
    } else if (relPath === '.github/CODE_OF_CONDUCT.md') {
      replaceAllTracked('KanhaMusic', opts.botName);
      replaceAllTracked('[@MeowClone](https://t.me/MeowClone)', `[${opts.ownerUsername}](https://t.me/${ownerHandle})`);
      summary = 'Updated maintainer contact in Code of Conduct';
    } else if (relPath === '.github/FUNDING.yml') {
      replaceAllTracked('Kanha-Team', opts.githubUsername);
      replaceAllTracked('https://t.me/MeowClone', opts.supportChat);
      replaceAllTracked('https://t.me/MeowCloner', opts.supportChannel);
      summary = 'Updated GitHub funding links';
    } else {
      // Standard safe replacement across Go files, scripts, and GitHub templates
      replaceAllTracked('https://github.com/Kanha-Team/KanhaMusic', repoUrl);
      replaceAllTracked('Kanha-Team/KanhaMusic', repoPath);
      replaceAllTracked('"KanhaMusic/', `"${opts.repoName}/`);
      replaceAllTracked('● KanhaMusic', `● ${opts.botName}`);
      replaceAllTracked('[KanhaMusic]', `[${opts.botName}]`);
      replaceAllTracked('# KanhaMusic -', `# ${opts.botName} -`);
      replaceAllTracked('Description=KanhaMusic', `Description=${opts.botName}`);
      replaceAllTracked('KanhaMusic binary', `${opts.botName} binary`);
      replaceAllTracked('Starting KanhaMusic', `Starting ${opts.botName}`);
      replaceAllTracked('starting KanhaMusic', `starting ${opts.botName}`);
      replaceAllTracked('KanhaMusic CI', `${opts.botName} CI`);
      replaceAllTracked('KanhaMusic!', `${opts.botName}!`);
      replaceAllTracked('improve KanhaMusic', `improve ${opts.botName}`);
      replaceAllTracked('for KanhaMusic', `for ${opts.botName}`);
      replaceAllTracked('https://t.me/MeowCloner', opts.supportChannel);
      replaceAllTracked('https://t.me/MeowClone', opts.supportChat);
      if (relPath.endsWith('.go')) {
        summary = 'Updated Go import path & repository header URL';
      } else if (relPath.endsWith('.sh')) {
        summary = 'Updated script display labels';
      }
    }

    if (updated !== original) {
      totalReplacements += Math.max(fileCount, 1);
      changes.push({
        path: relPath,
        category: categorizeFile(relPath),
        replacements: Math.max(fileCount, 1),
        summary,
        beforeSample: beforeSample || 'KanhaMusic',
        afterSample: afterSample || opts.botName,
      });
    }

    outputFiles.push({relPath, content: updated});
  }

  // Inject the newly generated Prime X Music start banner into assets/
  if (fs.existsSync(BANNER_DISK_PATH)) {
    outputFiles.push({
      relPath: EXPORTED_BANNER_REPO_PATH,
      content: fs.readFileSync(BANNER_DISK_PATH),
    });
    changes.unshift({
      path: EXPORTED_BANNER_REPO_PATH,
      category: 'Asset',
      replacements: 1,
      summary: 'Added high-resolution Prime X Music start banner image',
      beforeSample: 'https://yukiapi.site/file/6RldzdNt',
      afterSample: EXPORTED_BANNER_REPO_PATH,
    });
    totalReplacements += 1;
  }

  // Sort high-priority files first for clean reviewer scanning
  const priorityOrder = ['Asset', 'Docs', 'Config', 'Deploy', 'GitHub', 'Go Code'];
  changes.sort((a, b) => {
    const pDiff = priorityOrder.indexOf(a.category) - priorityOrder.indexOf(b.category);
    if (pDiff !== 0) return pDiff;
    return a.path.localeCompare(b.path);
  });

  const sampleEnvPreview = buildSampleEnv(opts);
  const renderYamlPreview = buildRenderYaml(opts);
  const readmePreview = buildReadme(opts);

  return {
    files: outputFiles,
    preview: {
      totalFilesScanned: absFiles.length,
      totalFilesModified: changes.length,
      totalReplacements,
      repoUrl,
      changes,
      sampleEnvPreview,
      renderYamlPreview,
      readmePreview,
      envChecklist: [
        {
          key: 'API_ID',
          required: true,
          valueState: 'Blank (Fill on Render)',
          defaultValue: '',
          note: 'Get from my.telegram.org',
        },
        {
          key: 'API_HASH',
          required: true,
          valueState: 'Blank (Fill on Render)',
          defaultValue: '',
          note: 'Get from my.telegram.org',
        },
        {
          key: 'TOKEN',
          required: true,
          valueState: 'Blank (Fill on Render)',
          defaultValue: '',
          note: 'Create bot via @BotFather',
        },
        {
          key: 'MONGO_DB_URI',
          required: true,
          valueState: 'Blank (Fill on Render)',
          defaultValue: '',
          note: 'MongoDB Atlas connection URI',
        },
        {
          key: 'STRING_SESSION',
          required: true,
          valueState: 'Blank (Fill on Render)',
          defaultValue: '',
          note: 'Assistant Pyrogram string session',
        },
        {
          key: 'OWNER_ID',
          required: true,
          valueState: 'Blank (Fill on Render)',
          defaultValue: '',
          note: 'Your numeric Telegram ID (kept blank by request)',
        },
        {
          key: 'OWNER_USERNAME',
          required: false,
          valueState: 'Default Set',
          defaultValue: ownerHandle,
          note: 'Pre-configured owner username',
        },
        {
          key: 'DB_NAME',
          required: false,
          valueState: 'Default Set',
          defaultValue: opts.dbName,
          note: 'MongoDB database name',
        },
        {
          key: 'SUPPORT_CHAT',
          required: false,
          valueState: 'Default Set',
          defaultValue: opts.supportChat,
          note: 'Support group button link',
        },
        {
          key: 'SUPPORT_CHANNEL',
          required: false,
          valueState: 'Default Set',
          defaultValue: opts.supportChannel,
          note: 'Updates channel & assistant join link',
        },
        {
          key: 'START_IMAGES',
          required: false,
          valueState: 'Default Set',
          defaultValue: bannerUrl,
          note: 'Uses exported banner URL automatically once pushed',
        },
      ],
    },
  };
}

async function startServer() {
  const app = express();
  app.use(express.json({limit: '1mb'}));

  app.get('/api/health', (_req, res) => {
    res.json({
      ok: true,
      templateReady: fs.existsSync(REPO_TEMPLATE_DIR),
      bannerReady: fs.existsSync(BANNER_DISK_PATH),
    });
  });

  app.post('/api/preview', (req, res) => {
    try {
      if (!fs.existsSync(REPO_TEMPLATE_DIR)) {
        res.status(503).json({error: 'Repository template is not available on disk.'});
        return;
      }
      const opts = normalizeOptions(req.body);
      const {preview} = runRebrand(opts);
      res.json(preview);
    } catch (error) {
      console.error('Preview error:', error);
      res.status(500).json({error: 'Failed to generate repository preview.'});
    }
  });

  app.post('/api/download-zip', async (req, res) => {
    try {
      if (!fs.existsSync(REPO_TEMPLATE_DIR)) {
        res.status(503).json({error: 'Repository template is not available on disk.'});
        return;
      }
      const opts = normalizeOptions(req.body);
      const {files} = runRebrand(opts);

      const zip = new JSZip();
      const rootFolder = zip.folder(opts.repoName);
      if (!rootFolder) {
        throw new Error('Could not initialize zip archive folder');
      }

      for (const file of files) {
        rootFolder.file(file.relPath, file.content);
      }

      const zipBuffer = await zip.generateAsync({
        type: 'nodebuffer',
        compression: 'DEFLATE',
        compressionOptions: {level: 6},
      });

      const safeFilename = `${opts.repoName}.zip`;
      res.setHeader('Content-Type', 'application/zip');
      res.setHeader('Content-Disposition', `attachment; filename="${safeFilename}"`);
      res.setHeader('Content-Length', String(zipBuffer.length));
      res.send(zipBuffer);
    } catch (error) {
      console.error('ZIP export error:', error);
      res.status(500).json({error: 'Failed to build repository ZIP archive.'});
    }
  });

  app.get('/api/download-banner', (_req, res) => {
    if (!fs.existsSync(BANNER_DISK_PATH)) {
      res.status(404).json({error: 'Banner image not found.'});
      return;
    }
    res.setHeader('Content-Type', 'image/jpeg');
    res.setHeader('Content-Disposition', 'attachment; filename="prime-x-music-start.jpg"');
    res.sendFile(BANNER_DISK_PATH);
  });

  const isProd = process.env.NODE_ENV === 'production';
  if (!isProd) {
    const {createServer: createViteServer} = await import('vite');
    const vite = await createViteServer({
      server: {middlewareMode: true},
      appType: 'spa',
    });
    app.use(vite.middlewares);
  } else if (fs.existsSync(DIST_DIR)) {
    app.use(express.static(DIST_DIR));
    app.get('*', (_req, res) => {
      res.sendFile(path.resolve(DIST_DIR, 'index.html'));
    });
  }

  const port = Number(process.env.PORT) || 3000;
  app.listen(port, '0.0.0.0', () => {
    console.log(`Prime X Music Repo Studio listening on http://localhost:${port}`);
  });
}

startServer().catch((err) => {
  console.error('Failed to start server:', err);
  process.exit(1);
});
