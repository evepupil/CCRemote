import { DATA } from "./data.js";
import { initEmblemCanvas } from "./home.js";
import {
  STAMP_PALETTE,
  TRAIL_COLORS,
  copyText,
  esc,
  evaluateSyncPath,
  layoutGlyphLines,
  makeRng,
  svgBitmapText,
  svgPixelIcon
} from "./graphics.js";

// Route 2: Providers & Core Capabilities (#/providers)
export function renderProviders(main, runtime) {
  document.title = "核心能力与供应商模式" + DATA.copy.siteTitleSuffix;
  let filterMode = "all";
  let selectedId = DATA.capabilities[0].id;

  main.innerHTML = `
    <section class="sub-sec" data-surface="claude">
      <div class="grid">
        <p class="col-1-3 t-micro">(核心能力矩阵)</p>
        <div class="col-5-12">
          <h1 class="t-h1" tabindex="-1">8 项内置工程能力，3 种供应商自由切换。</h1>
          <p class="t-body" style="margin-top:16px;">点击任意像素徽标查看对应源码包、安全边界与直达命令。所有能力均内建于单一 Go 静态二进制中，无需在远端装额外服务。</p>
          <div style="margin-top:24px;display:flex;flex-wrap:wrap;gap:8px;" id="cap-filters">
            <button type="button" class="chip-toggle t-small" data-cf="all" aria-pressed="true">(全部 8 项)</button>
            <button type="button" class="chip-toggle t-small" data-cf="tunnel" aria-pressed="false">(涉及 SSH 隧道)</button>
            <button type="button" class="chip-toggle t-small" data-cf="remote" aria-pressed="false">(作用于远端工作区)</button>
          </div>
        </div>
        <div class="col-full" id="caps-grid-box" style="margin-top:32px;"></div>
        <div class="col-full" id="cap-detail-box" style="margin-top:48px;"></div>
      </div>
    </section>

    <section class="sec" data-surface="paper">
      <div class="grid">
        <p class="col-1-3 t-micro">(供应商三模式)</p>
        <div class="col-5-12">
          <h2 class="t-h2">远端 Claude Code 用哪个后端，一条命令随时切。</h2>
          <p class="t-body" style="margin-top:14px;">三种模式都只向远端会话注入环境变量，不修改远端代码。Git 隧道与供应商隧道独立端口并行，互不干扰。</p>
        </div>
        <div class="col-full" style="margin-top:24px;">
          <table class="data-table responsive-table">
            <thead>
              <tr>
                <th class="t-micro">模式</th>
                <th class="t-micro">切换命令</th>
                <th class="t-micro">远端需登录 Claude？</th>
                <th class="t-micro">请求出口</th>
                <th class="t-micro">隧道形态</th>
                <th class="t-micro">适用场景</th>
              </tr>
            </thead>
            <tbody>
              ${DATA.providers.map(pv => `
                <tr>
                  <td data-label="模式" class="t-small fw-600">${esc(pv.name)}</td>
                  <td data-label="切换命令" class="t-micro t-mono">${esc(pv.cmd)}</td>
                  <td data-label="远端需登录" class="t-micro">${esc(pv.needRemoteLogin)}</td>
                  <td data-label="请求出口" class="t-micro fw-600">${esc(pv.egress)}</td>
                  <td data-label="隧道形态" class="t-micro">${esc(pv.tunnel)}</td>
                  <td data-label="适用场景" class="t-small">${esc(pv.scene)}</td>
                </tr>
              `).join("")}
            </tbody>
          </table>
        </div>
      </div>
    </section>
  `;

  const gridBox = document.getElementById("caps-grid-box");
  const detailBox = document.getElementById("cap-detail-box");
  const filterBtns = Array.from(document.querySelectorAll("#cap-filters [data-cf]"));

  function renderDetail() {
    const cap = DATA.capabilities.find(x => x.id === selectedId) || DATA.capabilities[0];
    detailBox.innerHTML = `
      <div class="venue-details">
        <div style="display:flex;flex-wrap:wrap;justify-content:space-between;align-items:baseline;gap:12px;">
          <div>
            <p class="t-micro t-mono">(当前选中 · ${esc(cap.pkg)})</p>
            <h2 class="t-h2" style="margin-top:4px;">${esc(cap.name)} — ${esc(cap.mode)}</h2>
          </div>
          <div class="cmd-inline">
            <span>$ ${esc(cap.cmd)}</span>
            <button type="button" class="cmd-copy-btn" id="cap-copy-btn">复制</button>
          </div>
        </div>
        <p class="t-body" style="margin-top:16px;">${esc(cap.highlight)}</p>
        <ul class="access-list t-small" style="margin-top:20px;">
          <li><strong>作用范围：</strong><code class="t-mono">${esc(cap.scope)}</code></li>
          <li><strong>安全与兜底：</strong>${esc(cap.safety)}</li>
          <li><strong>对应源码：</strong><code class="t-mono">${esc(cap.pkg)}</code></li>
        </ul>
      </div>
    `;
    document.getElementById("cap-copy-btn").addEventListener("click", e => copyText(cap.cmd, e.currentTarget));
  }

  function renderGrid() {
    const list = DATA.capabilities.filter(cap => {
      if (filterMode === "tunnel") return cap.hasTunnel;
      if (filterMode === "remote") return cap.hasRemote;
      return true;
    });
    if (!list.some(x => x.id === selectedId) && list[0]) selectedId = list[0].id;
    gridBox.innerHTML = `<div class="speakers-preview-grid">
      ${list.map(cap => `
        <figure class="speaker-card">
          <button type="button" class="speaker-card-link" style="width:100%;text-align:left;${cap.id === selectedId ? "outline:3px solid var(--ink);outline-offset:4px;" : ""}" data-select-cap="${esc(cap.id)}">
            <canvas class="portrait-canvas" data-capid="${esc(cap.id)}" role="img" aria-label="${esc(cap.name)}"></canvas>
            <figcaption class="speaker-card-figcap">
              <h3 class="t-lead speaker-card-name">${esc(cap.name)}</h3>
              <p class="t-micro speaker-card-role">${esc(cap.mode)}</p>
              <p class="t-micro t-mono speaker-card-talk">${esc(cap.flag)}</p>
            </figcaption>
          </button>
        </figure>
      `).join("")}
    </div>`;

    list.forEach(cap => {
      const cv = gridBox.querySelector(`canvas[data-capid="${cap.id}"]`);
      if (cv) initEmblemCanvas(cv, cap, runtime);
    });

    gridBox.querySelectorAll("[data-select-cap]").forEach(btn => {
      btn.addEventListener("click", () => {
        selectedId = btn.dataset.selectCap;
        renderGrid();
        renderDetail();
      });
    });
  }

  filterBtns.forEach(btn => {
    btn.addEventListener("click", () => {
      filterMode = btn.dataset.cf;
      filterBtns.forEach(b => b.setAttribute("aria-pressed", b.dataset.cf === filterMode ? "true" : "false"));
      renderGrid();
      renderDetail();
    });
  });

  renderGrid();
  renderDetail();
}

