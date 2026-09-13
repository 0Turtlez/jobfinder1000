export type WorkerState = 'idle' | 'navigating' | 'extracting' | 'blocked';

export interface WorkerPayload {
  workerId: number;
  state: WorkerState;
  targetUrl?: string;
  detail?: string;
}

const grid = document.getElementById('workerGrid') as HTMLDivElement | null;
const template = document.getElementById(
  'workerCardTemplate',
) as HTMLTemplateElement | null;
const countDisplay = document.getElementById('activeWorkerCount');
const maxWorkers = Number(grid?.dataset.maxWorkers || 8);

const stateStyles: Record<
  WorkerState,
  { badge: string; dot: string; border: string; bg: string; text: string }
> = {
  idle: {
    badge: 'bg-zinc-200/60 dark:bg-zinc-800 text-zinc-600 dark:text-zinc-400',
    dot: 'bg-zinc-400 dark:bg-zinc-500',
    border: 'border-zinc-200/80 dark:border-zinc-700/70',
    bg: 'bg-zinc-50/50 dark:bg-zinc-900/40',
    text: 'Idle',
  },
  navigating: {
    badge: 'bg-blue-100 dark:bg-blue-950/80 text-blue-700 dark:text-blue-300',
    dot: 'bg-blue-500 animate-ping',
    border: 'border-blue-300 dark:border-blue-800/80',
    bg: 'bg-blue-50/40 dark:bg-blue-950/20',
    text: 'Navigating',
  },
  extracting: {
    badge:
      'bg-emerald-100 dark:bg-emerald-950/80 text-emerald-700 dark:text-emerald-300',
    dot: 'bg-emerald-500 animate-pulse',
    border: 'border-emerald-300 dark:border-emerald-800/80',
    bg: 'bg-emerald-50/40 dark:bg-emerald-950/20',
    text: 'Extracting Schema',
  },
  blocked: {
    badge: 'bg-rose-100 dark:bg-rose-950/80 text-rose-700 dark:text-rose-300',
    dot: 'bg-rose-500',
    border: 'border-rose-300 dark:border-rose-800/80',
    bg: 'bg-rose-50/40 dark:bg-rose-950/20',
    text: 'Blocked',
  },
};

export function setWorkerCapacity(newCount: number) {
  if (!grid || !template) return;
  const clamped = Math.max(1, Math.min(newCount, maxWorkers));
  const currentCards = Array.from(
    grid.querySelectorAll<HTMLElement>('.worker-card'),
  );

  if (currentCards.length < clamped) {
    for (let i = currentCards.length + 1; i <= clamped; i++) {
      const clone = template.content.cloneNode(true) as DocumentFragment;
      const card = clone.querySelector<HTMLElement>('.worker-card')!;
      card.id = `worker-card-${i}`;
      card.dataset.workerId = String(i);
      card.querySelector('.worker-name')!.textContent =
        `Worker-${String(i).padStart(2, '0')}`;
      grid.appendChild(card);
    }
  } else if (currentCards.length > clamped) {
    for (let i = currentCards.length - 1; i >= clamped; i--) {
      currentCards[i].remove();
    }
  }

  if (countDisplay) countDisplay.textContent = String(clamped);
}

export function updateWorkerCard(payload: WorkerPayload) {
  const card = document.getElementById(`worker-card-${payload.workerId}`);
  if (!card) return;

  const style = stateStyles[payload.state] || stateStyles.idle;
  card.dataset.state = payload.state;
  card.className = `worker-card p-3.5 rounded-xl border ${style.border} ${style.bg} flex flex-col justify-between gap-3 transition-all duration-200`;

  const badge = card.querySelector<HTMLElement>('[data-status-badge]');
  const dot = card.querySelector<HTMLElement>('[data-status-dot]');
  const statusText = card.querySelector<HTMLElement>('[data-status-text]');
  const urlEl = card.querySelector<HTMLElement>('[data-target-url]');
  const detailEl = card.querySelector<HTMLElement>('[data-status-detail]');

  if (badge)
    badge.className = `inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md text-[10px] font-bold uppercase tracking-wider ${style.badge}`;
  if (dot) dot.className = `w-1.5 h-1.5 rounded-full ${style.dot}`;
  if (statusText) statusText.textContent = style.text;

  if (urlEl) {
    const url =
      payload.targetUrl ||
      (payload.state === 'idle' ? 'Awaiting queue...' : '—');
    urlEl.textContent = url;
    urlEl.title = url;
  }

  if (detailEl) {
    detailEl.textContent =
      payload.detail || (payload.state === 'idle' ? 'Thread standby' : '');
  }
}

// Bind slider capacity shifts fired from <ScannerControls />
window.addEventListener('worker-capacity-changed', ((
  e: CustomEvent<{ capacity: number }>,
) => {
  setWorkerCapacity(e.detail.capacity);
}) as EventListener);

// Bind telemetry updates from SSE/polling script
window.addEventListener('worker-telemetry-update', ((
  e: CustomEvent<WorkerPayload>,
) => {
  updateWorkerCard(e.detail);
}) as EventListener);

// Connect to Go backend SSE telemetry stream
function initTelemetrySSE() {
  const eventSource = new EventSource('/api/scanner/telemetry');

  eventSource.onmessage = (e) => {
    try {
      const payload: WorkerPayload = JSON.parse(e.data);
      window.dispatchEvent(
        new CustomEvent('worker-telemetry-update', { detail: payload }),
      );
    } catch (err) {
      console.error('Failed to parse telemetry event:', err);
    }
  };

  eventSource.onerror = () => {
    // EventSource handles reconnection automatically
  };
}

initTelemetrySSE();
