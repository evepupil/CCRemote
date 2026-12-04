import { DATA } from "./data.js";

export const TRACK_COLORS = [
  DATA.tokens.terracotta,
  DATA.tokens.apricot,
  DATA.tokens.sage,
  DATA.tokens.amber
];

export const TRAIL_COLORS = [
  DATA.tokens.terracotta,
  DATA.tokens.claude,
  DATA.tokens.sage,
  DATA.tokens.amber,
  DATA.tokens.slate,
  DATA.tokens.apricot
];

export const STAMP_PALETTE = [
  { id: "0", name: "Charcoal", hex: DATA.tokens.ink },
  { id: "1", name: "Warm Paper", hex: DATA.tokens.paper },
  { id: "2", name: "Claude Clay", hex: DATA.tokens.claude },
  { id: "3", name: "Terracotta", hex: DATA.tokens.terracotta },
  { id: "4", name: "Apricot", hex: DATA.tokens.apricot },
  { id: "5", name: "Sage", hex: DATA.tokens.sage },
  { id: "6", name: "Amber", hex: DATA.tokens.amber },
  { id: "7", name: "Slate", hex: DATA.tokens.slate },
  { id: "8", name: "Card White", hex: DATA.tokens.card }
];

export function esc(str) {
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

export function hashStr(s) {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 16777619);
  }
  return h >>> 0;
}

