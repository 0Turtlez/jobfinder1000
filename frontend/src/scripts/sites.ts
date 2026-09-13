const dialog = document.getElementById('site-modal') as HTMLDialogElement;
document
  .getElementById('modal-close')
  ?.addEventListener('click', () => dialog.close());

window.addEventListener('open-site-modal', ((event: CustomEvent) => {
  const data = event.detail;
  (document.getElementById('modal-domain-title') as HTMLElement).textContent =
    data.domain;

  const strikeBadge = document.getElementById(
    'modal-strike-badge',
  ) as HTMLElement;
  strikeBadge.textContent = `Strikes: ${data.strikes} / 10`;
  strikeBadge.className =
    data.strikes >= 10
      ? 'text-rose-600 font-bold'
      : 'text-amber-500 font-medium';

  const blockBanner = document.getElementById(
    'modal-blocked-banner',
  ) as HTMLElement;
  if (data.blockedReason) {
    blockBanner.classList.remove('hidden');
    (
      document.getElementById('modal-blocked-reason') as HTMLElement
    ).textContent = data.blockedReason;
  } else {
    blockBanner.classList.add('hidden');
  }

  const list = document.getElementById('modal-target-list') as HTMLElement;
  list.innerHTML = data.urls
    .map(
      (u: any) => `
      <li class="p-3 flex items-center justify-between text-sm">
        <div>
          <p class="font-mono text-xs break-all">${u.url}</p>
          <span class="text-xs text-zinc-400">Found: ${u.total_links || 0} | Approved: ${u.approved_jobs || 0}</span>
        </div>
        <button data-url="${u.url}" class="delete-url-btn text-rose-500 hover:underline text-xs">Remove</button>
      </li>
    `,
    )
    .join('');

  dialog.showModal();
}) as EventListener);

document.addEventListener('click', async (e) => {
  const target = e.target as HTMLElement;
  if (target.classList.contains('delete-url-btn')) {
    const url = target.getAttribute('data-url');
    if (confirm(`Remove target: ${url}?`)) {
      await fetch(`/api/sites?url=${encodeURIComponent(url!)}`, {
        method: 'DELETE',
      });
      window.location.reload();
    }
  }
});

document
  .getElementById('add-target-form')
  ?.addEventListener('submit', async (e) => {
    e.preventDefault();
    const input = document.getElementById('new-target-url') as HTMLInputElement;
    await fetch('/api/sites', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ url: input.value }),
    });
    window.location.reload();
  });
