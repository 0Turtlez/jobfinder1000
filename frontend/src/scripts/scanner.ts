interface ScanStatus {
  running: boolean;
  total: number;
  current: number;
  current_site: string;
  links_checked: number;
  possible_jobs: number;
  saved_jobs: number;
  waiting_for_signature: boolean;
  error?: string;
  finished_at?: string;
}

interface SignatureReview {
  id: number;
  pending: boolean;
  text: string;
  url: string;
  signature: string;
  base_score: number;
  site: string;
}

const get = <T extends HTMLElement>(id: string): T => {
  const element = document.getElementById(id);

  if (!element) {
    throw new Error(`Missing element #${id}`);
  }

  return element as T;
};

const scanButton = get<HTMLButtonElement>('scanButton');

async function loadStatus() {
  const response = await fetch('/api/status');

  if (!response.ok) {
    throw new Error('Could not load scan status');
  }

  const status: ScanStatus = await response.json();

  get('sitesStat').textContent =
    `${status.current} / ${status.total}`;

  get('linksStat').textContent =
    String(status.links_checked);

  get('possibleStat').textContent =
    String(status.possible_jobs);

  get('savedStat').textContent =
    String(status.saved_jobs);

  get('currentSite').textContent =
    status.current_site || 'No scan running';

  if (status.waiting_for_signature) {
    get('scanProgress').textContent =
      'Waiting for signature review';
  } else if (status.running) {
    get('scanProgress').textContent =
      `Scanning ${status.current} / ${status.total}`;
  } else if (status.finished_at) {
    get('scanProgress').textContent = 'Finished';
  } else {
    get('scanProgress').textContent = 'Ready to scan';
  }

  scanButton.disabled = status.running;

  const error = get('scanError');

  if (status.error) {
    error.hidden = false;
    error.textContent = status.error;
  } else {
    error.hidden = true;
  }
}

async function startScan() {
  scanButton.disabled = true;

  try {
    const response = await fetch('/api/scan', {
      method: 'POST',
    });

    if (!response.ok) {
      throw new Error(await response.text());
    }

    await loadStatus();
  } catch (error) {
    console.error(error);

    const output = get('scanError');
    output.hidden = false;
    output.textContent =
      error instanceof Error
        ? error.message
        : 'Could not start scan';

    scanButton.disabled = false;
  }
}

scanButton.addEventListener('click', startScan);

let currentSignatureID: number | null = null;

async function loadSignatureReview() {
  const response = await fetch('/api/signature');

  if (!response.ok) {
    return;
  }

  const review: SignatureReview =
    await response.json();

  const card =
    get<HTMLElement>('signatureCard');

  if (!review.pending) {
    card.hidden = true;
    currentSignatureID = null;
    return;
  }

  currentSignatureID = review.id;

  card.hidden = false;

  get('reviewSite').textContent =
    review.site || '—';

  get('reviewText').textContent =
    review.text || '—';

  get('reviewScore').textContent =
    String(review.base_score);

  get('reviewSignature').textContent =
    review.signature || 'classless';

  const link =
    get<HTMLAnchorElement>('reviewURL');

  link.textContent =
    review.url || '—';

  link.href =
    review.url || '#';
}

async function submitDecision(
  decision: 'job' | 'not_job' | 'skip'
) {
  if (currentSignatureID === null) {
    return;
  }

  const response =
    await fetch('/api/signature/decision', {
      method: 'POST',

      headers: {
        'Content-Type': 'application/json',
      },

      body: JSON.stringify({
        id: currentSignatureID,
        decision,
      }),
    });

  if (!response.ok) {
    throw new Error(await response.text());
  }

  currentSignatureID = null;

  get<HTMLElement>('signatureCard').hidden = true;

  await loadSignatureReview();
}

get('approveSignature').addEventListener(
  'click',
  () => submitDecision('job')
);

get('rejectSignature').addEventListener(
  'click',
  () => submitDecision('not_job')
);

get('skipSignature').addEventListener(
  'click',
  () => submitDecision('skip')
);

async function refresh() {
  try {
    await Promise.all([
      loadStatus(),
      loadSignatureReview(),
    ]);
  } catch (error) {
    console.error(error);
  }
}

refresh();

window.setInterval(refresh, 500);