export function makeRng(seed) {
  let a = seed >>> 0;
  return function () {
    a |= 0;
    a = (a + 0x6D2B79F5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

export function cubicBezier(x1, y1, x2, y2) {
  return function (t) {
    if (t <= 0) return 0;
    if (t >= 1) return 1;
    let lo = 0, hi = 1, u = t;
    for (let i = 0; i < 12; i++) {
      u = (lo + hi) * 0.5;
      const mu = 1 - u;
      const x = 3 * mu * mu * u * x1 + 3 * mu * u * u * x2 + u * u * u;
      if (x < t) lo = u;
      else hi = u;
    }
    const mu = 1 - u;
    return 3 * mu * mu * u * y1 + 3 * mu * u * u * y2 + u * u * u;
  };
}

export const easeMorph = cubicBezier(0.7, 0, 0.3, 1);
export const easeAssemble = cubicBezier(0.2, 0, 0, 1);

export function layoutGlyphLines(lines, gapRows = 2, useBold = false) {
  const set = useBold ? DATA.glyphsBold : DATA.glyphs;
  let maxCols = 0;
  const cells = [];
  let rowOffset = 0;
  for (let l = 0; l < lines.length; l++) {
    const str = lines[l];
    let colOffset = 0;
    for (let i = 0; i < str.length; i++) {
      const ch = str[i];
      const g = set[ch] || set[" "];
      const w = g[0].length;
      for (let r = 0; r < 9; r++) {
        for (let c = 0; c < w; c++) {
          if (g[r][c] === "#") {
            cells.push({ x: colOffset + c, y: rowOffset + r });
          }
        }
      }
      colOffset += w + (i < str.length - 1 ? 1 : 0);
    }
    if (colOffset > maxCols) maxCols = colOffset;
    rowOffset += 9 + (l < lines.length - 1 ? gapRows : 0);
  }
  return { cols: maxCols, rows: rowOffset, cells };
}

export function svgBitmapText(str, cellH, fill, opts = {}) {
  const layout = layoutGlyphLines(Array.isArray(str) ? str : [str], 2, Boolean(opts.bold));
  const vbW = layout.cols * 5;
  const vbH = layout.rows * 4;
  const color = fill || "currentColor";
  let rects = "";
  if (opts.perCell) {
    for (let i = 0; i < layout.cells.length; i++) {
      const cell = layout.cells[i];
      rects += `<rect x="${cell.x * 5}" y="${cell.y * 4}" width="5" height="4" data-gx="${cell.x}" data-gy="${cell.y}"/>`;
    }
  } else {
    const rowMap = new Map();
    for (let i = 0; i < layout.cells.length; i++) {
      const cell = layout.cells[i];
      if (!rowMap.has(cell.y)) rowMap.set(cell.y, []);
      rowMap.get(cell.y).push(cell.x);
    }
    rowMap.forEach((xs, y) => {
      xs.sort((a, b) => a - b);
      let start = xs[0], prev = xs[0];
      for (let k = 1; k <= xs.length; k++) {
        if (k < xs.length && xs[k] === prev + 1) {
          prev = xs[k];
        } else {
          const span = prev - start + 1;
          rects += `<rect x="${start * 5}" y="${y * 4}" width="${span * 5}" height="4.04"/>`;
          if (k < xs.length) {
            start = xs[k];
            prev = xs[k];
          }
        }
      }
    });
  }
  const wAttr = opts.fluid ? `width="100%"` : `width="${layout.cols * cellH * 1.25}" height="${layout.rows * cellH}"`;
  const cls = opts.className ? ` class="${esc(opts.className)}"` : "";
  const aria = opts.ariaHidden ? ` aria-hidden="true"` : "";
  return `<svg${cls} viewBox="0 0 ${vbW} ${vbH}" ${wAttr} shape-rendering="crispEdges" fill="${color}"${aria}>${rects}</svg>`;
}

export function svgPixelIcon(name, size = 14) {
  const grids = {
    plus: ["..#..","..#..","#####","..#..","..#.."],
    minus: [".....",".....","#####",".....","....."],
    check: ["....#","...#.","#.#..",".#...","....."]
  };
  const g = grids[name] || grids.plus;
  let rects = "";
  for (let y = 0; y < 5; y++) {
    for (let x = 0; x < 5; x++) {
      if (g[y][x] === "#") rects += `<rect x="${x}" y="${y}" width="1" height="1"/>`;
    }
  }
  return `<svg width="${size}" height="${size}" viewBox="0 0 5 5" shape-rendering="crispEdges" fill="currentColor" aria-hidden="true">${rects}</svg>`;
}

export const WEAVES = {
  plus: (x, y, phase) => {
    const px = (x + phase) % 6;
    const py = (y + phase) % 6;
    const inA = (px === 1 && py <= 2) || (py === 1 && px <= 2);
    const inB = (px === 4 && py >= 3) || (py === 4 && px >= 3);
    return (inA || inB) ? 1 : 0;
  },
  cross: (x, y, phase) => {
    const px = (x + phase) % 4;
    const py = (y + phase) % 4;
    return (px === 1 || py === 1) ? 1 : 0;
  },
  tartan: (x, y, phase) => {
    const px = (x + phase) % 4;
    const py = (y + phase) % 4;
    return ((px < 2) !== (py < 2) || (px === 1 && py === 1)) ? 1 : 0;
  },
  basket: (x, y, phase) => {
    const px = (x + phase) % 4;
    const py = (y + phase) % 4;
    const block = ((Math.floor((x + phase) / 4) + Math.floor((y + phase) / 4)) % 2) === 0;
    return block ? (py % 2 === 0 ? 1 : 0) : (px % 2 === 0 ? 1 : 0);
  }
};

// Deterministic 32x32 pixel geometric emblems for CCRemote's 8 capabilities
export function buildModuleEmblemRows(capId) {
  const rows = [];
  for (let y = 0; y < 32; y++) {
    let row = "";
    for (let x = 0; x < 32; x++) {
      const dx = x - 15.5;
      const dy = y - 15.5;
      const dist = Math.hypot(dx, dy);
      const ax = Math.abs(dx);
      const ay = Math.abs(dy);
      let c = "0";
      if (capId === "provider") {
        // Claude-inspired 8-ray starburst
        const ang = Math.atan2(dy, dx);
        const ray = Math.abs(Math.sin(ang * 4));
        if (dist < 12.2 && (ray < 0.26 || dist < 4.2)) c = "1";
        if (dist < 13 && dist > 10.8 && (x + y) % 2 === 0) c = "3";
        if (dist < 2.2) c = "2";
      } else if (capId === "mutagen") {
        // Bidirectional opposing arrows
        if (y >= 9 && y <= 11 && x >= 7 && x <= 24) c = "1";
        if (x >= 19 && x <= 25 && Math.abs(y - 10) <= (25 - x)) c = "1";
        if (y >= 20 && y <= 22 && x >= 7 && x <= 24) c = "2";
        if (x >= 6 && x <= 12 && Math.abs(y - 21) <= (x - 6)) c = "2";
        if (ax <= 2 && ay <= 2) c = "3";
      } else if (capId === "gitproxy") {
        // Tunnel arch + branch nodes
        if (ax >= 9 && ax <= 12 && y >= 10 && y <= 25) c = "1";
        if (y >= 7 && y <= 10 && ax <= 12) c = "1";
        if (Math.hypot(x - 12, y - 16) < 2.6 || Math.hypot(x - 20, y - 22) < 2.6) c = "2";
        if (Math.abs((x - 12) - (y - 16) * 1.2) < 1.3 && y >= 16 && y <= 22) c = "3";
      } else if (capId === "isolation") {
        // Partitioned per-user chambers
        if (ax >= 11 && ax <= 12.5 && ay <= 12.5) c = "1";
        if (ay >= 11 && ay <= 12.5 && ax <= 12.5) c = "1";
        if (ax <= 1.2 && ay <= 11) c = "2";
        if (x >= 7 && x <= 12 && y >= 9 && y <= 22) c = "3";
        if (x >= 19 && x <= 24 && y >= 9 && y <= 22) c = "2";
      } else if (capId === "tmux") {
        // Split terminal panes with prompt chevron
        if (ax >= 11 && ax <= 12.5 && ay <= 11.5) c = "1";
        if (ay >= 10 && ay <= 11.5 && ax <= 12.5) c = "1";
        if (x >= 16 && x <= 17 && y >= 6 && y <= 25) c = "1";
        if (y >= 16 && y <= 17 && x >= 17 && x <= 26) c = "1";
        if (x >= 7 && x <= 12 && Math.abs((x - 7) - Math.abs(y - 13)) <= 1.1) c = "3";
        if (x >= 19 && x <= 24 && (y === 11 || y === 21)) c = "2";
      } else if (capId === "sessions") {
        // Stacked jsonl timeline cards
        if (ax <= 11 && ((y >= 6 && y <= 9) || (y >= 14 && y <= 17) || (y >= 22 && y <= 25))) c = "1";
        if (x >= 7 && x <= 10 && (y === 7 || y === 15 || y === 23)) c = "2";
        if (x >= 13 && x <= 23 && (y === 7 || y === 15 || y === 23)) c = "3";
      } else if (capId === "ssh") {
        // Fingerprint shield + key teeth
        if (ax + ay <= 12.5 && ax <= 10 && ay <= 11) c = "1";
        if (dist <= 6 && dist >= 4) c = "2";
        if (dist <= 2.3) c = "3";
      } else {
        // Doctor diagnostic cross
        if ((ax <= 3.5 && ay <= 11) || (ay <= 3.5 && ax <= 11)) c = "1";
        if (ax <= 1.5 && ay <= 7 || ay <= 1.5 && ax <= 7) c = "2";
        if (ax <= 1.5 && ay <= 1.5) c = "3";
      }
      row += c;
    }
    rows.push(row);
  }
  return rows;
}

// Simulate CCRemote's sync routing & ignore evaluation (matches internal/app/mutagen.go)
export function evaluateSyncPath(rawPath, customIgnoreText) {
  const norm = String(rawPath || "").trim().replace(/\\/g, "/").replace(/^\.\/+/, "");
  if (!norm) {
    return {
      verdict: "empty",
      label: "请输入项目内相对路径",
      channel: "—",
      detail: "例如 src/app.ts、.git/HEAD、node_modules/vite/index.js 或 ~/.claude/projects/.../memory/note.md"
    };
  }
  const lower = norm.toLowerCase();
  const segments = norm.split("/").filter(Boolean);

  // 1. Credentials
  if (lower.includes(".credentials.json") || lower.endsWith("id_ed25519") || lower.endsWith("id_rsa") || lower.endsWith(".pem") || lower.includes(".claude.json")) {
    return {
      verdict: "ignore",
      label: "严格隔离 · 不同步到远端",
      channel: "Blocked (Local Only)",
      detail: "账号登录凭证、SSH 私钥与 ~/.claude.json 强绑定本机，CCRemote 绝不纳入同步，防止共享远端泄露或配置冲突。"
    };
  }

  // 2. .git directory
  if (segments[0] === ".git" || segments.includes(".git")) {
    return {
      verdict: "tunnel",
      label: "有意不同步 · Git 经反向隧道回本机执行",
      channel: "SSH -R GitProxy (bin/git)",
      detail: "Mutagen 强制携带 --ignore-vcs 跳过 .git，避免双端写坏仓库；远端 Claude 敲 git 命令时经 bin/git 替身与一次性 Token 隧道回到本机执行。"
    };
  }

  // 3. Claude project memory
  if (lower.includes("/memory/") || lower.endsWith("/memory") || lower.startsWith("memory/")) {
    return {
      verdict: "sync",
      label: "记忆专路 · Mutagen 实时双向同步",
      channel: "Mutagen (ccr-<user>-<project>-mem)",
      detail: "通过独立记忆同步会话在本地 ~/.claude/projects/<本地编码>/memory 与远端 <claude_dir>/projects/<远端编码>/memory 间实时双向同步。"
    };
  }

  // 4. Historical sessions (.jsonl)
  if (lower.endsWith(".jsonl") && (lower.includes("sessions") || lower.includes(".claude/projects"))) {
    return {
      verdict: "manual",
      label: "不实时同步 · 走一次性会话搬家",
      channel: "ccr sessions import / export",
      detail: "对话 .jsonl 属于追加写文件，双端实时同步容易串行；使用 ccr sessions import/export 按需迁移并自动改写 cwd 路径。"
    };
  }

  // 5. Builtin defaultIgnores + custom .ccrignore
  const customRules = String(customIgnoreText || "")
    .split("\n")
    .map(l => l.trim())
    .filter(l => l && !l.startsWith("#"));
  const allRules = [
    ...DATA.defaultIgnores.map(r => ({ rule: r, source: "内置忽略规则" })),
    ...customRules.map(r => ({ rule: r, source: ".ccrignore 自定义规则" }))
  ];

  for (const item of allRules) {
    const r = item.rule.replace(/\\/g, "/").replace(/\/$/, "");
    if (r.includes("*")) {
      const reStr = "^" + r.replace(/[.+^${}()|[\]\\]/g, "\\$&").replace(/\*/g, ".*") + "$";
      const re = new RegExp(reStr, "i");
      if (re.test(norm) || segments.some(seg => re.test(seg))) {
        return {
          verdict: "ignore",
          label: `跳过同步 · 命中 ${item.source} (${item.rule})`,
          channel: "Ignored by Mutagen",
          detail: "依赖包、构建产物或临时缓存按各自系统独立生成，跳过跨机传输以节省带宽并避免平台二进制互相冲突。"
        };
      }
    } else if (norm === r || norm.startsWith(r + "/") || segments.includes(r)) {
      return {
        verdict: "ignore",
        label: `跳过同步 · 命中 ${item.source} (${item.rule})`,
        channel: "Ignored by Mutagen",
        detail: "依赖包、构建产物或临时缓存按各自系统独立生成，跳过跨机传输以节省带宽并避免平台二进制互相冲突。"
      };
    }
  }

  return {
    verdict: "sync",
    label: "代码主路 · Mutagen two-way-safe 实时双向同步",
    channel: "Mutagen (ccr-<user>-<project>)",
    detail: "本地编辑器修改与远端 Claude Code 写入实时互见；两端同时修改同一文件时记录为冲突，保留双方内容供人工裁决。"
  };
}

export async function copyText(text, btn) {
  const prev = btn ? btn.textContent : "";
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    document.execCommand("copy");
    ta.remove();
  }
  if (btn) {
    btn.textContent = "已复制";
    window.setTimeout(() => {
      btn.textContent = prev;
    }, 1500);
  }
}