// Route 3: Dual-Tunnel Architecture & Isolation (#/architecture)
export function renderArchitecture(main) {
  document.title = "双隧道架构与隔离" + DATA.copy.siteTitleSuffix;
  let selectedId = DATA.archModules[0].id;

  main.innerHTML = `
    <section class="sub-sec" data-surface="paper">
      <div class="grid">
        <p class="col-1-3 t-micro">(架构蓝图)</p>
        <div class="col-5-12">
          <h1 class="t-h1" tabindex="-1">一份 Go 源码，两端协同，双隧道零凭证。</h1>
          <p class="t-body" style="margin-top:16px;">点击架构图中的任意模块或右侧索引，查看 CCRemote 的内部包分工、SSH 反向隧道机制与每用户隔离目录布局。</p>
        </div>
      </div>

      <div class="grid venue-grid">
        <div class="col-1-8">
          <svg class="venue-svg" id="arch-svg" viewBox="0 0 40 24" shape-rendering="crispEdges" role="img" aria-label="CCRemote 模块架构图"></svg>
          <p class="t-micro" style="margin-top:8px;">(Fig. 2 — CCRemote 模块分层图：本地 CLI 与同步层 → 双反向隧道与迁移引擎 → 远端每用户隔离工作区。)</p>
        </div>
        <div class="col-9-12">
          <div class="venue-room-list" id="arch-list">
            ${DATA.archModules.map(m => `
              <button type="button" class="venue-room-btn t-small" data-mod="${esc(m.id)}" aria-pressed="${m.id === selectedId ? "true" : "false"}">
                <span class="fw-600">${esc(m.label)}</span>
                <span class="t-micro t-mono">${esc(m.chip)}</span>
              </button>
            `).join("")}
          </div>
          <div class="venue-details" id="arch-details"></div>
        </div>
      </div>
    </section>

    <section class="sec" data-surface="ink">
      <div class="grid">
        <p class="col-1-3 t-micro">(同步策略清单)</p>
        <div class="col-5-12">
          <h2 class="t-h2 t-paper">什么该同步、什么该走隧道、什么绝不跨机，界限分明。</h2>
          <p class="t-body t-paper" style="margin-top:16px;opacity:0.86;">每一条边界规则都来自跨 Windows / macOS 长期踩坑总结，防止仓库损坏、跨平台二进制冲突与凭证外泄。</p>
        </div>
        <div class="col-full" style="margin-top:32px;">
          <table class="data-table responsive-table">
            <thead>
              <tr>
                <th class="t-micro">编号</th>
                <th class="t-micro">内容类别</th>
                <th class="t-micro">处理方式</th>
                <th class="t-micro">工程原因</th>
              </tr>
            </thead>
            <tbody>
              ${DATA.syncPolicy.map(g => `
                <tr>
                  <td data-label="编号" class="t-micro t-mono">${esc(g.id.toUpperCase())}</td>
                  <td data-label="内容类别" class="t-small fw-600 t-paper">${esc(g.item)}</td>
                  <td data-label="处理方式" class="t-micro t-mono t-claude">${esc(g.status)}</td>
                  <td data-label="工程原因" class="t-small t-paper">${esc(g.reason)}</td>
                </tr>
              `).join("")}
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <section class="sec" data-surface="claude">
      <div class="grid">
        <p class="col-1-3 t-micro">(双端目录布局)</p>
        <div class="col-5-12">
          <h2 class="t-h2">每用户一根隔离树，本地配置极简透明。</h2>
          <div class="code-header" style="margin-top:24px;">
            <span class="t-micro fw-600">远端隔离根目录 (默认 ~/ccr/&lt;user&gt;/)</span>
            <span class="t-micro t-mono">macOS / Linux</span>
          </div>
          <pre class="code-block">~/ccr/&lt;user&gt;/
├── USER                    # 用户名标记文件
├── bin/
│   ├── ccr                 # 远端替身二进制 (ccr-darwin-arm64)
│   └── git -> ccr          # PATH 首位软链，转发 git 回本机
├── claude/                 # 该用户独占的 CLAUDE_CONFIG_DIR
└── workspace/&lt;项目名&gt;/      # 代码工作区（与本地双向同步，无 .git）</pre>

          <div class="code-header" style="margin-top:24px;">
            <span class="t-micro fw-600">本地状态目录 (~/.ccr/)</span>
            <span class="t-micro t-mono">Windows / macOS / Linux</span>
          </div>
          <pre class="code-block">~/.ccr/
├── config.json             # 用户名、SSH 目标、远端根目录、供应商模式
├── projects.json           # 项目注册表（项目名、本地路径、远端路径）
├── ssh_config              # 受管 Host 块副本（排查用）
└── known_hosts             # 首次确认后保存的远端主机指纹</pre>
        </div>
      </div>
    </section>
  `;

  const svg = document.getElementById("arch-svg");
  const detailsEl = document.getElementById("arch-details");
  const listBtns = Array.from(document.querySelectorAll("#arch-list [data-mod]"));

  function paint() {
    let out = `<rect x="0" y="0" width="40" height="24" fill="#FAF8F4" stroke="#141413" stroke-width="0.35"/>`;
    DATA.archModules.forEach(m => {
      const sel = m.id === selectedId;
      out += `<g class="venue-room-shape" data-mod="${esc(m.id)}" tabindex="0" role="button" aria-label="${esc(m.label)}">`;
      out += `<rect x="${m.x}" y="${m.y}" width="${m.w}" height="${m.h}" fill="${m.fill}" stroke="#141413" stroke-width="${sel ? "0.65" : "0.22"}"/>`;
      out += `<text x="${m.x + 0.65}" y="${m.y + 2.15}" font-family="Inter Tight, Noto Sans SC, sans-serif" font-size="1.15" font-weight="700" fill="${m.text}">${esc(m.label)}</text>`;
      out += `<text x="${m.x + 0.65}" y="${m.y + 3.85}" font-family="JetBrains Mono, monospace" font-size="0.78" fill="${m.text}" opacity="0.88">${esc(m.shortPkg || m.pkg)}</text>`;
      out += `<text x="${m.x + 0.65}" y="${m.y + m.h - 1.0}" font-family="JetBrains Mono, monospace" font-size="0.78" font-weight="600" fill="${m.text}">[${esc(m.chip)}]</text>`;
      out += `</g>`;
    });
    svg.innerHTML = out;

    svg.querySelectorAll("[data-mod]").forEach(el => {
      el.addEventListener("click", () => { selectedId = el.dataset.mod; paint(); });
      el.addEventListener("keydown", e => {
        if (e.key === "Enter" || e.key === " ") { e.preventDefault(); selectedId = el.dataset.mod; paint(); }
      });
    });

    listBtns.forEach(b => b.setAttribute("aria-pressed", b.dataset.mod === selectedId ? "true" : "false"));

    const m = DATA.archModules.find(x => x.id === selectedId) || DATA.archModules[0];
    detailsEl.innerHTML = `
      <p class="t-micro t-mono">${esc(m.pkg)} · ${esc(m.chip)}</p>
      <h2 class="t-lead" style="margin-top:6px;">${esc(m.label)}</h2>
      <p class="t-small" style="margin-top:10px;">${esc(m.summary)}</p>
      <ul class="access-list t-small">
        ${m.details.map(d => `<li>${esc(d)}</li>`).join("")}
      </ul>
    `;
  }

  listBtns.forEach(b => b.addEventListener("click", () => { selectedId = b.dataset.mod; paint(); }));
  paint();
}

