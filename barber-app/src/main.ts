import QrScanner from 'qr-scanner';
import QRCode from 'qrcode';
import { lastVisitText, search, type Card } from './clients.ts';
import { t } from './strings.ts';
import './style.css';

const root = document.getElementById('app')!;
let scanner: QrScanner | null = null;

// Text only ever goes in as text nodes, so client names can't inject HTML.
function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  props: Partial<HTMLElementTagNameMap[K]> = {},
  ...children: (Node | string)[]
): HTMLElementTagNameMap[K] {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...children);
  return node;
}

const message = (text: string, kind: 'error' | 'ok' = 'error') =>
  el('p', { className: `message ${kind}`, role: kind === 'error' ? 'alert' : 'status' }, text);

class ApiError extends Error {}
const errorText = (e: unknown) => t.errors[(e as Error).message] ?? t.errors.server_error;

async function api<T>(path: string, body?: object): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, body && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  } catch {
    throw new ApiError('network');
  }
  const data = await res.json().catch(() => null);
  if (res.ok && data) return data as T;
  if (res.status === 401 && path !== '/api/login') showLogin();
  throw new ApiError(data?.error ?? 'server_error');
}

function stopScanner() {
  scanner?.destroy();
  scanner = null;
}

function showLogin() {
  stopScanner();
  const email = el('input', { type: 'email', required: true, autocomplete: 'username', dir: 'ltr' });
  const password = el('input', { type: 'password', required: true, autocomplete: 'current-password', dir: 'ltr' });
  const submit = el('button', { className: 'primary' }, t.login);
  const error = el('div');
  const form = el('form', {}, el('label', {}, t.email, email), el('label', {}, t.password, password), error, submit);
  form.onsubmit = async (event) => {
    event.preventDefault();
    submit.disabled = true;
    try {
      await api('/api/login', { email: email.value, password: password.value });
      showHome('scan');
    } catch (e) {
      error.replaceChildren(message(errorText(e)));
      submit.disabled = false;
    }
  };
  root.replaceChildren(
    el('main', {}, el('img', { className: 'logo', src: '/icon.svg', alt: '' }), el('h1', {}, t.appName), form),
  );
}

// Two taps, for what a stray one shouldn't do.
function confirmButton(label: string, question: string, path: string, body: object, done: () => void) {
  const button = el('button', { className: 'link' }, label);
  button.onclick = () => {
    button.textContent = question;
    button.onclick = () => {
      button.disabled = true;
      api(path, body).then(done, (e) => {
        button.textContent = errorText(e);
        button.disabled = false;
      });
    };
  };
  return button;
}

function showHome(tab: 'scan' | 'clients') {
  stopScanner();
  const view = el('main');
  const tabButton = (id: typeof tab, label: string) =>
    el('button', { onclick: () => showHome(id), ariaCurrent: id === tab ? 'page' : null }, label);
  root.replaceChildren(view, el('nav', {}, tabButton('scan', t.scanTab), tabButton('clients', t.clientsTab)));
  if (tab === 'scan') showScanStart(view);
  else showClients(view);
}

function showScanStart(view: HTMLElement, error?: string) {
  stopScanner();
  view.replaceChildren(
    ...(error ? [message(error)] : []),
    el('button', { className: 'primary big', onclick: () => startScan(view) }, t.openCamera),
  );
}

async function startScan(view: HTMLElement) {
  const video = el('video');
  view.replaceChildren(el('p', {}, t.scanHint), video, el('button', { onclick: () => showScanStart(view) }, t.cancel));
  const current = new QrScanner(
    video,
    ({ data }) => {
      if (scanner !== current) return; // the same code is reported many times
      stopScanner();
      showCard(view, data);
    },
    { preferredCamera: 'environment', highlightScanRegion: true, returnDetailedScanResult: true },
  );
  scanner = current;
  try {
    await current.start();
  } catch {
    if (scanner === current) showScanStart(view, t.cameraError);
  }
}

