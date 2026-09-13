// scripts/scanner.ts
export interface ScanStatusPayload {
  running: boolean;
  phase?: 'idle' | 'prescan' | 'extraction';
  current: number;
  total: number;
  site: string;
  links_checked: number;
  possible_jobs: number;
  saved_jobs: number;
  error?: string;
  finished_at?: string;
}

export interface WorkerPayload {
  workerId: number;
  state: 'idle' | 'navigating' | 'extracting' | 'blocked';
  targetUrl?: string;
  detail?: string;
}

export interface StrikePayload {
  domain: string;
  strikes: number;
  blocked: boolean;
}

// Cached DOM Elements
const sitesStat = document.getElementById('sitesStat');
const linksStat = document.getElementById('linksStat');
const possibleStat = document.getElementById('possibleStat');
const savedStat = document.getElementById('savedStat');
const scanProgress = document.getElementById('scanProgress');
const currentSite = document.getElementById('currentSite');
const scanError = document.getElementById('scanError');

let eventSource: EventSource | null = null;
let reconnectTimer: number | undefined;

function logToTerminal(
  level: 'info' | 'warn' | 'error' | 'system',
  message: string,
  workerId?: number,
) {
  window.dispatchEvent(
    new CustomEvent('terminal-log-event', {
      detail: {
        level,
        message,
        workerId,
        timestamp: new Date().toISOString().substring(11, 19),
      },
    }),
  );
}

function updateScanStatus(status: ScanStatusPayload) {
  const current = status.current ?? 0;
  const total = status.total ?? 0;
  const site = status.site ?? '';

  if (sitesStat) sitesStat.textContent = `${current} / ${total}`;
  if (linksStat) linksStat.textContent = String(status.links_checked ?? 0);
  if (possibleStat)
    possibleStat.textContent = String(status.possible_jobs ?? 0);
  if (savedStat) savedStat.textContent = String(status.saved_jobs ?? 0);
  if (currentSite) {
    currentSite.textContent =
      site || (status.running ? 'Active scanning...' : 'No scan running');
  }

  if (scanProgress) {
    if (status.running) {
      scanProgress.textContent = `Scanning (${status.phase?.toUpperCase() || 'ACTIVE'}) ${current} / ${total}`;
    } else if (status.finished_at) {
      scanProgress.textContent = 'Scan Complete';
    } else {
      scanProgress.textContent = 'Ready to scan';
    }
  }

  if (scanError) {
    if (status.error) {
      scanError.hidden = false;
      scanError.textContent = status.error;
    } else {
      scanError.hidden = true;
    }
  }
}

function initEventStream() {
  if (eventSource) {
    eventSource.close();
  }

  logToTerminal('system', 'Opening SSE connection to /api/events...');
  eventSource = new EventSource('/api/events');

  eventSource.onopen = () => {
    logToTerminal(
      'system',
      'SSE connection established. Live streaming active.',
    );
  };

  eventSource.addEventListener('status', (e) => {
    try {
      const status: ScanStatusPayload = JSON.parse(e.data);
      updateScanStatus(status);
    } catch (err) {
      console.error('Failed to parse scan status SSE event', err);
    }
  });

  eventSource.addEventListener('log', (e) => {
    try {
      const log = JSON.parse(e.data);
      logToTerminal(log.level || 'info', log.message, log.worker_id);
    } catch {
      logToTerminal('info', e.data);
    }
  });

  eventSource.addEventListener('worker', (e) => {
    try {
      const workerData: WorkerPayload = JSON.parse(e.data);
      window.dispatchEvent(
        new CustomEvent('worker-telemetry-update', { detail: workerData }),
      );
    } catch (err) {
      console.error('Failed to parse worker telemetry payload', err);
    }
  });

  eventSource.addEventListener('strikes', (e) => {
    try {
      const strikesData: StrikePayload[] = JSON.parse(e.data);
      window.dispatchEvent(
        new CustomEvent('strike-telemetry-update', { detail: strikesData }),
      );
    } catch (err) {
      console.error('Failed to parse strike exposure payload', err);
    }
  });

  eventSource.addEventListener('queue', (e) => {
    try {
      const queueData = JSON.parse(e.data);
      window.dispatchEvent(
        new CustomEvent('queue-telemetry-update', { detail: queueData }),
      );
    } catch (err) {
      console.error('Failed to parse queue SSE event', err);
    }
  });

  eventSource.onerror = () => {
    logToTerminal(
      'warn',
      'SSE stream connection lost. Retrying in 3 seconds...',
    );
    eventSource?.close();
    eventSource = null;
    window.clearTimeout(reconnectTimer);
    reconnectTimer = window.setTimeout(initEventStream, 3000);
  };
}

initEventStream();
