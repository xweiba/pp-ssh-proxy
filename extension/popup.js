// PP-Proxy Chrome Extension — Popup Script

let state = {
  connected: false,
  server: 'http://127.0.0.1:8080',
  token: '',
  proxies: [],
  statuses: [],
  overrides: [],
};

// ---- Init ----
(async function init() {
  // Load saved settings
  const saved = await chrome.storage.local.get(['server', 'token', 'overrides']);
  if (saved.server) state.server = saved.server;
  if (saved.token) state.token = saved.token;
  state.overrides = saved.overrides || [];
  await refresh();
  render();
})();

// ---- API ----
async function api(path, opts = {}) {
  const headers = { 'Content-Type': 'application/json' };
  if (state.token) headers['Authorization'] = `Bearer ${state.token}`;
  const res = await fetch(`${state.server}${path}`, { headers, ...opts });
  if (res.status === 401) { state.connected = false; state.token = ''; throw new Error('Unauthorized'); }
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

async function refresh() {
  try {
    const ver = await api('/api/version');
    state.connected = true;
    // Get proxies & statuses
    const [proxies, statuses] = await Promise.all([
      api('/api/proxies').catch(() => []),
      api('/api/proxies').then(async (ps) => {
        const sts = await Promise.all(ps.map(p => api(`/api/proxies/${p.id}/status`).catch(() => null)));
        return sts.filter(Boolean);
      }).catch(() => []),
    ]);
    state.proxies = proxies;
    state.statuses = statuses;
  } catch (e) {
    state.connected = false;
  }
}

async function login() {
  const pass = document.getElementById('login-pass').value;
  try {
    const res = await fetch(`${state.server}/api/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ password: pass }),
    });
    const data = await res.json();
    if (data.token) {
      state.token = data.token;
      await chrome.storage.local.set({ token: data.token });
      await refresh();
      render();
    } else {
      document.getElementById('login-err').textContent = data.error || 'Login failed';
    }
  } catch (e) {
    document.getElementById('login-err').textContent = 'Connection failed';
  }
}

// ---- Overrides ----
async function addOverride() {
  const domain = document.getElementById('override-domain').value.trim();
  const node = document.getElementById('override-node').value;
  if (!domain) return;
  const existing = state.overrides.findIndex(o => o.domain === domain);
  if (existing >= 0) state.overrides[existing] = { domain, node };
  else state.overrides.push({ domain, node });
  await chrome.storage.local.set({ overrides: state.overrides });
  render();
}

async function removeOverride(domain) {
  state.overrides = state.overrides.filter(o => o.domain !== domain);
  await chrome.storage.local.set({ overrides: state.overrides });
  render();
}

// ---- Actions ----
async function toggleProxy(proxyId, running) {
  try {
    if (running) await api(`/api/proxies/${proxyId}/stop`, { method: 'POST' });
    else await api(`/api/proxies/${proxyId}/start`, { method: 'POST' });
    await refresh();
    render();
  } catch (e) { console.error(e); }
}

function openDashboard() {
  chrome.tabs.create({ url: state.server });
}

// ---- Render ----
function render() {
  const app = document.getElementById('app');

  // Not connected / Need login
  if (!state.connected) {
    app.innerHTML = `
      <div class="header"><h1>PP-Proxy</h1><span class="status-dot off"></span></div>
      <div class="section">
        <div class="section-title">Server</div>
        <input id="server-url" value="${esc(state.server)}" style="width:100%;background:#1e293b;border:1px solid #334155;border-radius:6px;padding:6px 8px;font-size:11px;color:#e2e8f0;outline:none;margin-bottom:6px">
        <button class="btn btn-secondary btn-sm" onclick="reconnect()">Connect</button>
      </div>`;
    return;
  }

  if (!state.token) {
    app.innerHTML = `
      <div class="header"><h1>PP-Proxy</h1><span class="status-dot off"></span></div>
      <div class="section">
        <div class="section-title">Login</div>
        <input id="login-pass" type="password" placeholder="Password" style="width:100%;background:#1e293b;border:1px solid #334155;border-radius:6px;padding:6px 8px;font-size:11px;color:#e2e8f0;outline:none;margin-bottom:4px">
        <div id="login-err" style="color:#ef4444;font-size:10px;margin-bottom:4px"></div>
        <button class="btn btn-primary btn-sm" onclick="login()">Login</button>
      </div>`;
    return;
  }

  const running = state.statuses.filter(s => s.running);
  const totalIn = running.reduce((s, x) => s + x.bytesIn, 0);
  const totalOut = running.reduce((s, x) => s + x.bytesOut, 0);

  // Build node list for override selector
  const nodeOptions = state.proxies.map(p => `<option value="${esc(p.id)}">${esc(p.name)}</option>`).join('');
  const nodeOptionsWithDirect = `<option value="direct">Direct</option><option value="auto">Auto (Smart Route)</option>${nodeOptions}`;

  app.innerHTML = `
    <div class="header">
      <div><h1>PP-Proxy</h1></div>
      <span class="status-dot ${running.length > 0 ? 'on' : 'off'}"></span>
    </div>

    <!-- Stats -->
    <div class="section">
      <div class="stats">
        <div class="stat"><div class="stat-val">${running.length}/${state.proxies.length}</div><div class="stat-label">Active</div></div>
        <div class="stat"><div class="stat-val">${fmtBytes(totalIn + totalOut)}</div><div class="stat-label">Traffic</div></div>
      </div>
    </div>

    <!-- Proxies -->
    <div class="section">
      <div class="section-title">Proxies</div>
      ${state.proxies.map(p => {
        const s = state.statuses.find(x => x.proxyId === p.id);
        const on = s?.running;
        return `
          <div class="node-row">
            <div>
              <div class="node-name">${esc(p.name)}</div>
              <div class="node-info">${p.type || 'socks5'} :${p.localPort} · ${s?.activeConns || 0} conn</div>
            </div>
            <div class="flex">
              <span class="badge ${on ? 'on' : 'off'}">${on ? 'ON' : 'OFF'}</span>
              <button class="btn btn-secondary btn-sm" onclick="toggleProxy('${p.id}',${on})">${on ? 'Stop' : 'Start'}</button>
            </div>
          </div>`;
      }).join('')}
      ${state.proxies.length === 0 ? '<div style="color:#64748b;font-size:11px;text-align:center;padding:8px">No proxies configured</div>' : ''}
    </div>

    <!-- Domain Overrides -->
    <div class="section">
      <div class="section-title">Domain Overrides</div>
      ${state.overrides.map(o => `
        <div class="override-row">
          <span style="font-size:11px;flex:1;word-break:break-all">${esc(o.domain)}</span>
          <span style="font-size:10px;color:#64748b">→ ${o.node === 'direct' ? 'Direct' : o.node === 'auto' ? 'Auto' : (state.proxies.find(p => p.id === o.node)?.name || o.node)}</span>
          <button class="remove-btn" onclick="removeOverride('${esc(o.domain)}')">×</button>
        </div>
      `).join('')}
      <div class="override-row mt-2">
        <input id="override-domain" placeholder="example.com" onkeydown="if(event.key==='Enter')addOverride()">
        <select id="override-node">${nodeOptionsWithDirect}</select>
        <button class="btn btn-primary btn-sm" onclick="addOverride()">+</button>
      </div>
      <div style="font-size:10px;color:#475569;margin-top:4px">"Direct" and "Auto" are first-attempt suggestions. Smart Router still decides final route.</div>
    </div>

    <!-- Footer -->
    <div class="footer">
      <button class="btn btn-secondary" onclick="openDashboard()">Open Dashboard</button>
    </div>`;
}

function reconnect() {
  const url = document.getElementById('server-url').value.trim();
  if (url) {
    state.server = url.replace(/\/$/, '');
    chrome.storage.local.set({ server: state.server });
  }
  refresh().then(render);
}

function esc(s) { return String(s).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;').replace(/"/g,'&quot;'); }
function fmtBytes(b) { return b < 1024 ? b+'B' : b < 1048576 ? (b/1024).toFixed(1)+'KB' : (b/1048576).toFixed(1)+'MB'; }

// Expose functions to inline onclick handlers
window.login = login;
window.toggleProxy = toggleProxy;
window.openDashboard = openDashboard;
window.addOverride = addOverride;
window.removeOverride = removeOverride;
window.reconnect = reconnect;
