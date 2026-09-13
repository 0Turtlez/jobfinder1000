// scripts/scanner-controls.ts
const slider = document.getElementById(
  'workerCapacity',
) as HTMLInputElement | null;
const valueDisplay = document.getElementById('workerCapacityValue');
const startBtn = document.getElementById(
  'scanButton',
) as HTMLButtonElement | null;
const resetBtn = document.getElementById(
  'resetScanButton',
) as HTMLButtonElement | null;

const iconPlay = document.getElementById('scanIconPlay') as HTMLElement | null;
const iconPause = document.getElementById(
  'scanIconPause',
) as HTMLElement | null;
const scanBtnText = document.getElementById(
  'scanButtonText',
) as HTMLElement | null;

async function sendSignal(endpoint: string, payload?: Record<string, unknown>) {
  try {
    const response = await fetch(`/api/scanner/${endpoint}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: payload ? JSON.stringify(payload) : undefined,
    });
    if (!response.ok) throw new Error(await response.text());
    return await response.json();
  } catch (error) {
    console.error(`Error sending signal to ${endpoint}:`, error);
  }
}

// Start / Pause scan toggle
startBtn?.addEventListener('click', async () => {
  const isIdle = startBtn.dataset.state === 'idle';
  const action = isIdle ? 'start' : 'pause';
  startBtn.dataset.state = isIdle ? 'running' : 'idle';
  if (scanBtnText) {
    scanBtnText.textContent = isIdle ? 'Pause Scan' : 'Resume Scan';
  }
  iconPlay?.classList.toggle('hidden', isIdle);
  iconPause?.classList.toggle('hidden', !isIdle);
  await sendSignal(action);
});

// Reset scan queue
resetBtn?.addEventListener('click', async () => {
  const confirmed = confirm(
    'Are you sure you want to reset the scan queue? This will clear all pending jobs.',
  );
  if (!confirmed) return;
  resetBtn.disabled = true;
  await sendSignal('reset');
  resetBtn.disabled = false;
});

// Worker Capacity Slider
slider?.addEventListener('input', async (e) => {
  const target = e.target as HTMLInputElement;
  const capacity = Number(target.value);
  if (valueDisplay) {
    valueDisplay.textContent = String(capacity);
  }
  await sendSignal('capacity', { capacity });
  window.dispatchEvent(
    new CustomEvent('worker-capacity-changed', {
      detail: { capacity },
    }),
  );
});
