interface DomainRisk {
  domain: string;
  strikes: number;
  blocked: boolean;
}

const container = document.getElementById('strikeWatchlist');
const badge = document.getElementById('strikeCountBadge');
const emptyState = document.getElementById('strikeEmptyState');
const threshold = Number(container?.dataset.threshold || 7);

export function renderStrikeWatchlist(domains: DomainRisk[]) {
  if (!container || !badge) return;

  // Isolate active domains at or above the warning threshold
  const atRisk = domains.filter((d) => d.strikes >= threshold || d.blocked);
  badge.textContent = `${atRisk.length} at risk`;
  badge.className =
    atRisk.length > 0
      ? 'px-2 py-0.5 rounded text-[10px] font-bold bg-rose-100 dark:bg-rose-950/80 text-rose-700 dark:text-rose-300'
      : 'px-2 py-0.5 rounded text-[10px] font-bold bg-zinc-100 dark:bg-zinc-700 text-zinc-600 dark:text-zinc-300';

  if (atRisk.length === 0) {
    if (emptyState) emptyState.hidden = false;
    container.querySelectorAll('.strike-row').forEach((el) => el.remove());
    return;
  }

  if (emptyState) emptyState.hidden = true;
  container.querySelectorAll('.strike-row').forEach((el) => el.remove());

  atRisk.forEach((item) => {
    const percentage = Math.min(100, (item.strikes / 10) * 100);
    const isBlocked = item.strikes >= 10 || item.blocked;

    const row = document.createElement('div');
    row.className =
      'strike-row p-2.5 rounded-lg border border-zinc-200/70 dark:border-zinc-700/60 bg-zinc-50/60 dark:bg-zinc-900/30 flex flex-col gap-1.5';
    row.innerHTML = `
        <div class="flex items-center justify-between text-xs">
          <span class="font-mono font-semibold truncate max-w-42.5 text-zinc-800 dark:text-zinc-200" title="${item.domain}">
            ${item.domain}
          </span>
          <span class="font-bold ${isBlocked ? 'text-rose-600 dark:text-rose-400' : 'text-amber-500'}">
            ${isBlocked ? 'BLOCKED' : `${item.strikes} / 10`}
          </span>
        </div>
        <div class="w-full h-1.5 rounded-full bg-zinc-200 dark:bg-zinc-700 overflow-hidden">
          <div
            class="h-full rounded-full transition-all duration-300 ${isBlocked ? 'bg-rose-600' : 'bg-amber-500'}"
            style="width: ${percentage}%"
          ></div>
        </div>
      `;
    container.appendChild(row);
  });
}

// Hook into sites fetch or scanner updates
window.addEventListener('strike-telemetry-update', ((
  e: CustomEvent<DomainRisk[]>,
) => {
  renderStrikeWatchlist(e.detail);
}) as EventListener);