// Route 4: CLI Reference (#/docs)
export function renderDocs(main) {
  document.title = "CLI 命令手册" + DATA.copy.siteTitleSuffix;
  let query = "";
  let catFilter = "all";
  let openId = "cli-init";

  main.innerHTML = `
    <section class="sub-sec" data-surface="paper">
      <div class="grid">
        <p class="col-1-3 t-micro">(CLI 命令手册)</p>
        <div class="col-5-12">
          <h1 class="t-h1" tabindex="-1">精炼直觉的 ccr 命令集。</h1>
          <p class="t-body" style="margin-top:16px;">涵盖初始化、项目管理、双向同步与冲突裁决、供应商切换、历史会话搬家、隧道保活与体检排障。点击任意一行展开真实用法。</p>
        </div>

        <div class="col-full" style="margin-top:32px;display:flex;flex-wrap:wrap;gap:16px;align-items:flex-end;">
          <div style="min-width:240px;flex:1;max-width:360px;">
            <label class="t-micro" for="docs-search">检索命令或参数</label>
            <input class="text-input" style="margin-top:6px;" type="search" id="docs-search" placeholder="如：resolve、provider、tmux、doctor、sessions">
          </div>
          <div style="display:flex;flex-wrap:wrap;gap:8px;" id="docs-cat-filters">
            <button type="button" class="chip-toggle t-small" data-kf="all" aria-pressed="true">(全部)</button>
            <button type="button" class="chip-toggle t-small" data-kf="sync" aria-pressed="false">(同步与会话)</button>
            <button type="button" class="chip-toggle t-small" data-kf="tunnel" aria-pressed="false">(远端与隧道)</button>
            <button type="button" class="chip-toggle t-small" data-kf="provider" aria-pressed="false">(供应商)</button>
            <button type="button" class="chip-toggle t-small" data-kf="ops" aria-pressed="false">(初始化与排障)</button>
          </div>
        </div>

        <p class="col-full t-micro" id="docs-count" style="margin-top:16px;"></p>
        <div class="col-full" id="docs-table-wrap"></div>
      </div>
    </section>
  `;

  const searchEl = document.getElementById("docs-search");
  const catBtns = Array.from(document.querySelectorAll("#docs-cat-filters [data-kf]"));
  const countEl = document.getElementById("docs-count");
  const tableWrap = document.getElementById("docs-table-wrap");

  function drawTable() {
    const q = query.trim().toLowerCase();
    const list = DATA.docsItems.filter(it => {
      if (catFilter !== "all" && it.cat !== catFilter) return false;
      if (q && !(it.name + " " + it.params + " " + it.summary + " " + it.example).toLowerCase().includes(q)) return false;
      return true;
    });
    countEl.textContent = `显示 ${list.length} / ${DATA.docsItems.length} 组命令`;

    if (list.length === 0) {
      tableWrap.innerHTML = `<p class="t-lead" style="margin-top:32px;">没有匹配的命令或参数。</p>`;
      return;
    }

    tableWrap.innerHTML = `
      <table class="data-table responsive-table">
        <thead>
          <tr>
            <th class="t-micro">分类</th>
            <th class="t-micro">命令</th>
            <th class="t-micro">关键参数</th>
            <th class="t-micro">说明</th>
          </tr>
        </thead>
        <tbody>
          ${list.map(it => {
            const isOpen = openId === it.id;
            return `
              <tr class="talk-row" data-cat="${esc(it.cat)}" data-doc-id="${esc(it.id)}">
                <td data-label="分类" class="t-micro t-mono">${esc(it.kind)}</td>
                <td data-label="命令" class="t-small t-mono fw-600">${esc(it.name)}</td>
                <td data-label="关键参数" class="t-micro t-mono">${esc(it.params)}</td>
                <td data-label="说明" class="t-small">${esc(it.summary)}</td>
              </tr>
              ${isOpen ? `
                <tr class="talk-expand-row">
                  <td colspan="4">
                    <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px;">
                      <span class="t-micro fw-600">用法示例 · ${esc(it.name)}</span>
                      <button type="button" class="cmd-copy-btn" data-copy-example="${esc(it.id)}">复制示例</button>
                    </div>
                    <pre class="code-block">${esc(it.example)}</pre>
                  </td>
                </tr>
              ` : ""}
            `;
          }).join("")}
        </tbody>
      </table>
    `;

    tableWrap.querySelectorAll("[data-doc-id]").forEach(row => {
      row.addEventListener("click", () => {
        openId = openId === row.dataset.docId ? null : row.dataset.docId;
        drawTable();
      });
    });
    tableWrap.querySelectorAll("[data-copy-example]").forEach(btn => {
      btn.addEventListener("click", e => {
        e.stopPropagation();
        const found = DATA.docsItems.find(x => x.id === btn.dataset.copyExample);
        if (found) copyText(found.example, btn);
      });
    });
  }

  searchEl.addEventListener("input", () => { query = searchEl.value; drawTable(); });
  catBtns.forEach(btn => {
    btn.addEventListener("click", () => {
      catFilter = btn.dataset.kf;
      catBtns.forEach(b => b.setAttribute("aria-pressed", b.dataset.kf === catFilter ? "true" : "false"));
      drawTable();
    });
  });
  drawTable();
}

