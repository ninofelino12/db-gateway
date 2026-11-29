package gateway

import "net/http"

func (g *Gateway) handleHome(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(homePageHTML))
}

const homePageHTML = `<!doctype html>
<html lang="id">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>DB Gateway — Dashboard &amp; API Manager</title>
  <style>
    :root {
      --bg: #f4f6fb;
      --card: #ffffff;
      --border: #e3e8f2;
      --text: #152036;
      --muted: #61708a;
      --primary: #155eef;
      --primary-hover: #0e4ad1;
      --ok-bg: #ecfdf3;
      --ok-fg: #067647;
      --err-bg: #fef3f2;
      --err-fg: #b42318;
      --warn-bg: #fffaeb;
      --warn-fg: #b54708;
      --off-bg: #f2f4f7;
      --off-fg: #475467;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      background: var(--bg);
      color: var(--text);
      font: 14px/1.55 system-ui, -apple-system, Segoe UI, Roboto, sans-serif;
    }
    .wrap { max-width: 1120px; margin: 24px auto 56px; padding: 0 18px; }
    .topbar {
      display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center;
      gap: 14px; margin-bottom: 16px;
    }
    h1 { margin: 0 0 4px; font-size: 22px; }
    .sub { color: var(--muted); font-size: 13px; }
    
    /* Menu Navigation Bar */
    .navbar {
      display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 20px;
      background: var(--card); padding: 8px; border-radius: 12px; border: 1px solid var(--border);
      box-shadow: 0 2px 8px rgba(21, 32, 54, 0.03);
    }
    .nav-btn {
      background: transparent; border: none; padding: 8px 16px; border-radius: 8px;
      font-weight: 600; font-size: 13px; color: var(--muted); cursor: pointer;
      display: inline-flex; align-items: center; gap: 6px; transition: all .15s ease;
    }
    .nav-btn:hover { background: var(--off-bg); color: var(--text); }
    .nav-btn.active { background: var(--primary); color: #fff; }

    .pills { display: flex; flex-wrap: wrap; gap: 8px; }
    .pill {
      display: inline-flex; align-items: center; gap: 6px;
      padding: 4px 10px; border-radius: 999px; font-size: 12px; font-weight: 600;
      background: var(--off-bg); color: var(--off-fg); border: 1px solid var(--border);
    }
    .pill.ok { background: var(--ok-bg); color: var(--ok-fg); border-color: #abefc6; }
    .pill.err { background: var(--err-bg); color: var(--err-fg); border-color: #fecdca; }
    .pill.warn { background: var(--warn-bg); color: var(--warn-fg); border-color: #fedf89; }
    
    .card {
      background: var(--card); border: 1px solid var(--border); border-radius: 14px;
      box-shadow: 0 4px 18px rgba(21, 32, 54, 0.04); padding: 20px; margin-bottom: 18px;
    }
    .card-head {
      display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center;
      gap: 12px; margin-bottom: 16px;
    }
    h2 { margin: 0; font-size: 17px; }
    .grid {
      display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap: 14px;
    }
    .db-box {
      border: 1px solid var(--border); border-radius: 12px; padding: 15px; background: #fafcff;
    }
    .db-title {
      display: flex; justify-content: space-between; align-items: center; gap: 8px;
      margin-bottom: 10px; font-weight: 700; font-size: 15px;
    }
    .meta { font-size: 12.5px; color: var(--muted); word-break: break-word; }
    .meta div { margin-top: 4px; }
    code {
      background: #eef2f8; padding: 2px 6px; border-radius: 5px;
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 12px; color: #1e293b;
    }
    .btn {
      border: 1px solid var(--border); background: #fff; color: var(--text);
      border-radius: 9px; padding: 8px 13px; font-weight: 600; font-size: 13px; cursor: pointer;
    }
    .btn:hover { background: #f8fafc; }
    .btn.primary {
      background: var(--primary); color: #fff; border-color: var(--primary);
    }
    .btn.primary:hover { background: var(--primary-hover); }
    .btn.sm { padding: 4px 8px; font-size: 11.5px; }
    .btn:disabled { opacity: .6; cursor: wait; }
    
    .auth-bar {
      display: flex; flex-wrap: wrap; gap: 10px; align-items: center;
      margin-bottom: 14px; padding: 12px; border-radius: 10px; background: #f8fafc; border: 1px dashed var(--border);
    }
    .auth-bar input {
      flex: 1; min-width: 220px; padding: 7px 10px; border: 1px solid var(--border);
      border-radius: 8px; font-size: 13px;
    }
    textarea {
      width: 100%; min-height: 190px; padding: 12px; border: 1px solid var(--border);
      border-radius: 10px; resize: vertical;
      font: 12.5px/1.5 ui-monospace, SFMono-Regular, Menlo, monospace;
      background: #fcfdff; color: var(--text);
    }
    textarea:focus, input:focus { outline: 2px solid #b2ccff; border-color: var(--primary); }
    .actions { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 12px; }
    .alert {
      padding: 10px 13px; border-radius: 10px; font-size: 13px; margin-top: 14px; border: 1px solid var(--border);
    }
    .alert.ok { background: var(--ok-bg); color: var(--ok-fg); border-color: #abefc6; }
    .alert.err { background: var(--err-bg); color: var(--err-fg); border-color: #fecdca; }
    .alert.warn { background: var(--warn-bg); color: var(--warn-fg); border-color: #fedf89; }
    
    table { width: 100%; border-collapse: collapse; margin-top: 10px; font-size: 13px; }
    th, td { text-align: left; padding: 10px; border-top: 1px solid var(--border); vertical-align: middle; }
    th { background: #f8fafc; color: var(--muted); font-size: 11.5px; text-transform: uppercase; letter-spacing: .04em; }
    .badge-get { background: #e0f2fe; color: #0369a1; padding: 2px 6px; border-radius: 4px; font-weight: 700; font-size: 11px; }
    .badge-post { background: #dcfce7; color: #15803d; padding: 2px 6px; border-radius: 4px; font-weight: 700; font-size: 11px; }
    .badge-put { background: #fef9c3; color: #a16207; padding: 2px 6px; border-radius: 4px; font-weight: 700; font-size: 11px; }
    .badge-patch { background: #ffedd5; color: #c2410c; padding: 2px 6px; border-radius: 4px; font-weight: 700; font-size: 11px; }
    .badge-delete { background: #fee2e2; color: #b91c1c; padding: 2px 6px; border-radius: 4px; font-weight: 700; font-size: 11px; }
    
    .tab-content { display: none; }
    .tab-content.active { display: block; }
    .hidden { display: none; }
  </style>
</head>
<body>
  <main class="wrap">
    <header class="topbar">
      <div>
        <h1>DB Gateway Dashboard</h1>
        <div class="sub">Unified REST API Gateway untuk Firebase RTDB, Cloud Firestore, dan Neon PostgreSQL</div>
      </div>
      <div class="pills" id="gateway-pills">
        <span class="pill">Memuat konfigurasi…</span>
      </div>
    </header>

    <!-- Navigation Menu Bar -->
    <nav class="navbar">
      <button class="nav-btn active" onclick="switchTab('status', this)">🏠 Status Database</button>
      <button class="nav-btn" onclick="switchTab('api', this)">🔌 Daftar Endpoint API &amp; ORM</button>
      <button class="nav-btn" onclick="switchTab('explore', this)">📊 Explore Data</button>
      <button class="nav-btn" onclick="switchTab('env', this)">🧪 Uji &amp; Validasi .env</button>
    </nav>

    <!-- Tab 1: Status Database -->
    <section id="tab-status" class="tab-content active">
      <div class="card">
        <div class="card-head">
          <div>
            <h2>Kesiapan Database Terhubung</h2>
            <div class="sub" id="ready-summary">Memeriksa status kesiapan backend…</div>
          </div>
          <button class="btn" id="btn-refresh" onclick="loadStatus()">Muat Ulang Status</button>
        </div>
        <div class="grid" id="db-cards"></div>
      </div>
    </section>

    <!-- Tab 2: Daftar Endpoint API & ORM -->
    <section id="tab-api" class="tab-content">
      <!-- Firebase Section -->
      <div class="card">
        <div class="card-head">
          <div>
            <h2>🔥 Firebase (Realtime Database &amp; Cloud Firestore)</h2>
            <div class="sub">Endpoint untuk mengakses Firebase RTDB dan Cloud Firestore.</div>
          </div>
        </div>
        <div style="overflow-x: auto;">
          <table>
            <thead>
              <tr>
                <th style="width: 90px;">Method</th>
                <th>Endpoint / Path</th>
                <th>Deskripsi</th>
                <th style="width: 140px; text-align: right;">Aksi</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td><span class="badge-get">GET</span></td>
                <td><code>/api/v1/rtdb/{path...}</code></td>
                <td>Baca node Firebase RTDB (opsional ?shallow=true)</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('http://localhost:8080/api/v1/rtdb/devices')">Salin URL</button></td>
              </tr>
              <tr>
                <td><span class="badge-put">PUT</span></td>
                <td><code>/api/v1/rtdb/{path...}</code></td>
                <td>Set / timpa node Firebase RTDB</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('curl -X PUT http://localhost:8080/api/v1/rtdb/devices/esp32 -H \"Content-Type: application/json\" -d \"{\\\"status\\\":\\\"active\\\"}\"')">Salin Curl</button></td>
              </tr>
              <tr>
                <td><span class="badge-get">GET</span></td>
                <td><code>/api/v1/firestore/collections</code></td>
                <td>Daftar root collection Cloud Firestore</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('http://localhost:8080/api/v1/firestore/collections')">Salin URL</button></td>
              </tr>
              <tr>
                <td><span class="badge-get">GET</span></td>
                <td><code>/api/v1/firestore/{collection}</code></td>
                <td>List dokumen Cloud Firestore (?limit=50)</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('http://localhost:8080/api/v1/firestore/devices')">Salin URL</button></td>
              </tr>
              <tr>
                <td><span class="badge-post">POST</span></td>
                <td><code>/api/v1/firestore/{collection}</code></td>
                <td>Tambah dokumen ke Cloud Firestore</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('curl -X POST http://localhost:8080/api/v1/firestore/devices -H \"Content-Type: application/json\" -d \"{\\\"name\\\":\\\"Sensor\\\"}\"')">Salin Curl</button></td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- Neon PostgreSQL Section -->
      <div class="card">
        <div class="card-head">
          <div>
            <h2>🐘 Neon PostgreSQL &amp; ORM (GORM)</h2>
            <div class="sub">Endpoint untuk kueri tabel relasional Neon PostgreSQL serta akses ORM.</div>
          </div>
        </div>
        <div style="overflow-x: auto;">
          <table>
            <thead>
              <tr>
                <th style="width: 90px;">Method</th>
                <th>Endpoint / Path</th>
                <th>Deskripsi</th>
                <th style="width: 140px; text-align: right;">Aksi</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td><span class="badge-get">GET</span></td>
                <td><code>/api/v1/neon/tables</code></td>
                <td>Daftar tabel &amp; view non-sistem Neon PostgreSQL</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('http://localhost:8080/api/v1/neon/tables')">Salin URL</button></td>
              </tr>
              <tr>
                <td><span class="badge-get">GET</span></td>
                <td><code>/api/v1/neon/tables/{table}</code></td>
                <td>List baris data tabel Neon PostgreSQL (?limit=50&amp;offset=0)</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('http://localhost:8080/api/v1/neon/tables/devices')">Salin URL</button></td>
              </tr>
              <tr>
                <td><span class="badge-post">POST</span></td>
                <td><code>/api/v1/neon/tables/{table}</code></td>
                <td>Insert baris JSON ke tabel Neon PostgreSQL</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('curl -X POST http://localhost:8080/api/v1/neon/tables/devices -H \"Content-Type: application/json\" -d \"{\\\"name\\\":\\\"Sensor\\\",\\\"status\\\":\\\"online\\\"}\"')">Salin Curl</button></td>
              </tr>
              <tr>
                <td><span class="badge-post">POST</span></td>
                <td><code>/api/v1/neon/query</code></td>
                <td>Eksekusi custom SQL terparameterisasi (NEON_ALLOW_RAW_SQL=true)</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('curl -X POST http://localhost:8080/api/v1/neon/query -H \"Content-Type: application/json\" -d \"{\\\"sql\\\":\\\"SELECT * FROM devices\\\"}\"')">Salin Curl</button></td>
              </tr>
              <tr>
                <td><span class="badge-get">GET</span></td>
                <td><code>/api/v1/neon/orm/devices</code> ⭐</td>
                <td><strong>Neon ORM (GORM)</strong> — Ambil data devices via GORM</td>
                <td style="text-align: right;"><button class="btn sm primary" onclick="copyText('http://localhost:8080/api/v1/neon/orm/devices')">Salin URL ORM</button></td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- System & Auth Section -->
      <div class="card">
        <div class="card-head">
          <div>
            <h2>⚙️ System, Health &amp; Auth</h2>
            <div class="sub">Endpoint untuk pemeriksaan sistem, readiness, dan identitas auth.</div>
          </div>
        </div>
        <div style="overflow-x: auto;">
          <table>
            <thead>
              <tr>
                <th style="width: 90px;">Method</th>
                <th>Endpoint / Path</th>
                <th>Deskripsi</th>
                <th style="width: 140px; text-align: right;">Aksi</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td><span class="badge-get">GET</span></td>
                <td><code>/health</code></td>
                <td>Status kesehatan gateway &amp; backend aktif</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('http://localhost:8080/health')">Salin URL</button></td>
              </tr>
              <tr>
                <td><span class="badge-get">GET</span></td>
                <td><code>/ready</code></td>
                <td>Readiness check dengan ping live ke database</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('http://localhost:8080/ready')">Salin URL</button></td>
              </tr>
              <tr>
                <td><span class="badge-get">GET</span></td>
                <td><code>/api/v1/me</code></td>
                <td>Cek identitas terautentikasi dari middleware auth</td>
                <td style="text-align: right;"><button class="btn sm" onclick="copyText('http://localhost:8080/api/v1/me')">Salin URL</button></td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- Tab 3: Explore Database -->
    <section id="tab-explore" class="tab-content">
      <div class="card">
        <div class="card-head">
          <div>
            <h2>📊 Explore Neon PostgreSQL &amp; Database</h2>
            <div class="sub">Jelajahi tabel relasional, jalankan kueri SQL kustom, dan lihat baris data secara langsung.</div>
          </div>
          <div style="display:flex; gap: 8px;">
            <button class="btn" onclick="loadExploreTables()">Muat Daftar Tabel</button>
          </div>
        </div>

        <div style="display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 16px; align-items: center;">
          <div style="flex: 1; min-width: 220px;">
            <label class="sub" style="display:block; margin-bottom: 4px;">Pilih Tabel:</label>
            <select id="explore-table-select" class="btn" style="width: 100%; text-align: left;" onchange="onExploreTableChange()">
              <option value="">-- Pilih tabel --</option>
            </select>
          </div>
          <div>
            <label class="sub" style="display:block; margin-bottom: 4px;">Limit Baris:</label>
            <select id="explore-limit" class="btn" onchange="loadExploreRows()">
              <option value="25">25 baris</option>
              <option value="50" selected>50 baris</option>
              <option value="100">100 baris</option>
              <option value="250">250 baris</option>
            </select>
          </div>
          <div style="align-self: flex-end;">
            <button class="btn primary" onclick="loadExploreRows()">Muat Data Tabel</button>
          </div>
        </div>

        <!-- Custom SQL Query Box -->
        <div style="margin-top: 16px; padding-top: 16px; border-top: 1px solid var(--border);">
          <details>
            <summary style="font-weight: 600; cursor: pointer; color: var(--primary);">🔤 Jalankan Kueri SQL Kustom (Raw SQL)</summary>
            <div style="margin-top: 10px;">
              <textarea id="explore-sql-input" style="min-height: 100px;" placeholder="SELECT * FROM devices WHERE status = 'online' LIMIT 10"></textarea>
              <div class="actions" style="margin-top: 8px;">
                <button class="btn primary" onclick="runExploreCustomSQL()">Eksekusi SQL</button>
              </div>
            </div>
          </details>
        </div>

        <div id="explore-alert" class="hidden" style="margin-top: 14px;"></div>

        <!-- Data Result Table -->
        <div style="margin-top: 16px; overflow-x: auto;">
          <div id="explore-result-container">
            <div class="sub" style="text-align: center; padding: 30px;">Pilih tabel atau jalankan kueri SQL di atas untuk melihat data.</div>
          </div>
        </div>
      </div>
    </section>

    <!-- Tab 4: Uji .env -->
    <section id="tab-env" class="tab-content">
      <div class="card">
        <div class="card-head">
          <div>
            <h2>Periksa &amp; Uji .env (Paste &amp; Coba)</h2>
            <div class="sub">Tempel isi file <code>.env</code> untuk memvalidasi format, melihat ringkasan aman (secret di-mask), dan menguji koneksi live ke RTDB / Firestore / Neon.</div>
          </div>
        </div>

        <div class="auth-bar" id="auth-bar">
          <span class="sub"><strong>Opsional Auth:</strong> isi jika <code>AUTH_MODE</code> aktif</span>
          <input id="api-key-input" type="password" placeholder="X-API-Key (opsional)" oninput="saveAuthInputs()">
          <input id="bearer-input" type="password" placeholder="Bearer Firebase Token (opsional)" oninput="saveAuthInputs()">
        </div>

        <textarea id="env-input" spellcheck="false" placeholder="# Tempel isi .env Anda di sini...&#10;PORT=8080&#10;AUTH_MODE=off&#10;CORS_ENABLED=true&#10;RATE_LIMIT_ENABLED=true&#10;CACHE_ENABLED=false&#10;FIREBASE_PROJECT_ID=...&#10;FIREBASE_DATABASE_URL=https://...firebaseio.com&#10;GOOGLE_APPLICATION_CREDENTIALS=/path/to/service-account.json&#10;NEON_DATABASE_URL=postgres://..."></textarea>

        <div class="actions">
          <button class="btn primary" id="btn-test-conn" onclick="runEnvTest(true)">Periksa &amp; Uji Koneksi</button>
          <button class="btn" id="btn-test-syntax" onclick="runEnvTest(false)">Validasi Sintaks Saja</button>
          <button class="btn" onclick="fillTemplate()">Isi Contoh .env</button>
          <button class="btn" onclick="clearEnvTest()">Bersihkan</button>
        </div>

        <div id="env-result" class="hidden"></div>
      </div>
    </section>
  </main>

  <script>
    const apiKeyEl = document.getElementById('api-key-input');
    const bearerEl = document.getElementById('bearer-input');
    apiKeyEl.value = sessionStorage.getItem('gw_api_key') || '';
    bearerEl.value = sessionStorage.getItem('gw_bearer') || '';

    function saveAuthInputs() {
      sessionStorage.setItem('gw_api_key', apiKeyEl.value.trim());
      sessionStorage.setItem('gw_bearer', bearerEl.value.trim());
    }

    function authHeaders() {
      const h = {};
      if (apiKeyEl.value.trim()) h['X-API-Key'] = apiKeyEl.value.trim();
      if (bearerEl.value.trim()) h['Authorization'] = 'Bearer ' + bearerEl.value.trim();
      return h;
    }

    function esc(s) {
      return String(s ?? '').replace(/[&<>"']/g, c => ({
        '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
      }[c]));
    }

    function badgeClass(status) {
      if (status === 'ready' || status === 'enabled' || status === 'connected' || status === 'configured') return 'ok';
      if (status === 'disabled') return '';
      return 'err';
    }

    function switchTab(tabId, btn) {
      document.querySelectorAll('.tab-content').forEach(el => el.classList.remove('active'));
      document.querySelectorAll('.nav-btn').forEach(el => el.classList.remove('active'));
      document.getElementById('tab-' + tabId).classList.add('active');
      btn.classList.add('active');
    }

    async function copyText(text) {
      try {
        await navigator.clipboard.writeText(text);
        alert('Tersalin ke clipboard: ' + text);
      } catch (e) {
        prompt('Salin manual:', text);
      }
    }

    async function loadStatus() {
      const btn = document.getElementById('btn-refresh');
      const pillsEl = document.getElementById('gateway-pills');
      const summaryEl = document.getElementById('ready-summary');
      const cardsEl = document.getElementById('db-cards');
      if (btn) btn.disabled = true;
      try {
        const [hRes, rRes] = await Promise.all([fetch('/health'), fetch('/ready')]);
        const hJson = await hRes.json();
        const rJson = await rRes.json();

        const hd = hJson.data || {};
        const rd = rJson.data || {};
        const checks = rd.checks || {};
        const backends = hd.backends || {};

        pillsEl.innerHTML = [
          '<span class="pill">AUTH: ' + esc(hd.auth_mode || '-') + '</span>',
          '<span class="pill ' + (hd.cors_enabled ? 'ok' : 'warn') + '">CORS: ' + (hd.cors_enabled ? 'ON' : 'OFF') + '</span>',
          '<span class="pill ' + (hd.rate_limit_enabled ? 'ok' : '') + '">Rate Limit: ' + (hd.rate_limit_enabled ? 'ON' : 'OFF') + '</span>',
          '<span class="pill ' + (hd.cache_enabled ? 'ok' : '') + '">Cache: ' + (hd.cache_enabled ? 'ON' : 'OFF') + '</span>',
        ].join('');

        if (rRes.ok && rJson.ok) {
          summaryEl.textContent = 'Gateway aktif dan siap menerima request.';
        } else {
          summaryEl.textContent = 'Peringatan kesiapan: ' + ((rJson.error && rJson.error.message) || 'periksa koneksi backend');
        }

        const defs = [
          { key: 'rtdb', title: 'Firebase RTDB', info: backends.rtdb || {} },
          { key: 'firestore', title: 'Cloud Firestore', info: backends.firestore || {} },
          { key: 'neon', title: 'Neon PostgreSQL', info: backends.neon || {} },
        ];

        cardsEl.innerHTML = defs.map(d => {
          const checkVal = (checks[d.key] && checks[d.key].status) || checks[d.key] || d.info.status || 'disabled';
          const latency = checks[d.key] && checks[d.key].latency_ms !== undefined ? checks[d.key].latency_ms + ' ms' : '-';
          const allowlist = d.info.allowed_prefixes || d.info.allowed_collections || d.info.allowed_tables || [];
          const rows = [];
          if (d.info.target) rows.push('<div>Target: <code>' + esc(d.info.target) + '</code></div>');
          if (d.info.project_id) rows.push('<div>Project ID: <code>' + esc(d.info.project_id) + '</code></div>');
          if (d.info.max_conns) rows.push('<div>Max Conns: <code>' + esc(d.info.max_conns) + '</code></div>');
          if (d.key === 'neon' && checkVal !== 'disabled') rows.push('<div>Ping Latency: <code>' + esc(latency) + '</code></div>');
          if (allowlist.length) rows.push('<div>Allowlist: <code>' + esc(allowlist.join(', ')) + '</code></div>');
          if (!rows.length) rows.push('<div>Belum dikonfigurasi di environment server.</div>');

          return '<div class="db-box">' +
            '<div class="db-title"><span>' + esc(d.title) + '</span>' +
            '<span class="pill ' + badgeClass(checkVal) + '">' + esc(checkVal) + '</span></div>' +
            '<div class="meta">' + rows.join('') + '</div>' +
          '</div>';
        }).join('');
      } catch (err) {
        summaryEl.textContent = 'Gagal memuat status: ' + err.message;
      } finally {
        if (btn) btn.disabled = false;
      }
    }

    function fillTemplate() {
      document.getElementById('env-input').value = [
        'PORT=8080',
        'AUTH_MODE=off',
        'CORS_ENABLED=true',
        'RATE_LIMIT_ENABLED=true',
        'CACHE_ENABLED=false',
        'FIREBASE_PROJECT_ID=your-project-id',
        'FIREBASE_DATABASE_URL=https://your-project-id-default-rtdb.firebaseio.com',
        'GOOGLE_APPLICATION_CREDENTIALS=/home/ninofelino12/service-account.json',
        'NEON_DATABASE_URL=postgres://user:password@ep-example.ap-southeast-1.aws.neon.tech/neondb?sslmode=require',
      ].join('\n');
    }

    function clearEnvTest() {
      document.getElementById('env-input').value = '';
      const resEl = document.getElementById('env-result');
      resEl.className = 'hidden';
      resEl.innerHTML = '';
    }

    async function runEnvTest(testConnections) {
      const envText = document.getElementById('env-input').value;
      const resEl = document.getElementById('env-result');
      const btnConn = document.getElementById('btn-test-conn');
      const btnSyntax = document.getElementById('btn-test-syntax');
      if (!envText.trim()) {
        resEl.className = 'alert warn';
        resEl.textContent = 'Silakan tempel isi .env terlebih dahulu.';
        return;
      }

      btnConn.disabled = true;
      btnSyntax.disabled = true;
      resEl.className = 'alert';
      resEl.textContent = testConnections ? 'Memeriksa .env dan menguji koneksi ke RTDB, Firestore, dan Neon…' : 'Memvalidasi sintaks .env…';

      try {
        const resp = await fetch('/api/v1/env/test', {
          method: 'POST',
          headers: Object.assign({ 'Content-Type': 'application/json' }, authHeaders()),
          body: JSON.stringify({ env_text: envText, test_connections: testConnections }),
        });
        const json = await resp.json();
        if (resp.ok && json.ok) {
          const d = json.data;
          let html = '<strong>Validasi Berhasil!</strong><br>';
          html += 'Variabel terurai: ' + d.parsed_count + '<br>';
          if (d.invalid_lines && d.invalid_lines.length > 0) {
            html += '<span style="color:var(--warn-fg)">Baris tidak valid: ' + d.invalid_lines.join(', ') + '</span><br>';
          }
          if (testConnections && d.connections) {
            html += '<div style="margin-top:8px; border-top:1px solid var(--border); padding-top:6px;">';
            for (const [k, v] of Object.entries(d.connections)) {
              html += '• <strong>' + esc(k) + '</strong>: ' + esc(v.status) + (v.error ? ' (' + esc(v.error) + ')' : '') + '<br>';
            }
            html += '</div>';
          }
          resEl.className = 'alert ok';
          resEl.innerHTML = html;
        } else {
          const err = json.error || {};
          resEl.className = 'alert err';
          resEl.textContent = 'Gagal: ' + (err.message || 'Kesalahan validasi .env');
        }
      } catch (e) {
        resEl.className = 'alert err';
        resEl.textContent = 'Network error: ' + e.message;
      } finally {
        btnConn.disabled = false;
        btnSyntax.disabled = false;
      }
    }

    async function loadExploreTables() {
      const select = document.getElementById('explore-table-select');
      const alertEl = document.getElementById('explore-alert');
      try {
        const res = await fetch('/api/v1/neon/tables', { headers: authHeaders() });
        const json = await res.json();
        if (res.ok && json.ok) {
          const tables = (json.data && json.data.tables) || [];
          select.innerHTML = '<option value="">-- Pilih tabel (' + tables.length + ') --</option>' +
            tables.map(t => '<option value="' + esc(t.schema + '.' + t.name) + '">' + esc(t.schema + '.' + t.name) + ' (' + esc(t.type) + ')</option>').join('');
          alertEl.className = 'hidden';
        } else {
          const err = json.error || {};
          alertEl.className = 'alert err';
          alertEl.textContent = 'Gagal memuat tabel Neon: ' + (err.message || 'Pastikan Neon PostgreSQL aktif');
        }
      } catch (e) {
        alertEl.className = 'alert err';
        alertEl.textContent = 'Error koneksi: ' + e.message;
      }
    }

    function onExploreTableChange() {
      const select = document.getElementById('explore-table-select');
      if (select.value) {
        loadExploreRows();
      }
    }

    async function loadExploreRows() {
      const select = document.getElementById('explore-table-select');
      const limitEl = document.getElementById('explore-limit');
      const container = document.getElementById('explore-result-container');
      const alertEl = document.getElementById('explore-alert');
      const tableName = select.value;

      if (!tableName) {
        container.innerHTML = '<div class="sub" style="text-align: center; padding: 30px;">Pilih tabel terlebih dahulu.</div>';
        return;
      }

      const limit = limitEl.value || 50;
      container.innerHTML = '<div class="sub" style="text-align: center; padding: 30px;">Memuat data baris...</div>';

      try {
        const res = await fetch('/api/v1/neon/tables/' + encodeURIComponent(tableName) + '?limit=' + limit, { headers: authHeaders() });
        const json = await res.json();
        if (res.ok && json.ok) {
          const rows = (json.data && json.data.rows) || [];
          renderExploreTableRows(rows, 'Tabel: ' + tableName + ' (' + rows.length + ' baris)');
          alertEl.className = 'hidden';
        } else {
          const err = json.error || {};
          container.innerHTML = '<div class="sub" style="text-align: center; padding: 30px; color:var(--err-fg);">Gagal memuat baris: ' + esc(err.message || 'Error') + '</div>';
        }
      } catch (e) {
        container.innerHTML = '<div class="sub" style="text-align: center; padding: 30px; color:var(--err-fg);">Network error: ' + esc(e.message) + '</div>';
      }
    }

    async function runExploreCustomSQL() {
      const sqlInput = document.getElementById('explore-sql-input');
      const container = document.getElementById('explore-result-container');
      const alertEl = document.getElementById('explore-alert');
      const sql = sqlInput.value.trim();

      if (!sql) {
        alertEl.className = 'alert warn';
        alertEl.textContent = 'Masukkan kueri SQL terlebih dahulu.';
        return;
      }

      container.innerHTML = '<div class="sub" style="text-align: center; padding: 30px;">Mengeksekusi SQL...</div>';
      alertEl.className = 'hidden';

      try {
        const res = await fetch('/api/v1/neon/query', {
          method: 'POST',
          headers: Object.assign({ 'Content-Type': 'application/json' }, authHeaders()),
          body: JSON.stringify({ sql: sql })
        });
        const json = await res.json();
        if (res.ok && json.ok) {
          const rows = (json.data && json.data.rows) || [];
          renderExploreTableRows(rows, 'Hasil SQL Query (' + rows.length + ' baris)');
        } else {
          const err = json.error || {};
          container.innerHTML = '<div class="sub" style="text-align: center; padding: 30px; color:var(--err-fg);">Gagal eksekusi SQL: ' + esc(err.message || 'Pastikan NEON_ALLOW_RAW_SQL=true') + '</div>';
        }
      } catch (e) {
        container.innerHTML = '<div class="sub" style="text-align: center; padding: 30px; color:var(--err-fg);">Network error: ' + esc(e.message) + '</div>';
      }
    }

    function renderExploreTableRows(rows, titleInfo) {
      const container = document.getElementById('explore-result-container');
      if (!rows || rows.length === 0) {
        container.innerHTML = '<div class="sub" style="text-align: center; padding: 30px;">' + titleInfo + ' — Tidak ada data (kosong).</div>';
        return;
      }

      const keysSet = new Set();
      rows.forEach(r => Object.keys(r).forEach(k => keysSet.add(k)));
      const cols = Array.from(keysSet);

      let html = '<div style="margin-bottom:8px; font-weight:600; font-size:13px; color:var(--muted);">' + esc(titleInfo) + '</div>';
      html += '<table><thead><tr>';
      cols.forEach(c => {
        html += '<th>' + esc(c) + '</th>';
      });
      html += '</tr></thead><tbody>';

      rows.forEach(r => {
        html += '<tr>';
        cols.forEach(c => {
          let val = r[c];
          if (val === null || val === undefined) {
            val = '<span style="color:var(--muted); font-style:italic;">NULL</span>';
          } else if (typeof val === 'object') {
            val = '<code>' + esc(JSON.stringify(val)) + '</code>';
          } else {
            val = esc(String(val));
          }
          html += '<td>' + val + '</td>';
        });
        html += '</tr>';
      });

      html += '</tbody></table>';
      container.innerHTML = html;
    }

    loadStatus();
    loadExploreTables();
  </script>
</body>
</html>
`
