let activeJwtToken = "";
let recentLogs = [];
let instanceHealthMap = {};

document.addEventListener("DOMContentLoaded", () => {
  initSSE();
  initPresets();
});

function initSSE() {
  const evtSource = new EventSource("/api/dashboard/events");

  evtSource.onmessage = (event) => {
    try {
      const data = JSON.parse(event.data);
      if (data.type === "snapshot") {
        updateSummary(data.summary);
        updateInstances(data.instances);
        recentLogs = data.logs || [];
        renderLogsTable();
      } else if (data.type === "log_event") {
        updateSummary(data.summary);
        updateInstances(data.instances);
        if (data.log) {
          recentLogs.unshift(data.log);
          if (recentLogs.length > 100) recentLogs.pop();
          renderLogsTable();
        }
      } else if (data.type === "heartbeat") {
        updateSummary(data.summary);
        updateInstances(data.instances);
      }
    } catch (e) {
      console.error("Failed to parse SSE payload:", e);
    }
  };

  evtSource.onerror = (err) => {
    console.warn("SSE connection interrupted, retrying...", err);
    document.getElementById("gateway-status").className = "status-badge offline";
  };
}

function updateSummary(summary) {
  if (!summary) return;
  document.getElementById("gateway-status").className = "status-badge online";

  document.getElementById("val-total-reqs").textContent = summary.total_requests.toLocaleString();
  document.getElementById("val-rps").textContent = summary.current_rps.toFixed(1);
  document.getElementById("val-latency").textContent = summary.avg_latency_ms.toFixed(1) + " ms";

  const totalCacheReqs = summary.cache_hits + summary.cache_misses;
  const ratio = totalCacheReqs > 0 ? ((summary.cache_hits / totalCacheReqs) * 100).toFixed(1) : "0.0";
  document.getElementById("val-cache-ratio").textContent = ratio + "%";
  document.getElementById("val-cache-hits").textContent = summary.cache_hits;
  document.getElementById("val-cache-misses").textContent = summary.cache_misses;

  document.getElementById("val-ratelimit-drops").textContent = summary.rate_limit_drops;
  document.getElementById("val-active-pods").textContent = summary.active_instances;
  document.getElementById("val-total-pods").textContent = summary.total_instances;
}

function updateInstances(instances) {
  if (!instances) return;

  const grid = document.getElementById("services-topology-grid");
  const grouped = {};

  instances.forEach(inst => {
    if (!grouped[inst.service]) {
      grouped[inst.service] = [];
    }
    grouped[inst.service].push(inst);
  });

  let html = "";
  for (const [service, list] of Object.entries(grouped)) {
    html += `
      <div class="service-card">
        <div class="service-header">
          <span>${escapeHTML(service)}</span>
          <span class="badge badge-info">${list.length} Pods</span>
        </div>
        <div class="instance-list">
    `;

    list.forEach(inst => {
      const dot = inst.healthy ? '<span class="dot-green"></span>' : '<span class="dot-red"></span>';
      const statusText = inst.healthy ? 'UP' : 'DOWN';
      html += `
        <div class="instance-row">
          <div class="inst-status">
            ${dot}
            <span>${escapeHTML(inst.url)}</span>
          </div>
          <div class="inst-metrics text-muted">
            <span>${inst.active_reqs} reqs</span> • <span>${inst.avg_latency_ms.toFixed(1)}ms</span>
          </div>
        </div>
      `;
    });

    html += `
        </div>
      </div>
    `;
  }

  grid.innerHTML = html;
}

function renderLogsTable() {
  const tbody = document.getElementById("logs-table-body");
  const filter = (document.getElementById("log-search-input").value || "").toLowerCase();

  const filtered = recentLogs.filter(log => {
    if (!filter) return true;
    return (
      (log.path && log.path.toLowerCase().includes(filter)) ||
      (log.client_ip && log.client_ip.toLowerCase().includes(filter)) ||
      (log.service && log.service.toLowerCase().includes(filter)) ||
      (log.auth_user && log.auth_user.toLowerCase().includes(filter)) ||
      (log.status_code && log.status_code.toString().includes(filter))
    );
  });

  if (filtered.length === 0) {
    tbody.innerHTML = `
      <tr>
        <td colspan="10" class="text-center py-4 text-muted">No request logs match the current filter.</td>
      </tr>
    `;
    return;
  }

  let html = "";
  filtered.forEach(log => {
    const timeStr = new Date(log.timestamp).toLocaleTimeString();
    const methodClass = `method-${(log.method || 'GET').toLowerCase()}`;

    let statusClass = "status-2xx";
    if (log.status_code >= 400 && log.status_code < 500) statusClass = "status-4xx";
    if (log.status_code >= 500) statusClass = "status-5xx";

    let flags = [];
    if (log.cache_hit) flags.push('<span class="badge badge-success">CACHE HIT</span>');
    if (log.rate_limited) flags.push('<span class="badge badge-danger">RATE LIMITED</span>');

    html += `
      <tr>
        <td><code>${log.id || '-'}</code></td>
        <td>${timeStr}</td>
        <td><span class="method-badge ${methodClass}">${log.method}</span></td>
        <td><code>${escapeHTML(log.path)}</code></td>
        <td><span class="badge badge-info">${escapeHTML(log.route_id)}</span></td>
        <td><code>${escapeHTML(log.target_url)}</code></td>
        <td><span class="${statusClass}"><strong>${log.status_code}</strong></span></td>
        <td>${log.latency_ms.toFixed(1)} ms</td>
        <td><code>${escapeHTML(log.auth_user || 'anonymous')}</code></td>
        <td>${flags.join(' ')}</td>
      </tr>
    `;
  });

  tbody.innerHTML = html;
}

