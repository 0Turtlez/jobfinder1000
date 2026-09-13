export interface LogMessage {
  level: 'info' | 'warn' | 'error' | 'success' | 'system';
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

const levelStyles: Record<LogMessage['level'], { tag: string; text: string }> =
  {
    system: { tag: 'text-zinc-500', text: 'text-zinc-400' },
    info: { tag: 'text-blue-400', text: 'text-zinc-200' },
    warn: { tag: 'text-amber-400', text: 'text-amber-200' },
    error: { tag: 'text-rose-400 font-bold', text: 'text-rose-300' },
    success: { tag: 'text-emerald-400', text: 'text-emerald-200' },
  };

export function appendLog({ level, message, workerId, timestamp }: LogMessage) {
  if (!container) return;

  const time = timestamp || new Date().toISOString().substring(11, 19);
  const style = levelStyles[level] || levelStyles.info;
  const workerTag = workerId ? `[W-${String(workerId).padStart(2, '0')}]` : '';

  const entry = document.createElement('div');
  entry.className = `terminal-entry flex items-start gap-2 ${style.text}`;
  entry.dataset.level = level;

  // Apply active filter state
  const currentFilter = filterSelect?.value || 'all';
  if (currentFilter !== 'all' && currentFilter !== level) {
    entry.style.display = 'none';
  }

  entry.innerHTML = `
      <span class="text-zinc-600 select-none">[${time}]</span>
      <span class="${style.tag} font-bold select-none">[${level.toUpperCase()}]</span>
      ${workerTag ? `<span class="text-indigo-400 select-none font-semibold">${workerTag}</span>` : ''}
      <span class="flex-1 break-all">${message}</span>
    `;

  container.appendChild(entry);

  // Prune buffer if exceeding threshold
  if (container.children.length > maxLines) {
    container.firstElementChild?.remove();
  }

  if (isAutoScroll) {
    container.scrollTop = container.scrollHeight;
  }
}

// Terminal Controls
autoScrollBtn?.addEventListener('click', () => {
  isAutoScroll = !isAutoScroll;
  autoScrollBtn.dataset.enabled = String(isAutoScroll);
  autoScrollBtn.textContent = `Auto-Scroll: ${isAutoScroll ? 'ON' : 'OFF'}`;
  autoScrollBtn.className = isAutoScroll
    ? 'px-2 py-1 rounded text-[11px] font-mono font-bold bg-zinc-800 hover:bg-zinc-700 text-emerald-400 border border-zinc-700 transition'
    : 'px-2 py-1 rounded text-[11px] font-mono font-bold bg-zinc-800 hover:bg-zinc-700 text-zinc-500 border border-zinc-700 transition';

  if (isAutoScroll && container) {
    container.scrollTop = container.scrollHeight;
  }
});

// User wheel scrolls up: pause auto-scroll
container?.addEventListener('scroll', () => {
  if (!container) return;
  const isAtBottom =
    container.scrollHeight - container.scrollTop <= container.clientHeight + 20;
  if (!isAtBottom && isAutoScroll) {
    isAutoScroll = false;
    if (autoScrollBtn) {
      autoScrollBtn.textContent = 'Auto-Scroll: OFF';
      autoScrollBtn.className =
        'px-2 py-1 rounded text-[11px] font-mono font-bold bg-zinc-800 hover:bg-zinc-700 text-zinc-500 border border-zinc-700 transition';
    }
  }
});

clearBtn?.addEventListener('click', () => {
  if (container) container.innerHTML = '';
});

copyBtn?.addEventListener('click', async () => {
  if (!container) return;
  const text = container.innerText;
  await navigator.clipboard.writeText(text);
  if (copyBtn) {
    copyBtn.textContent = 'Copied!';
    setTimeout(() => (copyBtn.textContent = 'Copy'), 1500);
  }
});

filterSelect?.addEventListener('change', () => {
  if (!container) return;
  const filter = filterSelect.value;
  const entries = container.querySelectorAll<HTMLElement>('.terminal-entry');
  entries.forEach((el) => {
    el.style.display =
      filter === 'all' || el.dataset.level === filter ? 'flex' : 'none';
  });
});

// Event stream listener
window.addEventListener('terminal-log', ((e: CustomEvent<LogMessage>) => {
  appendLog(e.detail);
}) as EventListener);
