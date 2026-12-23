import {useCallback, useEffect, useState} from 'react';
import {Download, ExternalLink, ImageDown, RotateCcw} from 'lucide-react';
import {
  DEFAULT_REBRAND_OPTIONS,
  EXPORTED_BANNER_REPO_PATH,
  GENERATED_BANNER_PATH,
  isSafeHttpUrl,
  type PreviewResponse,
  type RebrandOptions,
} from '../shared/rebrandConfig.ts';
import {ChangesInspector} from './components/ChangesInspector.tsx';
import {DeployGuide} from './components/DeployGuide.tsx';

export default function App() {
  const [options, setOptions] = useState<RebrandOptions>(DEFAULT_REBRAND_OPTIONS);
  const [preview, setPreview] = useState<PreviewResponse | null>(null);
  const [loadingPreview, setLoadingPreview] = useState<boolean>(true);
  const [downloadingZip, setDownloadingZip] = useState<boolean>(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [bannerError, setBannerError] = useState<boolean>(false);

  const fetchPreview = useCallback(async (opts: RebrandOptions) => {
    setLoadingPreview(true);
    setErrorMsg(null);
    try {
      const response = await fetch('/api/preview', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify(opts),
      });
      if (!response.ok) {
        const err = (await response.json().catch(() => ({}))) as {error?: string};
        throw new Error(err.error || 'Could not refresh repository preview.');
      }
      const data = (await response.json()) as PreviewResponse;
      setPreview(data);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Preview request failed.');
    } finally {
      setLoadingPreview(false);
    }
  }, []);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void fetchPreview(options);
    }, 280);
    return () => window.clearTimeout(timer);
  }, [options, fetchPreview]);

  const updateField = <K extends keyof RebrandOptions>(key: K, value: RebrandOptions[K]) => {
    setOptions((prev) => ({...prev, [key]: value}));
  };

  const handleDownloadZip = async () => {
    setDownloadingZip(true);
    setErrorMsg(null);
    try {
      const response = await fetch('/api/download-zip', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify(options),
      });
      if (!response.ok) {
        const err = (await response.json().catch(() => ({}))) as {error?: string};
        throw new Error(err.error || 'Failed to build ZIP archive.');
      }
      const blob = await response.blob();
      const url = window.URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = `${options.repoName.trim() || 'PrimeXMusic'}.zip`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.URL.revokeObjectURL(url);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'ZIP download failed.');
    } finally {
      setDownloadingZip(false);
    }
  };

  const handleReset = () => {
    setOptions(DEFAULT_REBRAND_OPTIONS);
  };

  const repoDisplayPath = `${options.githubUsername.trim() || 'YOUR_USERNAME'}/${options.repoName.trim() || 'PrimeXMusic'}`;

  return (
    <div className="min-h-screen bg-[#090B10] text-slate-100">
      {/* Top Bar Contract: 3 zones, single line, gap-8 */}
      <header className="sticky top-0 z-30 border-b border-slate-800/80 bg-[#090B10]/90 backdrop-blur-md">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between gap-8 px-5 sm:px-6">
          <a
            href="#artwork"
            className="font-display text-base font-bold tracking-tight text-white whitespace-nowrap shrink-0"
          >
            Prime X Music
          </a>

          <nav className="hidden md:flex items-center gap-6 text-sm font-medium text-slate-400">
            <a
              href="#artwork"
              className="hover:text-white transition-colors whitespace-nowrap shrink-0"
            >
              Artwork
            </a>
            <a
              href="#branding"
              className="hover:text-white transition-colors whitespace-nowrap shrink-0"
            >
              Branding
            </a>
            <a
              href="#changes"
              className="hover:text-white transition-colors whitespace-nowrap shrink-0"
            >
              Changes
            </a>
            <a
              href="#deploy"
              className="hover:text-white transition-colors whitespace-nowrap shrink-0"
            >
              Deploy
            </a>
          </nav>

          <button
            type="button"
            onClick={handleDownloadZip}
            disabled={downloadingZip || !preview}
            className="inline-flex items-center gap-2 rounded-lg bg-cyan-400 px-4 py-2 text-xs font-semibold text-slate-950 transition-colors hover:bg-cyan-300 disabled:opacity-50 whitespace-nowrap shrink-0 cursor-pointer"
          >
            <Download className="h-3.5 w-3.5" />
            {downloadingZip ? 'Building ZIP...' : 'Download ZIP'}
          </button>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-5 sm:px-6">
        {/* Hero & Generated Start Artwork */}
        <section id="artwork" className="scroll-mt-20 py-10 sm:py-12">
          <div className="grid gap-8 lg:grid-cols-12 items-stretch">
            <div className="lg:col-span-5 flex flex-col justify-between gap-6">
              <div>
                <p className="text-xs text-slate-400">
                  Go Music Bot · Source: Kanha-Team/KanhaMusic · GPL-3.0
                </p>
                <h1 className="mt-3 font-display text-3xl sm:text-4xl font-bold tracking-tight text-white [text-wrap:balance]">
                  Prime X Music repository ready for GitHub
                </h1>
                <p className="mt-3 text-sm leading-relaxed text-slate-400">
                  All branding, Telegram links, README badges, Go module imports, and Render settings
                  are updated in one exportable archive. Secret keys and{' '}
                  <code className="text-slate-200">OWNER_ID</code> remain blank for Render.
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-3">
                <button
                  type="button"
                  onClick={handleDownloadZip}
                  disabled={downloadingZip || !preview}
                  className="inline-flex items-center gap-2 rounded-lg bg-cyan-400 px-5 py-2.5 text-sm font-semibold text-slate-950 transition-colors hover:bg-cyan-300 disabled:opacity-50 whitespace-nowrap shrink-0 cursor-pointer"
                >
                  <Download className="h-4 w-4" />
                  {downloadingZip ? 'Packaging Repository...' : `Download ${options.repoName || 'PrimeXMusic'}.zip`}
                </button>
                <a
                  href="/api/download-banner"
                  download="prime-x-music-start.jpg"
                  className="inline-flex items-center gap-2 rounded-lg border border-slate-700 bg-[#10141E] px-4 py-2.5 text-sm font-medium text-slate-200 transition-colors hover:border-slate-600 hover:text-white whitespace-nowrap shrink-0"
                >
                  <ImageDown className="h-4 w-4" />
                  Save Banner
                </a>
              </div>
            </div>

            <div className="lg:col-span-7 flex flex-col">
              <div className="relative overflow-hidden rounded-xl border border-slate-800 bg-[#06080D] aspect-[16/9] lg:h-full lg:aspect-auto min-h-[240px]">
                {!bannerError ? (
                  <img
                    src={GENERATED_BANNER_PATH}
                    alt="Prime X Music high-performance voice audio start banner"
                    referrerPolicy="no-referrer"
                    onError={() => setBannerError(true)}
                    className="h-full w-full object-cover"
                  />
                ) : (
                  <div className="flex h-full w-full flex-col items-center justify-center bg-gradient-to-br from-[#06080D] via-[#0B1424] to-[#06080D] px-6 text-center">
                    <div className="font-display text-2xl font-bold tracking-tight text-white">
                      {options.botName}
                    </div>
                    <div className="mt-1 text-xs text-cyan-300">
                      Start banner included at {EXPORTED_BANNER_REPO_PATH}
                    </div>
                  </div>
                )}
              </div>
              <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-500">
                <span>Start image · Bundled at <code className="text-slate-400">{EXPORTED_BANNER_REPO_PATH}</code></span>
                <span>16:9 HD · Included in ZIP & README</span>
              </div>
            </div>
          </div>

          {/* Full-width summary strip below hero split */}
          <div className="mt-10 grid grid-cols-2 sm:grid-cols-4 border-y border-slate-800/80 divide-y sm:divide-y-0 sm:divide-x divide-slate-800/80">
            <div className="py-5 pr-4">
              <div className="text-xs text-slate-400">Source Files Scanned</div>
              <div className="mt-1 font-mono text-2xl font-semibold text-white tabular-nums">
                {preview ? preview.totalFilesScanned : '—'}
              </div>
            </div>
            <div className="py-5 px-4 sm:px-6">
              <div className="text-xs text-slate-400">Files Updated</div>
              <div className="mt-1 font-mono text-2xl font-semibold text-cyan-300 tabular-nums">
                {preview ? preview.totalFilesModified : '—'}
              </div>
            </div>
            <div className="py-5 pr-4 sm:px-6">
              <div className="text-xs text-slate-400">Replacements Applied</div>
              <div className="mt-1 font-mono text-2xl font-semibold text-white tabular-nums">
                {preview ? preview.totalReplacements : '—'}
              </div>
            </div>
            <div className="py-5 pl-4 sm:pl-6">
              <div className="text-xs text-slate-400">Blank Secrets for Render</div>
              <div className="mt-1 font-mono text-2xl font-semibold text-white tabular-nums">
                6
              </div>
            </div>
          </div>

          {errorMsg && (
            <div
              role="alert"
              className="mt-5 rounded-lg border border-red-500/30 bg-red-950/30 px-4 py-3 text-sm text-red-200"
            >
              {errorMsg}
            </div>
          )}
        </section>

        {/* Branding Configuration Form */}
        <section id="branding" className="scroll-mt-24 border-t border-slate-800/80 py-14">
          <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
            <div>
              <h2 className="font-display text-2xl font-semibold tracking-tight text-white">
                01. Repository & Branding Details
              </h2>
              <p className="mt-1.5 text-sm text-slate-400">
                Pre-filled with your details. Change your GitHub username or repo name anytime before
                exporting to <span className="font-mono text-slate-200">{repoDisplayPath}</span>.
              </p>
            </div>
            <button
              type="button"
              onClick={handleReset}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 bg-[#10141E] px-3.5 py-2 text-xs font-medium text-slate-300 transition-colors hover:border-slate-700 hover:text-white whitespace-nowrap shrink-0 w-fit cursor-pointer"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              Reset Defaults
            </button>
          </div>

          <div className="mt-8 grid gap-x-6 gap-y-5 sm:grid-cols-2 lg:grid-cols-3 rounded-xl border border-slate-800/90 bg-[#10141E] p-6">
            <div>
              <label htmlFor="githubUsername" className="block text-xs font-medium text-slate-300">
                GitHub Username
              </label>
              <input
                id="githubUsername"
                type="text"
                value={options.githubUsername}
                onChange={(e) => updateField('githubUsername', e.target.value)}
                placeholder="your-github-username"
                className="mt-1.5 w-full rounded-lg border border-slate-800 bg-[#090B10] px-3.5 py-2.5 text-sm text-white placeholder:text-slate-600 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
              />
            </div>

            <div>
              <label htmlFor="repoName" className="block text-xs font-medium text-slate-300">
                New Repository Name
              </label>
              <input
                id="repoName"
                type="text"
                value={options.repoName}
                onChange={(e) => updateField('repoName', e.target.value)}
                placeholder="PrimeXMusic"
                className="mt-1.5 w-full rounded-lg border border-slate-800 bg-[#090B10] px-3.5 py-2.5 text-sm text-white placeholder:text-slate-600 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
              />
            </div>

            <div>
              <label htmlFor="botName" className="block text-xs font-medium text-slate-300">
                Bot Display Name
              </label>
              <input
                id="botName"
                type="text"
                value={options.botName}
                onChange={(e) => updateField('botName', e.target.value)}
                placeholder="Prime X Music"
                className="mt-1.5 w-full rounded-lg border border-slate-800 bg-[#090B10] px-3.5 py-2.5 text-sm text-white placeholder:text-slate-600 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
              />
            </div>

            <div>
              <label htmlFor="ownerUsername" className="block text-xs font-medium text-slate-300">
                Owner Telegram Username
              </label>
              <input
                id="ownerUsername"
                type="text"
                value={options.ownerUsername}
                onChange={(e) => updateField('ownerUsername', e.target.value)}
                placeholder="@PREMGUPTA2M"
                className="mt-1.5 w-full rounded-lg border border-slate-800 bg-[#090B10] px-3.5 py-2.5 text-sm text-white placeholder:text-slate-600 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
              />
            </div>

            <div>
              <label htmlFor="supportChannel" className="block text-xs font-medium text-slate-300">
                Updates Channel URL
              </label>
              <input
                id="supportChannel"
                type="url"
                value={options.supportChannel}
                onChange={(e) => updateField('supportChannel', e.target.value)}
                placeholder="https://t.me/PrimeXmusicupdates"
                className="mt-1.5 w-full rounded-lg border border-slate-800 bg-[#090B10] px-3.5 py-2.5 text-sm text-white placeholder:text-slate-600 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
              />
            </div>

            <div>
              <label htmlFor="supportChat" className="block text-xs font-medium text-slate-300">
                Support Group URL
              </label>
              <input
                id="supportChat"
                type="url"
                value={options.supportChat}
                onChange={(e) => updateField('supportChat', e.target.value)}
                placeholder="https://t.me/PrimeXChat07"
                className="mt-1.5 w-full rounded-lg border border-slate-800 bg-[#090B10] px-3.5 py-2.5 text-sm text-white placeholder:text-slate-600 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
              />
            </div>

            <div>
              <label htmlFor="dbName" className="block text-xs font-medium text-slate-300">
                MongoDB Database Name
              </label>
              <input
                id="dbName"
                type="text"
                value={options.dbName}
                onChange={(e) => updateField('dbName', e.target.value)}
                placeholder="PrimeXMusic"
                className="mt-1.5 w-full rounded-lg border border-slate-800 bg-[#090B10] px-3.5 py-2.5 text-sm text-white placeholder:text-slate-600 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
              />
            </div>

            <div>
              <label htmlFor="serviceName" className="block text-xs font-medium text-slate-300">
                Render / Docker Service Name
              </label>
              <input
                id="serviceName"
                type="text"
                value={options.serviceName}
                onChange={(e) => updateField('serviceName', e.target.value)}
                placeholder="primexmusic"
                className="mt-1.5 w-full rounded-lg border border-slate-800 bg-[#090B10] px-3.5 py-2.5 text-sm text-white placeholder:text-slate-600 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
              />
            </div>

            <div>
              <label htmlFor="branchName" className="block text-xs font-medium text-slate-300">
                Default Branch Name
              </label>
              <input
                id="branchName"
                type="text"
                value={options.branchName}
                onChange={(e) => updateField('branchName', e.target.value)}
                placeholder="main"
                className="mt-1.5 w-full rounded-lg border border-slate-800 bg-[#090B10] px-3.5 py-2.5 text-sm text-white placeholder:text-slate-600 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
              />
            </div>

            <div className="sm:col-span-2 lg:col-span-3">
              <label htmlFor="startImageUrl" className="block text-xs font-medium text-slate-300">
                Custom Start Image URL <span className="font-normal text-slate-500">(optional — leave blank to use the generated Prime X Music banner from your repo)</span>
              </label>
              <input
                id="startImageUrl"
                type="url"
                value={options.startImageUrl}
                onChange={(e) => updateField('startImageUrl', e.target.value)}
                placeholder={`https://raw.githubusercontent.com/${repoDisplayPath}/${options.branchName || 'main'}/${EXPORTED_BANNER_REPO_PATH}`}
                className="mt-1.5 w-full rounded-lg border border-slate-800 bg-[#090B10] px-3.5 py-2.5 font-mono text-xs text-white placeholder:text-slate-600 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
              />
            </div>
          </div>
        </section>

        {/* Live Changed Files & Config Previews */}
        <ChangesInspector preview={preview} loading={loadingPreview} />

        {/* Render Checklist & Git Push Guide */}
        <DeployGuide options={options} preview={preview} />
      </main>

      <footer className="border-t border-slate-800/80 py-8">
        <div className="mx-auto flex max-w-6xl flex-col gap-3 px-5 sm:flex-row sm:items-center sm:justify-between sm:px-6 text-xs text-slate-500">
          <div>
            {options.botName} · Maintained by {options.ownerUsername} · GPL-3.0 upstream credit preserved
          </div>
          <div className="flex items-center gap-5">
            {isSafeHttpUrl(options.supportChannel) && options.supportChannel.trim() && (
              <a
                href={options.supportChannel}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 hover:text-slate-300 transition-colors"
              >
                Updates Channel
                <ExternalLink className="h-3 w-3" />
              </a>
            )}
            {isSafeHttpUrl(options.supportChat) && options.supportChat.trim() && (
              <a
                href={options.supportChat}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 hover:text-slate-300 transition-colors"
              >
                Support Group
                <ExternalLink className="h-3 w-3" />
              </a>
            )}
          </div>
        </div>
      </footer>
    </div>
  );
}