document.getElementById("log-search-input").addEventListener("input", renderLogsTable);

function clearLogTable() {
  recentLogs = [];
  renderLogsTable();
}

/* API Playground Scenarios */
function initPresets() {
  document.getElementById("req-url").value = "/api/v1/users/profile";
}

function setPreset(type) {
  const method = document.getElementById("req-method");
  const path = document.getElementById("req-url");
  const auth = document.getElementById("req-auth");
  const apiKey = document.getElementById("req-apikey");

  if (type === 'auth') {
    fetchToken();
    return;
  } else if (type === 'user_profile') {
    method.value = "GET";
    path.value = "/api/v1/users/profile";
    if (activeJwtToken) {
      auth.value = "Bearer " + activeJwtToken;
    } else {
      apiKey.value = "gateway-demo-key-123";
    }
  } else if (type === 'orders_history') {
    method.value = "GET";
    path.value = "/api/v1/orders/history";
    apiKey.value = "gateway-demo-key-123";
  } else if (type === 'analytics_public') {
    method.value = "GET";
    path.value = "/api/v1/analytics/overview";
    auth.value = "";
    apiKey.value = "";
  } else if (type === 'create_order') {
    method.value = "POST";
    path.value = "/api/v1/orders/create";
    apiKey.value = "gateway-demo-key-123";
  }
}

async function fetchToken() {
  try {
    const res = await fetch("/api/dashboard/token?username=alex_mercer&role=admin");
    const data = await res.json();
    if (data.token) {
      activeJwtToken = data.token;
      document.getElementById("req-auth").value = "Bearer " + data.token;
      document.getElementById("resp-status-badge").className = "badge badge-success";
      document.getElementById("resp-status-badge").textContent = "JWT Generated";
      document.getElementById("resp-headers-text").textContent = `Token Type: Bearer\nExpires: ${data.expires_at}`;
      document.getElementById("resp-body-json").textContent = JSON.stringify(data, null, 2);
    }
  } catch (e) {
    alert("Failed to fetch token: " + e.message);
  }
}

async function executeApiRequest(e) {
  if (e) e.preventDefault();

  const method = document.getElementById("req-method").value;
  const path = document.getElementById("req-url").value;
  const authHeader = document.getElementById("req-auth").value;
  const apiKeyHeader = document.getElementById("req-apikey").value;
  const bypassCache = document.getElementById("req-bypass-cache").checked;

  const headers = {};
  if (authHeader) headers["Authorization"] = authHeader;
  if (apiKeyHeader) headers["X-API-Key"] = apiKeyHeader;
  if (bypassCache) headers["X-Bypass-Cache"] = "true";

  const targetURL = `http://${window.location.hostname}:8080${path}`;
  const start = performance.now();

  try {
    const res = await fetch(targetURL, { method, headers });
    const end = performance.now();
    const latency = (end - start).toFixed(1);

    const resHeaders = {};
    res.headers.forEach((v, k) => { resHeaders[k] = v; });

    let bodyText = "";
    try {
      const json = await res.json();
      bodyText = JSON.stringify(json, null, 2);
    } catch {
      bodyText = await res.text();
    }

    document.getElementById("resp-status-badge").textContent = `${res.status} ${res.statusText}`;
    if (res.status >= 200 && res.status < 300) {
      document.getElementById("resp-status-badge").className = "badge badge-success";
    } else if (res.status === 429) {
      document.getElementById("resp-status-badge").className = "badge badge-danger";
    } else {
      document.getElementById("resp-status-badge").className = "badge badge-warning";
    }

    document.getElementById("resp-latency-badge").textContent = `${latency} ms`;

    const cacheHeader = res.headers.get("X-Cache") || "NONE";
    document.getElementById("resp-cache-badge").textContent = `X-Cache: ${cacheHeader}`;
    if (cacheHeader === "HIT") {
      document.getElementById("resp-cache-badge").className = "badge badge-success";
    } else {
      document.getElementById("resp-cache-badge").className = "badge badge-info";
    }

    let headerStr = "";
    for (const [k, v] of Object.entries(resHeaders)) {
      headerStr += `${k}: ${v}\n`;
    }
    document.getElementById("resp-headers-text").textContent = headerStr;
    document.getElementById("resp-body-json").textContent = bodyText;

  } catch (err) {
    document.getElementById("resp-status-badge").className = "badge badge-danger";
    document.getElementById("resp-status-badge").textContent = "Fetch Error";
    document.getElementById("resp-body-json").textContent = `Error connecting to Gateway at ${targetURL}: ${err.message}`;
  }
}

async function triggerRateLimitBurst() {
  document.getElementById("req-method").value = "GET";
  document.getElementById("req-url").value = "/api/v1/users/profile";
  document.getElementById("req-apikey").value = "burst-test-client";

  const targetURL = `http://${window.location.hostname}:8080/api/v1/users/profile`;
  const promises = [];

  for (let i = 0; i < 20; i++) {
    promises.push(fetch(targetURL, {
      headers: { "X-API-Key": "burst-test-client" }
    }));
  }

  const results = await Promise.all(promises);
  let rateLimitedCount = 0;
  results.forEach(r => {
    if (r.status === 429) rateLimitedCount++;
  });

  executeApiRequest();
}

function escapeHTML(str) {
  if (!str) return '';
  return str.replace(/[&<>'"]/g, 
    tag => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&quot;' }[tag] || tag)
  );
}
