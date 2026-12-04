// Minimal Chrome DevTools Protocol client using the Node global WebSocket.

export async function launchChrome(headless = true) {
  const { spawn } = await import('node:child_process');
  const port = 9222 + Math.floor(Math.random() * 500);
  const chrome = spawn(process.env.CHROME_BIN, [
    `--remote-debugging-port=${port}`,
    headless ? '--headless=new' : '',
    '--no-sandbox',
    '--no-proxy-server',
    '--disable-gpu',
    '--disable-dev-shm-usage',
    '--user-data-dir=/tmp/cdp-profile',
    '--no-first-run',
    'about:blank',
  ].filter(Boolean), { stdio: ['ignore', 'pipe', 'pipe'] });

  const deadline = Date.now() + 15000;
  let target;
  while (Date.now() < deadline) {
    try {
      const response = await fetch(`http://127.0.0.1:${port}/json/list`);
      const targets = await response.json();
      target = targets.find((item) => item.type === 'page');
      if (target) break;
    } catch {
      // Chrome is still starting.
    }
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
  if (!target) {
    chrome.kill('SIGTERM');
    throw new Error('Chrome did not expose a CDP target in time');
  }
  const client = new CdpClient(target.webSocketDebuggerUrl);
  await client.ready;
  client.onClose = () => chrome.kill('SIGTERM');
  client.chrome = chrome;
  return client;
}

export class CdpClient {
  constructor(wsUrl) {
    this.ws = new WebSocket(wsUrl);
    this.nextId = 1;
    this.pending = new Map();
    this.eventHandlers = new Map();
    this.ready = new Promise((resolve, reject) => {
      this.ws.addEventListener('open', () => resolve());
      this.ws.addEventListener('error', reject);
    });
    this.ws.addEventListener('message', (event) => this._onMessage(event));
    this.ws.addEventListener('close', () => this.onClose?.());
  }

  _onMessage(event) {
    const message = JSON.parse(event.data);
    if (message.id && this.pending.has(message.id)) {
      const { resolve, reject } = this.pending.get(message.id);
      this.pending.delete(message.id);
      message.error ? reject(new Error(JSON.stringify(message.error))) : resolve(message.result);
    } else if (message.method) {
      const handlers = this.eventHandlers.get(message.method) ?? [];
      for (const handler of handlers) handler(message.params);
    }
  }

  send(method, params = {}) {
    const id = this.nextId++;
    this.ws.send(JSON.stringify({ id, method, params }));
    return new Promise((resolve, reject) => this.pending.set(id, { resolve, reject }));
  }

  on(method, handler) {
    if (!this.eventHandlers.has(method)) this.eventHandlers.set(method, []);
    this.eventHandlers.get(method).push(handler);
  }

  async evaluate(expression) {
    const result = await this.send('Runtime.evaluate', {
      expression,
      awaitPromise: true,
      returnByValue: true,
    });
    if (result.exceptionDetails) {
      throw new Error(result.exceptionDetails.text + ' ' +
        JSON.stringify(result.exceptionDetails.exception?.description ?? ''));
    }
    return result.result.value;
  }

  async navigate(url) {
    await this.send('Page.enable');
    await this.send('Runtime.enable');
    await this.send('Page.navigate', { url });
    await new Promise((resolve) => {
      const timer = setTimeout(resolve, 4000);
      this.on('Page.loadEventFired', () => {
        clearTimeout(timer);
        resolve();
      });
    });
  }

  close() {
    this.ws.close();
    this.chrome?.kill('SIGTERM');
  }
}
