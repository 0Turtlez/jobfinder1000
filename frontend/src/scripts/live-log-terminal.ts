export interface LogMessage {
  level: 'info' | 'warn' | 'error' | 'system';
  message: string;
  workerId?: number;
  timestamp?: string;
}

const container = document.getElementById(
  'terminalLogs',
) as HTMLDivElement | null;
const autoScrollBtn = document.getElementById(
  'terminalAutoScroll',
) as HTMLButtonElement | null;
const clearBtn = document.getElementById(
  'terminalClear',
) as HTMLButtonElement | null;
const copyBtn = document.getElementById(
  'terminalCopy',
) as HTMLButtonElement | null;
const filterSelect = document.getElementById(
  'terminalFilter',
) as HTMLSelectElement | null;

let isAutoScroll = true;
const maxLines = Number(container?.dataset.maxLines || 500);

const levelStyles: Record<
  LogMessage['level'],
  { badge: string; text: string }
> = {
  system: { badge: 'text-zinc-500 font-bold', text: 'text-zinc-400' },
  info: { badge: 'text-blue-400 font-bold', text: 'text-zinc-200' },
  warn: { badge: 'text-amber-400 font-bold', text: 'text-amber-200' },
  error: { badge: 'text-rose-400 font-bold', text: 'text-rose-300' },
};

export function appendLogEntry(log: LogMessage) {
  if (!container) return;

  const time = log.timestamp || new Date().toISOString().substring(11, 19);
  const style = levelStyles[log.level] || levelStyles.info;
  const workerTag = log.workerId
    ? `[W-${String(log.workerId).padStart(2, '0')}]`
    : '';

  const entry = document.createElement('div');
  entry.className = `terminal-entry flex items-start gap-2 ${style.text}`;
  entry.dataset.level = log.level;

  const currentFilter = filterSelect?.value || 'all';
  if (currentFilter !== 'all' && currentFilter !== log.level) {
    entry.style.display = 'none';
  }

  entry.innerHTML = `
      <span class="text-zinc-600 select-none">[${time}]</span>
      <span class="${style.badge} select-none">[${log.level.toUpperCase()}]</span>
      ${workerTag ? `<span class="text-indigo-400 select-none font-semibold">${workerTag}</span>` : ''}
      <span class="flex-1 break-all">${log.message}</span>
    `;

  container.appendChild(entry);

  if (container.children.length > maxLines) {
    container.firstElementChild?.remove();
  }

  if (isAutoScroll) {
    container.scrollTop = container.scrollHeight;
  }
}

autoScrollBtn?.addEventListener('click', () => {
  isAutoScroll = !isAutoScroll;
  autoScrollBtn.dataset.enabled = String(isAutoScroll);
  autoScrollBtn.textContent = `Auto-Scroll: ${isAutoScroll ? 'ON' : 'OFF'}`;
  autoScrollBtn.className = isAutoScroll
    ? 'px-2 py-0.5 rounded text-[11px] font-mono font-bold bg-zinc-800 text-emerald-400 border border-zinc-700 hover:bg-zinc-700 transition'
    : 'px-2 py-0.5 rounded text-[11px] font-mono font-bold bg-zinc-800 text-zinc-500 border border-zinc-700 hover:bg-zinc-700 transition';

  if (isAutoScroll && container) container.scrollTop = container.scrollHeight;
});

container?.addEventListener('scroll', () => {
  if (!container) return;
  const isAtBottom =
    container.scrollHeight - container.scrollTop <= container.clientHeight + 25;
  if (!isAtBottom && isAutoScroll) {
    isAutoScroll = false;
    if (autoScrollBtn) {
      autoScrollBtn.textContent = 'Auto-Scroll: OFF';
      autoScrollBtn.className =
        'px-2 py-0.5 rounded text-[11px] font-mono font-bold bg-zinc-800 text-zinc-500 border border-zinc-700 hover:bg-zinc-700 transition';
    }
  }
});

clearBtn?.addEventListener('click', () => {
  if (container) container.innerHTML = '';
});

copyBtn?.addEventListener('click', async () => {
  if (!container) return;
  await navigator.clipboard.writeText(container.innerText);
  copyBtn.textContent = 'Copied!';
  setTimeout(() => {
    if (copyBtn) copyBtn.textContent = 'Copy';
  }, 1500);
});

filterSelect?.addEventListener('change', () => {
  if (!container) return;
  const filter = filterSelect.value;
  container.querySelectorAll<HTMLElement>('.terminal-entry').forEach((row) => {
    row.style.display =
      filter === 'all' || row.dataset.level === filter ? 'flex' : 'none';
  });
});

window.addEventListener('terminal-log-event', ((
  event: CustomEvent<LogMessage>,
) => {
  appendLogEntry(event.detail);
}) as EventListener);