// Route 5: Quick Start & Interactive Init Builder (#/quickstart)
export function renderQuickstart(main) {
  document.title = "快速开始" + DATA.copy.siteTitleSuffix;
  const builder = {
    os: "windows",
    user: "alice",
    host: "alice@192.168.0.68",
    port: "",
    installKey: true,
    provider: "login",
    projectDir: "D:\\project\\my-app"
  };

  main.innerHTML = `
    <section class="sub-sec" data-surface="claude">
      <div class="grid">
        <p class="col-1-3 t-micro">(快速开始)</p>
        <div class="col-5-12">
          <h1 class="t-h1" tabindex="-1">三分钟编译、初始化并开启远端会话。</h1>
          <p class="t-body" style="margin-top:16px;">本机需要 Go 1.25+、系统 OpenSSH 与 Mutagen；远端 Mac / Linux 建议安装 Claude Code 与 tmux。</p>
        </div>

        <div class="col-1-5" style="margin-top:40px;">
          <p class="t-micro">(步骤 01 · 编译本机与远端替身)</p>
          <h2 class="t-lead" style="margin-top:8px;">一条脚本同时产出两端二进制</h2>
          <p class="t-small" style="margin-top:12px;">确保 <code class="t-mono">ccr</code> 与 <code class="t-mono">ccr-darwin-arm64</code> 放在同一目录，<code class="t-mono">ccr init</code> 会自动发现并部署远端 git 替身。</p>
        </div>
        <div class="col-7-12" style="margin-top:40px;">
          <div class="seg-group" style="margin-bottom:12px;" id="qs-os-tabs">
            <button type="button" class="chip-toggle t-micro" data-os="windows" aria-pressed="true">Windows (PowerShell)</button>
            <button type="button" class="chip-toggle t-micro" data-os="unix" aria-pressed="false">macOS / Linux (Bash)</button>
          </div>
          <div class="code-header">
            <span class="t-micro fw-600" id="qs-build-title">Windows 构建与安装 Mutagen</span>
            <button type="button" class="cmd-copy-btn" id="qs-copy-install">复制</button>
          </div>
          <pre class="code-block" id="qs-install-code"></pre>
        </div>

        <div class="col-1-5" style="margin-top:48px;">
          <p class="t-micro">(步骤 02 · 交互式命令生成器)</p>
          <h2 class="t-lead" style="margin-top:8px;">定制你的 <code class="t-mono">ccr</code> 接入命令链</h2>
          <p class="t-small" style="margin-top:12px;">填好用户名、远端目标与供应商模式，右侧即时拼出可直接复制执行的完整启动步骤。</p>
        </div>
        <div class="col-7-12" style="margin-top:48px;">
          <div style="border:2px solid var(--ink);background:var(--card);padding:20px;">
            <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(190px,1fr));gap:14px;">
              <div>
                <label class="t-micro fw-600" for="qs-user">隔离用户名 (--user)</label>
                <input class="text-input t-mono" style="margin-top:6px;" id="qs-user" value="${esc(builder.user)}">
              </div>
              <div>
                <label class="t-micro fw-600" for="qs-host">SSH 目标 (--host)</label>
                <input class="text-input t-mono" style="margin-top:6px;" id="qs-host" value="${esc(builder.host)}">
              </div>
              <div>
                <label class="t-micro fw-600" for="qs-port">SSH 端口 (可选)</label>
                <input class="text-input t-mono" style="margin-top:6px;" id="qs-port" placeholder="默认 22">
              </div>
              <div>
                <label class="t-micro fw-600" for="qs-dir">本地项目路径</label>
                <input class="text-input t-mono" style="margin-top:6px;" id="qs-dir" value="${esc(builder.projectDir)}">
              </div>
            </div>

            <div style="margin-top:18px;">
              <p class="t-micro fw-600">远端 Claude 供应商模式</p>
              <div class="seg-group" style="margin-top:8px;" id="qs-prov-mode">
                <button type="button" class="chip-toggle t-micro" data-pm="login" aria-pressed="true">login (远端自登)</button>
                <button type="button" class="chip-toggle t-micro" data-pm="local" aria-pressed="false">local (本机设置隧道)</button>
                <button type="button" class="chip-toggle t-micro" data-pm="direct" aria-pressed="false">direct (远端直连)</button>
              </div>
            </div>

            <div style="display:flex;flex-wrap:wrap;gap:8px;margin-top:16px;">
              <button type="button" class="chip-toggle t-micro" id="qs-install-key" aria-pressed="true">--install-key (首次自动装免密公钥)</button>
            </div>

            <div style="margin-top:22px;">
              <div class="code-header">
                <span class="t-micro fw-600">生成的完整接入脚本</span>
                <button type="button" class="cmd-copy-btn" id="qs-copy-setup">复制命令</button>
              </div>
              <pre class="code-block" id="qs-setup-output"></pre>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="sec" data-surface="paper" id="faq">
      <div class="grid">
        <p class="col-1-3 t-micro">(常见问题)</p>
        <div class="col-5-12">
          <h2 class="t-h2">关于冲突处理、Git 替身、多用户隔离与断线恢复。</h2>
          <div class="faq-list">
            ${DATA.faq.map((f, idx) => `
              <details class="faq-item"${idx === 0 ? " open" : ""}>
                <summary class="faq-summary t-lead">
                  <span>${esc(f.q)}</span>
                  <span class="faq-icon-plus">${svgPixelIcon("plus", 16)}</span>
                  <span class="faq-icon-minus">${svgPixelIcon("minus", 16)}</span>
                </summary>
                <p class="faq-answer t-body">${esc(f.a)}</p>
              </details>
            `).join("")}
          </div>
        </div>
      </div>
    </section>
  `;

  const buildTitleEl = document.getElementById("qs-build-title");
  const installCodeEl = document.getElementById("qs-install-code");
  const outEl = document.getElementById("qs-setup-output");

  function updateInstallCode() {
    if (builder.os === "windows") {
      buildTitleEl.textContent = "Windows 构建与安装 Mutagen";
      installCodeEl.textContent = `# 1. 安装 Mutagen（仅需装在本机）\nwinget install Mutagen.Mutagen\n\n# 2. 克隆仓库并同时编出 ccr.exe + 远端替身 ccr-darwin-arm64\ngit clone https://github.com/evepupil/CCRemote.git\ncd CCRemote\n.\\build.ps1`;
    } else {
      buildTitleEl.textContent = "macOS / Linux 构建与安装 Mutagen";
      installCodeEl.textContent = `# 1. 安装 Mutagen（macOS 示例）\nbrew install mutagen-io/mutagen/mutagen\n\n# 2. 克隆仓库并构建本机程序与远端替身\ngit clone https://github.com/evepupil/CCRemote.git\ncd CCRemote\n./build.sh --all`;
    }
  }

  function updateCmd() {
    const user = (builder.user || "alice").trim();
    const host = (builder.host || "alice@192.168.0.68").trim();
    const port = (builder.port || "").trim();
    const dir = (builder.projectDir || ".").trim();

    let initLine = `ccr init --user ${user} --host ${host}`;
    if (port && port !== "22") initLine += ` --port ${port}`;
    if (builder.installKey) initLine += " --install-key";

    const lines = ["# 1. 初始化连接、隔离工作区与远端 git 替身", initLine];

    if (builder.provider === "local") {
      lines.push("", "# 2. 启用本机供应商隧道并验通", "ccr provider local --from-claude-settings", "ccr provider test");
    } else if (builder.provider === "direct") {
      lines.push("", "# 2. 配置远端直连 API 端点并验通", "ccr provider direct --url https://api.example.com --key sk-xxx", "ccr provider test");
    }

    lines.push(
      "",
      "# 3. 全链路体检、挂载项目并启动远端 Claude Code",
      "ccr doctor",
      `ccr add ${dir}`,
      "ccr"
    );
    outEl.textContent = lines.join("\n");
  }

  document.querySelectorAll("#qs-os-tabs [data-os]").forEach(btn => {
    btn.addEventListener("click", () => {
      builder.os = btn.dataset.os;
      document.querySelectorAll("#qs-os-tabs [data-os]").forEach(b => b.setAttribute("aria-pressed", b.dataset.os === builder.os ? "true" : "false"));
      updateInstallCode();
    });
  });

  document.getElementById("qs-user").addEventListener("input", e => { builder.user = e.target.value; updateCmd(); });
  document.getElementById("qs-host").addEventListener("input", e => { builder.host = e.target.value; updateCmd(); });
  document.getElementById("qs-port").addEventListener("input", e => { builder.port = e.target.value; updateCmd(); });
  document.getElementById("qs-dir").addEventListener("input", e => { builder.projectDir = e.target.value; updateCmd(); });

  document.querySelectorAll("#qs-prov-mode [data-pm]").forEach(btn => {
    btn.addEventListener("click", () => {
      builder.provider = btn.dataset.pm;
      document.querySelectorAll("#qs-prov-mode [data-pm]").forEach(b => b.setAttribute("aria-pressed", b.dataset.pm === builder.provider ? "true" : "false"));
      updateCmd();
    });
  });

  document.getElementById("qs-install-key").addEventListener("click", e => {
    builder.installKey = !builder.installKey;
    e.currentTarget.setAttribute("aria-pressed", builder.installKey ? "true" : "false");
    updateCmd();
  });

  document.getElementById("qs-copy-install").addEventListener("click", e => {
    copyText(installCodeEl.textContent, e.currentTarget);
  });
  document.getElementById("qs-copy-setup").addEventListener("click", e => {
    copyText(outEl.textContent, e.currentTarget);
  });

  updateInstallCode();
  updateCmd();
}

