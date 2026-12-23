import {useMemo, useState} from 'react';
import {Check, Copy, Download, Search} from 'lucide-react';
import type {FileChangePreview, PreviewResponse} from '../../shared/rebrandConfig.ts';

interface ChangesInspectorProps {
  preview: PreviewResponse | null;
  loading: boolean;
}

const CATEGORIES: Array<'All' | FileChangePreview['category']> = [
  'All',
  'Asset',
  'Docs',
  'Config',
  'Deploy',
  'GitHub',
  'Go Code',
];

type CodeTab = 'sample.env' | 'render.yaml' | 'README.md';

export function ChangesInspector({preview, loading}: ChangesInspectorProps) {
  const [activeCategory, setActiveCategory] = useState<'All' | FileChangePreview['category']>('All');
  const [searchQuery, setSearchQuery] = useState('');
  const [codeTab, setCodeTab] = useState<CodeTab>('README.md');
  const [copiedTab, setCopiedTab] = useState<CodeTab | null>(null);

  const filteredChanges = useMemo(() => {
    if (!preview) return [];
    const q = searchQuery.trim().toLowerCase();
    return preview.changes.filter((item) => {
      if (activeCategory !== 'All' && item.category !== activeCategory) return false;
      if (!q) return true;
      return (
        item.path.toLowerCase().includes(q) ||
        item.summary.toLowerCase().includes(q) ||
        item.beforeSample.toLowerCase().includes(q) ||
        item.afterSample.toLowerCase().includes(q)
      );
    });
  }, [preview, activeCategory, searchQuery]);

  const activeCodeContent = useMemo(() => {
    if (!preview) return '';
    if (codeTab === 'sample.env') return preview.sampleEnvPreview;
    if (codeTab === 'render.yaml') return preview.renderYamlPreview;
    return preview.readmePreview;
  }, [preview, codeTab]);

  const handleCopyCode = async () => {
    if (!activeCodeContent) return;
    try {
      await navigator.clipboard.writeText(activeCodeContent);
      setCopiedTab(codeTab);
      window.setTimeout(() => setCopiedTab(null), 1800);
    } catch {
      // Clipboard unavailable in restricted context
    }
  };

  const handleDownloadCode = () => {
    if (!activeCodeContent) return;
    const blob = new Blob([activeCodeContent], {type: 'text/plain;charset=utf-8'});
    const url = window.URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = codeTab;
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.URL.revokeObjectURL(url);
  };

  return (
    <section id="changes" className="scroll-mt-24 border-t border-slate-800/80 py-14">
      <div className="flex flex-col gap-6 lg:flex-row lg:items-end lg:justify-between">
        <div>
          <h2 className="font-display text-2xl font-semibold tracking-tight text-white">
            02. Changed Files & Generated Configs
          </h2>
          <p className="mt-1.5 max-w-2xl text-sm text-slate-400">
            Every modification is generated directly from the upstream Go repository while preserving
            the GPL-3.0 license and internal package structure so Docker builds cleanly.
          </p>
        </div>

        <div className="relative w-full lg:w-72">
          <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-500" />
          <input
            type="text"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Filter file paths or summaries"
            aria-label="Filter changed files"
            className="w-full rounded-lg border border-slate-800 bg-[#10141E] py-2 pr-3 pl-9 text-sm text-slate-100 placeholder:text-slate-500 focus:border-cyan-400/70 focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-400/30"
          />
        </div>
      </div>

      {/* Category Filter Segmented Control */}
      <div className="mt-6 flex flex-wrap items-center gap-1 rounded-lg bg-[#10141E] p-1 w-fit border border-slate-800/90">
        {CATEGORIES.map((cat) => {
          const active = activeCategory === cat;
          const count = !preview
            ? 0
            : cat === 'All'
              ? preview.changes.length
              : preview.changes.filter((c) => c.category === cat).length;
          return (
            <button
              key={cat}
              type="button"
              onClick={() => setActiveCategory(cat)}
              className={`rounded-md px-3 py-1.5 text-xs font-medium whitespace-nowrap shrink-0 transition-colors cursor-pointer ${
                active
                  ? 'bg-cyan-400/15 text-cyan-300'
                  : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              {cat}{' '}
              <span className="font-mono text-[11px] opacity-75 tabular-nums">{count}</span>
            </button>
          );
        })}
      </div>

      {/* File Changes Table */}
      <div className="mt-4 overflow-hidden rounded-xl border border-slate-800/90 bg-[#10141E]">
        <div className="max-h-[420px] overflow-auto">
          <table className="w-full min-w-[680px] border-collapse text-left text-sm">
            <thead className="sticky top-0 z-10 border-b border-slate-800 bg-[#0D111A] text-xs font-medium text-slate-400">
              <tr>
                <th className="py-3 pr-4 pl-5">File Path</th>
                <th className="py-3 px-4">Type</th>
                <th className="py-3 px-4">Change Summary</th>
                <th className="py-3 pr-5 pl-4 text-right">Updates</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70">
              {loading && !preview ? (
                Array.from({length: 6}).map((_, idx) => (
                  <tr key={idx} className="h-11">
                    <td className="px-5 py-2.5">
                      <div className="h-3.5 w-48 animate-pulse rounded bg-slate-800" />
                    </td>
                    <td className="px-4 py-2.5">
                      <div className="h-3.5 w-16 animate-pulse rounded bg-slate-800" />
                    </td>
                    <td className="px-4 py-2.5">
                      <div className="h-3.5 w-72 animate-pulse rounded bg-slate-800" />
                    </td>
                    <td className="px-5 py-2.5 text-right">
                      <div className="ml-auto h-3.5 w-8 animate-pulse rounded bg-slate-800" />
                    </td>
                  </tr>
                ))
              ) : filteredChanges.length === 0 ? (
                <tr>
                  <td colSpan={4} className="px-5 py-10 text-center text-sm text-slate-400">
                    No modified files match your current filter.
                  </td>
                </tr>
              ) : (
                filteredChanges.map((item) => (
                  <tr
                    key={item.path}
                    className="transition-colors hover:bg-slate-800/35"
                  >
                    <td className="py-2.5 pr-4 pl-5 font-mono text-xs text-slate-100">
                      {item.path}
                    </td>
                    <td className="py-2.5 px-4 text-xs text-slate-400 whitespace-nowrap">
                      {item.category}
                    </td>
                    <td className="py-2.5 px-4 text-xs text-slate-300">
                      <div>{item.summary}</div>
                      {item.beforeSample && item.afterSample && (
                        <div className="mt-0.5 truncate max-w-md font-mono text-[11px] text-slate-500">
                          {item.beforeSample} → <span className="text-cyan-300/90">{item.afterSample}</span>
                        </div>
                      )}
                    </td>
                    <td className="py-2.5 pr-5 pl-4 text-right font-mono text-xs text-slate-300 tabular-nums">
                      {item.replacements}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Generated Config File Preview */}
      <div className="mt-10">
        <div className="flex flex-wrap items-center justify-between gap-4 border-b border-slate-800 pb-3">
          <div className="flex items-center gap-1 rounded-lg bg-[#10141E] p-1 border border-slate-800/90">
            {(['sample.env', 'render.yaml', 'README.md'] as CodeTab[]).map((tab) => (
              <button
                key={tab}
                type="button"
                onClick={() => setCodeTab(tab)}
                className={`rounded-md px-3 py-1.5 font-mono text-xs whitespace-nowrap shrink-0 transition-colors cursor-pointer ${
                  codeTab === tab
                    ? 'bg-cyan-400/15 text-cyan-300'
                    : 'text-slate-400 hover:text-slate-200'
                }`}
              >
                {tab}
              </button>
            ))}
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={handleDownloadCode}
              disabled={!activeCodeContent}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 bg-[#10141E] px-3.5 py-2 text-xs font-medium text-slate-200 transition-colors hover:border-slate-700 hover:text-white disabled:opacity-50 whitespace-nowrap shrink-0 cursor-pointer"
            >
              <Download className="h-3.5 w-3.5" />
              Download {codeTab}
            </button>
            <button
              type="button"
              onClick={handleCopyCode}
              disabled={!activeCodeContent}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-800 bg-[#10141E] px-3.5 py-2 text-xs font-medium text-slate-200 transition-colors hover:border-slate-700 hover:text-white disabled:opacity-50 whitespace-nowrap shrink-0 cursor-pointer"
            >
              {copiedTab === codeTab ? (
                <>
                  <Check className="h-3.5 w-3.5 text-emerald-400" />
                  Copied
                </>
              ) : (
                <>
                  <Copy className="h-3.5 w-3.5" />
                  Copy {codeTab}
                </>
              )}
            </button>
          </div>
        </div>

        <pre className="mt-3 max-h-[360px] overflow-auto rounded-xl border border-slate-800/90 bg-[#0D111A] p-5 font-mono text-xs leading-relaxed text-slate-200">
          {activeCodeContent || 'Loading generated configuration preview...'}
        </pre>
      </div>
    </section>
  );
}
