import {useState} from 'react';
import {Check, Copy} from 'lucide-react';
import type {PreviewResponse, RebrandOptions} from '../../shared/rebrandConfig.ts';

interface DeployGuideProps {
  options: RebrandOptions;
  preview: PreviewResponse | null;
}

export function DeployGuide({options, preview}: DeployGuideProps) {
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  const repoPath = `${options.githubUsername.trim() || 'YOUR_USERNAME'}/${options.repoName.trim() || 'PrimeXMusic'}`;
  const repoUrl = `https://github.com/${repoPath}`;
  const branch = options.branchName.trim() || 'main';

  const gitCommands = `unzip ${options.repoName || 'PrimeXMusic'}.zip
cd ${options.repoName || 'PrimeXMusic'}
git init
git branch -M ${branch}
git add .
git commit -m "Initial commit: ${options.botName || 'Prime X Music'}"
git remote add origin ${repoUrl}.git
git push -u origin ${branch}`;

  const handleCopy = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      window.setTimeout(() => setCopiedKey(null), 1800);
    } catch {
      // Clipboard unavailable in restricted context
    }
  };

  return (
    <section id="deploy" className="scroll-mt-24 border-t border-slate-800/80 py-14">
      <div className="max-w-2xl">
        <h2 className="font-display text-2xl font-semibold tracking-tight text-white">
          03. Render Variables & Push to GitHub
        </h2>
        <p className="mt-1.5 text-sm text-slate-400">
          All private credentials including <code className="text-slate-200">OWNER_ID</code>,{' '}
          <code className="text-slate-200">API_ID</code>, and{' '}
          <code className="text-slate-200">API_HASH</code> stay empty in your repository so you can
          enter them safely inside Render.
        </p>
      </div>

      <div className="mt-8 grid gap-8 lg:grid-cols-12 items-start">
        {/* Render Environment Variables Table */}
        <div className="lg:col-span-7 overflow-hidden rounded-xl border border-slate-800/90 bg-[#10141E]">
          <div className="border-b border-slate-800 px-5 py-3.5 text-xs font-medium text-slate-300">
            Render Environment Checklist
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[460px] border-collapse text-left text-xs">
              <thead className="border-b border-slate-800 bg-[#0D111A] text-slate-400">
                <tr>
                  <th className="py-2.5 pr-4 pl-5 font-medium">Variable</th>
                  <th className="py-2.5 px-4 font-medium">State</th>
                  <th className="py-2.5 pr-5 pl-4 font-medium">Note</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/70">
                {(preview?.envChecklist ?? []).map((item) => (
                  <tr key={item.key} className="hover:bg-slate-800/30">
                    <td className="py-2.5 pr-4 pl-5 font-mono text-slate-100 whitespace-nowrap">
                      {item.key}
                    </td>
                    <td className="py-2.5 px-4 whitespace-nowrap">
                      {item.valueState === 'Blank (Fill on Render)' ? (
                        <span className="text-amber-300">Blank · Fill on Render</span>
                      ) : (
                        <span className="text-emerald-300">Pre-filled</span>
                      )}
                    </td>
                    <td className="py-2.5 pr-5 pl-4 text-slate-400">{item.note}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        {/* Git Push Instructions */}
        <div className="lg:col-span-5 flex flex-col gap-5">
          <div className="rounded-xl border border-slate-800/90 bg-[#10141E] p-5">
            <div className="flex items-center justify-between gap-3">
              <h3 className="font-display text-sm font-semibold text-white">
                Push Commands
              </h3>
              <button
                type="button"
                onClick={() => handleCopy('git', gitCommands)}
                className="inline-flex items-center gap-1.5 rounded-md border border-slate-800 px-2.5 py-1.5 text-xs font-medium text-slate-300 transition-colors hover:border-slate-700 hover:text-white whitespace-nowrap shrink-0 cursor-pointer"
              >
                {copiedKey === 'git' ? (
                  <>
                    <Check className="h-3.5 w-3.5 text-emerald-400" />
                    Copied
                  </>
                ) : (
                  <>
                    <Copy className="h-3.5 w-3.5" />
                    Copy
                  </>
                )}
              </button>
            </div>
            <p className="mt-2 text-xs leading-relaxed text-slate-400">
              Create a new empty repository named{' '}
              <span className="font-mono text-slate-200">{repoPath}</span> on GitHub, extract the
              downloaded ZIP, and run:
            </p>
            <pre className="mt-3 overflow-x-auto rounded-lg border border-slate-800 bg-[#090B10] p-4 font-mono text-[11px] leading-relaxed text-cyan-200/95">
              {gitCommands}
            </pre>
          </div>

          <div className="rounded-xl border border-slate-800/90 bg-[#10141E] p-5 text-xs leading-relaxed text-slate-400">
            <h3 className="font-display text-sm font-semibold text-white">
              License & Source Note
            </h3>
            <p className="mt-2">
              The exported archive keeps the original{' '}
              <span className="font-mono text-slate-200">LICENSE</span> (GPL-3.0) and upstream
              copyright notices from <span className="text-slate-200">Kanha-Team/KanhaMusic</span>{' '}
              intact, as required when redistributing modified GPL-3.0 software.
            </p>
            <p className="mt-2.5">
              After pushing to GitHub, connect the new repository on Render as a Blueprint or Web/Worker
              Docker service and fill in the 6 blank environment variables.
            </p>
          </div>
        </div>
      </div>
    </section>
  );
}