// Route 6: Sync Route & .ccrignore Sandbox (#/sandbox)
export function renderSandbox(main, runtime) {
  document.title = "同步分流沙箱" + DATA.copy.siteTitleSuffix;

  const form = {
    user: "alice",
    project: "my-app",
    testPath: ".git/COMMIT_EDITMSG",
    ccrignore: "# 项目自定义忽略规则（追加在 26 条内置规则之后）\n*.sqlite\nfixtures/large-videos/\n.env.local"
  };

  let grid = runtime.state.stampGrid.split("");
  let currentColor = "2";
  let painting = false;

  main.innerHTML = `
    <section class="sub-sec" data-surface="ink">
      <div class="grid">
        <p class="col-1-3 t-micro">(同步分流沙箱 & 像素名片)</p>
        <div class="col-5-12">
          <h1 class="t-h1 t-paper" tabindex="-1">实测任意路径会被同步、排除还是走 Git 隧道。</h1>
          <p class="t-body t-paper" style="margin-top:16px;opacity:0.86;">输入项目内任意文件路径或编辑 <code class="t-mono">.ccrignore</code>，实时验证 <code class="t-mono">internal/app/mutagen.go</code> 的分流与忽略决策。右侧还可以下载 <code class="t-mono">.ccrignore</code> 或导出暖陶像素工作区名片。</p>
        </div>
      </div>

      <div class="grid badge-layout">
        <div class="col-1-6">
          <div style="display:flex;flex-direction:column;gap:14px;">
            <div style="display:grid;grid-template-columns:1fr 1fr;gap:12px;">
              <div>
                <label class="t-micro" for="sb-user">隔离用户 (--user)</label>
                <input class="text-input t-mono" style="margin-top:6px;" id="sb-user" value="${esc(form.user)}">
              </div>
              <div>
                <label class="t-micro" for="sb-proj">项目名</label>
                <input class="text-input t-mono" style="margin-top:6px;" id="sb-proj" value="${esc(form.project)}">
              </div>
            </div>

            <div>
              <div style="display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:8px;">
                <label class="t-micro" for="sb-path">待检测文件路径</label>
                <div style="display:flex;flex-wrap:wrap;gap:8px;">
                  <button type="button" class="btn-text t-micro u-anim" data-sample="src/server/handler.go">(源码)</button>
                  <button type="button" class="btn-text t-micro u-anim" data-sample=".git/COMMIT_EDITMSG">(.git)</button>
                  <button type="button" class="btn-text t-micro u-anim" data-sample="node_modules/vite/index.js">(依赖)</button>
                  <button type="button" class="btn-text t-micro u-anim" data-sample=".claude/projects/my-app/memory/deploy.md">(记忆)</button>
                  <button type="button" class="btn-text t-micro u-anim" data-sample=".credentials.json">(凭证)</button>
                </div>
              </div>
              <input class="text-input t-mono" style="margin-top:6px;" id="sb-path" value="${esc(form.testPath)}">
            </div>

            <div id="sb-route-status"></div>

            <div>
              <label class="t-micro" for="sb-ignore">自定义 .ccrignore 规则</label>
              <textarea class="textarea-input t-mono" style="margin-top:6px;min-height:110px;font-size:0.84rem;" id="sb-ignore">${esc(form.ccrignore)}</textarea>
            </div>
          </div>

          <div style="margin-top:28px;padding-top:24px;border-top:var(--rule);">
            <p class="t-micro">(可选 · 16×16 工作区像素徽章)</p>
            <div style="display:flex;flex-wrap:wrap;gap:20px;align-items:flex-start;margin-top:12px;">
              <canvas class="badge-editor-canvas" id="stamp-canvas" style="max-width:224px;" role="img" aria-label="16×16 工作区像素徽章画板"></canvas>
              <div style="flex:1;min-width:160px;">
                <div class="palette-group" id="stamp-palette" style="margin-top:0;">
                  ${STAMP_PALETTE.map(p => `
                    <button type="button" class="palette-swatch" data-col="${p.id}" aria-checked="${p.id === currentColor ? "true" : "false"}" style="background:${p.hex}" title="${p.name}"></button>
                  `).join("")}
                </div>
                <div style="display:flex;flex-wrap:wrap;gap:8px;margin-top:14px;">
                  <button type="button" class="chip-toggle t-micro" id="stamp-random">(随机像素纹)</button>
                  <button type="button" class="chip-toggle t-micro" id="stamp-clear">(清空)</button>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="col-7-12">
          <div class="code-header">
            <span class="t-micro fw-600">生成的 .ccrignore + 内置规则摘要</span>
            <span class="t-micro t-mono" id="sb-session-label">ccr-alice-my-app</span>
          </div>
          <pre class="code-block" id="sb-ignore-preview" style="min-height:200px;"></pre>

          <div style="margin-top:20px;display:flex;flex-wrap:wrap;gap:12px;">
            <button type="button" class="btn-primary t-small" id="sb-dl-ignore"><span>下载 .ccrignore</span></button>
            <button type="button" class="btn-outline t-small" id="sb-dl-svg">导出工作区名片 (.svg)</button>
          </div>

          <svg id="sb-card-svg" viewBox="0 0 420 220" shape-rendering="crispEdges" style="display:block;width:100%;max-width:460px;height:auto;margin-top:20px;border:1.5px solid var(--claude-soft);"></svg>
        </div>
      </div>
    </section>
  `;

  const userEl = document.getElementById("sb-user");
  const projEl = document.getElementById("sb-proj");
  const pathEl = document.getElementById("sb-path");
  const ignoreEl = document.getElementById("sb-ignore");
  const statusEl = document.getElementById("sb-route-status");
  const prevEl = document.getElementById("sb-ignore-preview");
  const sessEl = document.getElementById("sb-session-label");
  const cardSvg = document.getElementById("sb-card-svg");
  const stampCanvas = document.getElementById("stamp-canvas");

  function renderStampCanvas() {
    const size = 224;
    const cell = 14;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    stampCanvas.width = size * dpr;
    stampCanvas.height = size * dpr;
    const ctx = stampCanvas.getContext("2d");
    if (!ctx) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.fillStyle = DATA.tokens.ink;
    ctx.fillRect(0, 0, size, size);
    for (let r = 0; r < 16; r++) {
      for (let c = 0; c < 16; c++) {
        const palObj = STAMP_PALETTE[Number(grid[r * 16 + c])] || STAMP_PALETTE[1];
        ctx.fillStyle = palObj.hex;
        ctx.fillRect(c * cell + 1, r * cell + 1, cell - 1, cell - 1);
      }
    }
  }

  function updateAll() {
    form.user = userEl.value.trim() || "alice";
    form.project = projEl.value.trim() || "my-app";
    form.testPath = pathEl.value;
    form.ccrignore = ignoreEl.value;

    const res = evaluateSyncPath(form.testPath, form.ccrignore);
    const cls = res.verdict === "sync" ? "is-sync" : res.verdict === "tunnel" ? "is-tunnel" : res.verdict === "ignore" ? "is-ignore" : "";
    statusEl.innerHTML = `<div class="guard-banner ${cls} t-small"><div>${esc(res.label)}</div><div class="t-micro" style="margin-top:4px;font-weight:500;">通道：${esc(res.channel)} — ${esc(res.detail)}</div></div>`;

    const sessName = `ccr-${form.user}-${form.project}`;
    sessEl.textContent = sessName;
    prevEl.textContent = `${form.ccrignore.trim()}\n\n# --- CCRemote 内置忽略 (${DATA.defaultIgnores.length} 项，自动生效) ---\n# ${DATA.defaultIgnores.join(", ")}`;

    // Update SVG workspace card
    const logoLayout = layoutGlyphLines(["CCR"], 2);
    let logoRects = "";
    for (let i = 0; i < logoLayout.cells.length; i++) {
      const cell = logoLayout.cells[i];
      logoRects += `<rect x="${(14 + cell.x * 2.2).toFixed(1)}" y="${(10 + cell.y * 1.8).toFixed(1)}" width="2.2" height="1.8" fill="${DATA.tokens.claudeSoft}"/>`;
    }
    let stampRects = "";
    for (let r = 0; r < 16; r++) {
      for (let c = 0; c < 16; c++) {
        const palObj = STAMP_PALETTE[Number(grid[r * 16 + c])] || STAMP_PALETTE[1];
        stampRects += `<rect x="${20 + c * 7}" y="${58 + r * 7}" width="7" height="7" fill="${palObj.hex}"/>`;
      }
    }
    let strip = "";
    for (let i = 0; i < 21; i++) {
      strip += `<rect x="${i * 20}" y="204" width="20" height="16" fill="${TRAIL_COLORS[i % TRAIL_COLORS.length]}"/>`;
    }
    cardSvg.innerHTML = `
      <rect x="0" y="0" width="420" height="220" fill="${DATA.tokens.claude}"/>
      <rect x="0" y="0" width="420" height="38" fill="${DATA.tokens.ink}"/>
      ${logoRects}
      <text x="404" y="24" text-anchor="end" font-family="JetBrains Mono, monospace" font-size="11" fill="${DATA.tokens.claudeSoft}">Host ccr-${esc(form.user.slice(0, 14))}</text>
      ${stampRects}
      <text x="150" y="84" font-family="Inter Tight, Noto Sans SC, sans-serif" font-size="20" font-weight="700" fill="${DATA.tokens.ink}">${esc(form.project.slice(0, 18))}</text>
      <text x="150" y="108" font-family="JetBrains Mono, monospace" font-size="11" fill="${DATA.tokens.ink}">~/ccr/${esc(form.user.slice(0, 12))}/workspace/${esc(form.project.slice(0, 14))}</text>
      <text x="150" y="138" font-family="JetBrains Mono, monospace" font-size="11" fill="${DATA.tokens.ink}">SYNC: Mutagen two-way-safe</text>
      <text x="150" y="160" font-family="JetBrains Mono, monospace" font-size="11" fill="${DATA.tokens.ink}">GIT : ssh -R bin/git · 0 Remote Keys</text>
      ${strip}
    `;
  }

  [userEl, projEl, pathEl, ignoreEl].forEach(el => el.addEventListener("input", updateAll));

  document.querySelectorAll("[data-sample]").forEach(btn => {
    btn.addEventListener("click", () => {
      pathEl.value = btn.dataset.sample;
      updateAll();
    });
  });

  function paintAt(e) {
    const rect = stampCanvas.getBoundingClientRect();
    const c = Math.min(15, Math.max(0, Math.floor(((e.clientX - rect.left) / rect.width) * 16)));
    const r = Math.min(15, Math.max(0, Math.floor(((e.clientY - rect.top) / rect.height) * 16)));
    grid[r * 16 + c] = currentColor;
    runtime.state.stampGrid = grid.join("");
    renderStampCanvas();
    updateAll();
  }
  stampCanvas.addEventListener("pointerdown", e => { e.preventDefault(); painting = true; paintAt(e); });
  stampCanvas.addEventListener("pointermove", e => { if (painting) paintAt(e); });
  window.addEventListener("pointerup", () => { painting = false; });

  document.querySelectorAll("#stamp-palette [data-col]").forEach(btn => {
    btn.addEventListener("click", () => {
      currentColor = btn.dataset.col;
      document.querySelectorAll("#stamp-palette [data-col]").forEach(b => b.setAttribute("aria-checked", b.dataset.col === currentColor ? "true" : "false"));
    });
  });

  document.getElementById("stamp-random").addEventListener("click", () => {
    const rng = makeRng(Date.now());
    const accent = String(2 + Math.floor(rng() * 6));
    const g = new Array(256).fill("1");
    for (let r = 2; r <= 13; r++) {
      for (let c = 0; c < 8; c++) {
        if (rng() < 0.44) { g[r * 16 + c] = accent; g[r * 16 + (15 - c)] = accent; }
      }
    }
    grid = g;
    runtime.state.stampGrid = grid.join("");
    renderStampCanvas();
    updateAll();
  });

  document.getElementById("stamp-clear").addEventListener("click", () => {
    grid = new Array(256).fill("1");
    runtime.state.stampGrid = grid.join("");
    renderStampCanvas();
    updateAll();
  });

  document.getElementById("sb-dl-ignore").addEventListener("click", () => {
    const blob = new Blob([form.ccrignore.trim() + "\n"], { type: "text/plain;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = ".ccrignore";
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  });

  document.getElementById("sb-dl-svg").addEventListener("click", () => {
    const ser = new XMLSerializer();
    const clone = cardSvg.cloneNode(true);
    clone.setAttribute("xmlns", "http://www.w3.org/2000/svg");
    const blob = new Blob([`<?xml version="1.0" encoding="UTF-8"?>\n` + ser.serializeToString(clone)], { type: "image/svg+xml;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `ccremote-${form.project}.svg`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  });

  renderStampCanvas();
  updateAll();
}

// 404 Route
export function renderNotFound(main) {
  document.title = "页面未找到" + DATA.copy.siteTitleSuffix;
  const ch = window.innerWidth >= 768 ? 14 : 8;
  main.innerHTML = `
    <section class="sub-sec" data-surface="claude">
      <div class="grid">
        <div class="col-full">
          ${svgBitmapText("404", ch, DATA.tokens.ink, { className: "notfound-bitmap", ariaHidden: true, bold: true })}
          <h1 class="t-h1" tabindex="-1">未找到对应路由。</h1>
          <div style="margin-top:32px;">
            <a class="btn-text t-lead u-anim" href="#/">(返回 CCRemote 首页)</a>
          </div>
        </div>
      </div>
    </section>
  `;
}