async function showCard(view: HTMLElement, token: string) {
  view.replaceChildren(el('p', {}, t.loading));
  const next = el('button', { onclick: () => startScan(view) }, t.nextClient);
  let card: Card;
  try {
    card = await api<Card>('/api/card', { token });
  } catch (e) {
    view.replaceChildren(message(errorText(e)), next);
    return;
  }

  const render = (note?: HTMLElement) => {
    const full = card.stamps >= card.threshold;
    const dots = Array.from({ length: card.threshold }, (_, i) => el('span', { className: i < card.stamps ? 'dot on' : 'dot' }));
    const act = async (path: string, done: string) => {
      buttons.forEach((b) => (b.disabled = true));
      try {
        card = await api<Card>(path, { token });
        render(message(done, 'ok'));
      } catch (e) {
        render(message(errorText(e)));
      }
    };
    const buttons = [
      el('button', { className: 'primary', disabled: full, onclick: () => act('/api/stamp', t.stamped) }, t.addStamp),
      el('button', { className: 'reward', disabled: !full, onclick: () => act('/api/redeem', t.redeemed) }, t.freeHaircut),
    ];
    view.replaceChildren(
      el('h2', {}, card.name),
      el('div', { className: 'dots', ariaHidden: 'true' }, ...dots),
      el('p', {}, t.stamps(card.stamps, card.threshold)),
      note ?? (full ? message(t.rewardReady, 'ok') : ''),
      ...buttons,
      next,
      el('button', { className: 'link', onclick: () => showLostCard(view, token) }, t.lostCard),
      confirmButton(t.deleteClient, t.deleteConfirm, '/api/clients/delete', { token }, () =>
        view.replaceChildren(message(t.deleted, 'ok'), next),
      ),
    );
  };
  render();
}

// The client scans this with their own phone and gets the same card back, stamps included.
async function showLostCard(view: HTMLElement, token: string) {
  const src = await QRCode.toDataURL(`${location.origin}/c/${token}`, { width: 600 });
  view.replaceChildren(
    el('p', {}, t.lostCardHint),
    el('img', { className: 'qr', src, alt: '' }),
    el('button', { onclick: () => showCard(view, token) }, t.back),
  );
}

// The page to print and put by the mirror. Its QR opens the join page at the address this app runs on.
async function showSign(view: HTMLElement) {
  const back = el('button', { onclick: () => showClients(view) }, t.back);
  try {
    const shop = await api<{ name: string; slug: string; threshold: number }>('/api/shop');
    const src = await QRCode.toDataURL(`${location.origin}/j/${shop.slug}`, { width: 1000 });
    view.replaceChildren(
      el(
        'section',
        { className: 'sign' },
        el('h1', {}, shop.name),
        el('h2', {}, t.signTitle),
        el('img', { className: 'qr', src, alt: '' }),
        el('p', {}, t.signOffer(shop.threshold)),
        el('p', {}, t.signNoApp),
      ),
      el('button', { className: 'primary', onclick: () => print() }, t.print),
      back,
    );
  } catch (e) {
    view.replaceChildren(message(errorText(e)), back);
  }
}

async function showClients(view: HTMLElement) {
  view.replaceChildren(el('p', {}, t.loading));
  let clients: Card[];
  try {
    clients = await api<Card[]>('/api/clients');
  } catch (e) {
    view.replaceChildren(message(errorText(e)), el('button', { onclick: () => showClients(view) }, t.retry));
    return;
  }
  const list = el('ul');
  const input = el('input', { type: 'search', placeholder: t.search, ariaLabel: t.search });
  const render = () => {
    const found = search(clients, input.value);
    list.replaceChildren(
      ...found.map((c) =>
        el(
          'li',
          {},
          el('button', { className: 'name', onclick: () => showCard(view, c.token!) }, c.name),
          el('span', {}, t.stamps(c.stamps, c.threshold)),
          el('small', {}, `${t.visits(c.visits)} · ${lastVisitText(c.lastVisit)} · ${t.phoneEnd(c.phoneEnd!)}`),
        ),
      ),
    );
    if (!found.length) list.append(el('li', {}, clients.length ? t.noResults : t.noClients));
  };
  input.oninput = render;
  render();
  view.replaceChildren(
    input,
    list,
    el('button', { className: 'link', onclick: () => showSign(view) }, t.sign),
    confirmButton(t.logout, t.logoutConfirm, '/api/logout', {}, showLogin),
  );
}

if (import.meta.env.PROD) navigator.serviceWorker?.register('/sw.js').catch(console.error);

// The session cookie is HttpOnly, so ask the server whether we're logged in.
fetch('/api/clients').then(
  (res) => (res.status === 401 ? showLogin() : showHome('scan')),
  () => showHome('scan'),
);
