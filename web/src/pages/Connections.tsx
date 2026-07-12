import { useEffect, useMemo, useState } from "react";
import {
  ConnectionRecord,
  DecisionTrace,
  NodeHealthSnapshot,
  Page,
} from "../types";
import { runtimeApi } from "../api/client";

function fmtDur(d?: number) {
  if (!d) return "—";
  if (d < 1e9) return Math.round(d / 1e6) + "ms";
  return (d / 1e9).toFixed(1) + "s";
}
function fmtSpeed(mbps?: number) {
  const v = mbps || 0;
  return v < 1 ? (v * 1000).toFixed(1) + "Kbps" : v.toFixed(1) + "Mbps";
}
function fmtBytes(b?: number) {
  const v = b || 0;
  return v < 1024
    ? v + "B"
    : v < 1048576
      ? (v / 1024).toFixed(1) + "KB"
      : v < 1073741824
        ? (v / 1048576).toFixed(1) + "MB"
        : (v / 1073741824).toFixed(1) + "GB";
}
function fmtTime(t?: string) {
  return t ? new Date(t).toLocaleTimeString() : "—";
}
function fmtLatestLatency(latency?: number) {
  return latency && latency > 0 ? fmtDur(latency) : "暂无完成";
}
function statusColor(status?: string) {
  return status === "success" || status === "ok" || status === "selected"
    ? "text-emerald-400"
    : status === "failed" ||
        status === "cooldown" ||
        status === "http_error" ||
        status === "no_data"
      ? "text-red-400"
      : status === "running" || status === "pending"
        ? "text-blue-400"
        : "text-slate-400";
}
function dataStatusLabel(c: ConnectionRecord) {
  if (c.dataStatus === "success") return "已取到数据";
  if (c.dataStatus === "http_error") return `HTTP ${c.httpStatus}`;
  if (c.dataStatus === "no_data") return "未取到数据";
  return c.status === "active" ? "传输中" : "待确认";
}
function dataStatusClass(c: ConnectionRecord) {
  if (c.success)
    return "bg-emerald-500/10 text-emerald-300 border-emerald-400/20";
  if (c.dataStatus === "http_error" || c.dataStatus === "no_data")
    return "bg-red-500/10 text-red-300 border-red-400/20";
  return "bg-blue-500/10 text-blue-300 border-blue-400/20";
}

type SortKey =
  | "start"
  | "duration"
  | "download"
  | "upload"
  | "bytes"
  | "domain"
  | "node"
  | "success";

type RouteKey = "direct" | "proxy" | "probe";

type LaneStep = {
  step: NonNullable<DecisionTrace["decisionSteps"]>[number];
  originalIndex: number;
  laneIndex: number;
  latest: boolean;
};

function inferStepPath(
  step: NonNullable<DecisionTrace["decisionSteps"]>[number],
  trace: DecisionTrace,
): RouteKey {
  const explicit = (step.path || "").toLowerCase();
  if (explicit.includes("direct")) return "direct";
  if (explicit.includes("probe") || explicit.includes("background"))
    return "probe";
  if (explicit.includes("proxy") || explicit.includes("node")) return "proxy";
  const text = `${step.stage || ""} ${step.message || ""}`.toLowerCase();
  if (text.includes("direct") || text.includes("直连")) return "direct";
  if (
    text.includes("probe") ||
    text.includes("background") ||
    text.includes("探测") ||
    text.includes("batch")
  )
    return "probe";
  if (
    text.includes("finish") ||
    text.includes("final") ||
    text.includes("selected") ||
    text.includes("完成")
  ) {
    return trace.finalPath === "direct" ? "direct" : "proxy";
  }
  return "proxy";
}

function stepTone(status?: string) {
  if (status === "success" || status === "ok" || status === "selected")
    return "border-emerald-400/50 bg-emerald-500/12 text-emerald-100";
  if (
    status === "failed" ||
    status === "cooldown" ||
    status === "http_error" ||
    status === "no_data"
  )
    return "border-red-400/45 bg-red-500/12 text-red-100";
  if (status === "running" || status === "pending")
    return "border-blue-400/45 bg-blue-500/12 text-blue-100";
  return "border-slate-700 bg-slate-950/75 text-slate-200";
}

function routeDisplay(path?: string) {
  const p = (path || "").toLowerCase();
  if (p === "direct") return "直连";
  if (p === "proxy") return "代理";
  if (p === "probe" || p === "background_probe") return "后台探测";
  if (p === "failed") return "失败";
  if (p === "pending" || !p) return "处理中";
  return path || "—";
}

function statusLabel(status?: string) {
  const s = (status || "").toLowerCase();
  const map: Record<string, string> = {
    success: "成功",
    ok: "正常",
    selected: "已选中",
    failed: "失败",
    timeout: "超时",
    cooldown: "冷却中",
    running: "进行中",
    pending: "等待中",
    skipped: "已跳过",
    reused: "复用中",
    completed: "已完成",
    empty: "无候选",
    info: "信息",
    http_error: "HTTP错误",
    no_data: "无数据",
  };
  return map[s] || status || "信息";
}

function stageLabel(stage?: string) {
  const s = (stage || "").toLowerCase();
  const map: Record<string, string> = {
    start: "开始处理",
    background_probe: "后台探测",
    override: "指定节点",
    candidate: "候选选择",
    proxy_try: "尝试代理",
    proxy_result: "代理结果",
    direct: "直连检查",
    direct_window: "直连窗口",
    session_result: "数据结果",
    finish: "最终落点",
  };
  return map[s] || stage || "决策动作";
}

function localizeMessage(message?: string, error?: string) {
  const raw = message || error || "—";
  return raw
    .replace(/target=/g, "目标=")
    .replace(/domainKey=/g, "域名键=")
    .replace(/mode=/g, "模式=")
    .replace(/reuse running background probe for same domain/g, "复用同域名正在运行的后台探测")
    .replace(/reuse recent probe result; next probe after/g, "复用最近探测结果；下次探测还需")
    .replace(/started background probe for (\d+) nodes/g, "已启动 $1 个节点的后台探测")
    .replace(/try proxy candidate from/g, "尝试代理候选，来源")
    .replace(/proxy dial succeeded; waiting for response data/g, "代理拨号成功，等待确认是否取到数据")
    .replace(/proxy dial succeeded/g, "代理拨号成功")
    .replace(/selected route produced response data/g, "已成功取到响应数据")
    .replace(/session completed without response data/g, "会话结束但未取到响应数据")
    .replace(/HTTP error from upstream/g, "上游返回 HTTP 错误")
    .replace(/direct skipped because previous session got no response data; cooldown until/g, "该完整域名直连上次未取到数据，禁用直连至")
    .replace(/direct in cooldown; proxy completed/g, "直连冷却中，代理已完成")
    .replace(/cached domain best available; balancing among fast nodes/g, "已有该完整域名最佳节点，正在高速节点间负载均衡")
    .replace(/proxy failed/g, "代理失败")
    .replace(/selected by ([^ ]+) among (\d+) candidates/g, "从 $2 个候选中按 $1 选择")
    .replace(/reuse domain best node \(same domain stickiness\)/g, "复用当前域名最佳节点（同域名粘性）")
    .replace(/direct did not finish within/g, "直连未在窗口内完成")
    .replace(/direct completed within/g, "直连在窗口内完成")
    .replace(/direct window expired; proxy ready/g, "直连窗口到期，代理已就绪")
    .replace(/direct window expired; proxy completed first/g, "直连窗口到期，代理先完成")
    .replace(/direct failed; proxy ready/g, "直连失败，代理已就绪")
    .replace(/proxy failed; direct succeeded/g, "代理失败，直连成功")
    .replace(/proxy unavailable; direct succeeded/g, "代理不可用，直连成功")
    .replace(/direct failed; proxy succeeded/g, "直连失败，代理成功")
    .replace(/private\/internal host/g, "私有/内网目标")
    .replace(/no usable proxy candidate after rules\/cooldown/g, "规则/冷却过滤后无可用代理候选")
    .replace(/cached domain best skipped by rule group/g, "缓存域名最佳节点被规则组跳过")
    .replace(/override node not found/g, "指定节点不存在")
    .replace(/path=/g, "路径=")
    .replace(/direct/g, "直连")
    .replace(/proxy/g, "代理")
    .replace(/background/g, "后台")
    .replace(/probe/g, "探测")
    .replace(/failed/g, "失败")
    .replace(/timeout/g, "超时");
}

function routeBadgeTone(route: RouteKey, selected: boolean, active: boolean) {
  if (selected) return "border-emerald-300/70 bg-emerald-500/20 text-emerald-50";
  if (active) return "border-blue-300/60 bg-blue-500/15 text-blue-50";
  if (route === "probe") return "border-violet-400/35 bg-violet-500/10 text-violet-100";
  return "border-slate-700 bg-slate-950/75 text-slate-300";
}
function probeNodeTone(status?: string) {
  const s = (status || "").toLowerCase();
  if (s === "success" || s === "ok") return "border-emerald-400/25 bg-emerald-500/8";
  if (s === "failed" || s === "timeout") return "border-red-400/25 bg-red-500/8";
  if (s === "running") return "border-blue-400/30 bg-blue-500/10 route-action-live";
  return "border-slate-800 bg-slate-950/55";
}

function ProbeNodeDetails({ probe }: { probe?: DecisionTrace["backgroundProbe"] }) {
  const nodes = probe?.nodes || [];
  if (!probe) return null;
  if (!nodes.length) {
    return (
      <div className="rounded-2xl border border-slate-800 bg-slate-950/40 p-4 text-xs text-slate-500">
        后台探测详情：当前后端还没有上报每节点结果，请等待下一次同域名探测。
      </div>
    );
  }
  const ordered = [...nodes].sort((a, b) => {
    const rank = (s?: string) =>
      s === "running" ? 0 : s === "success" ? 1 : s === "pending" ? 2 : 3;
    const r = rank(a.status) - rank(b.status);
    if (r !== 0) return r;
    return (a.latency || Number.MAX_SAFE_INTEGER) - (b.latency || Number.MAX_SAFE_INTEGER);
  });
  return (
    <div className="rounded-2xl border border-slate-800 bg-slate-950/40 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2 mb-3">
        <div>
          <div className="text-sm font-semibold text-white">后台探测每节点详情</div>
          <div className="text-[11px] text-slate-500">
            批次 {probe.batchId || "—"} · {statusLabel(probe.status)} · 完成 {probe.completedCount}/{probe.nodeCount} · 失败 {probe.failedCount || 0}
          </div>
        </div>
        {probe.bestName && (
          <div className="rounded-full border border-emerald-400/20 bg-emerald-500/10 px-3 py-1 text-[11px] text-emerald-300">
            当前最佳：{probe.bestName} {probe.bestLatency ? `· ${fmtDur(probe.bestLatency)}` : ""}
          </div>
        )}
      </div>
      <div className="max-h-80 overflow-y-auto grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-2 pr-1 route-step-scroll">
        {ordered.map((node) => (
          <div key={node.nodeId} className={`rounded-xl border p-3 text-[11px] ${probeNodeTone(node.status)}`}>
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <div className="truncate font-medium text-slate-100" title={node.nodeName || node.nodeId}>
                  {node.nodeName || node.nodeId}
                </div>
                <div className="mt-1 flex flex-wrap gap-1 text-[10px] text-slate-500">
                  <span>{node.protocol || "未知协议"}</span>
                  <span>·</span>
                  <span>{node.nodeId?.slice(0, 8)}</span>
                </div>
              </div>
              <span className={`shrink-0 rounded-full border px-2 py-0.5 text-[10px] ${statusColor(node.status)} border-white/10 bg-white/[0.03]`}>
                {statusLabel(node.status)}
              </span>
            </div>
            <div className="mt-2 grid grid-cols-2 gap-2 text-[10px]">
              <div className="rounded-lg bg-black/20 px-2 py-1">
                <div className="text-slate-600">耗时</div>
                <div className="font-mono text-slate-300">{node.latency ? fmtDur(node.latency) : "—"}</div>
              </div>
              <div className="rounded-lg bg-black/20 px-2 py-1">
                <div className="text-slate-600">完成时间</div>
                <div className="font-mono text-slate-300">{node.finishedAt ? fmtTime(node.finishedAt) : node.startedAt ? "探测中" : "等待"}</div>
              </div>
            </div>
            {node.error && (
              <div className="mt-2 rounded-lg border border-red-400/10 bg-red-500/5 px-2 py-1.5 text-[10px] text-red-200 line-clamp-2" title={node.error}>
                {node.error}
              </div>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}


function metricPair(down?: number, up?: number, formatter = fmtSpeed) {
  return `↓ ${formatter(down)} / ↑ ${formatter(up)}`;
}

function RouteGraph({
  trace,
  onEditRule,
}: {
  trace?: DecisionTrace;
  onEditRule?: (domain: string) => void;
}) {
  if (!trace)
    return <div className="text-xs text-slate-600">暂无路由决策详情</div>;
  const bg = trace.backgroundProbe;
  const selected = trace.finalPath || "pending";
  const domain = trace.domainKey || trace.domain || trace.target;
  const directActive = selected === "direct" || !trace.finishedAt;
  const proxyActive = selected === "proxy" || (!trace.finishedAt && !!trace.proxyResult);
  const probeActive = !!bg && (bg.status === "running" || bg.status === "pending" || (bg.completedCount || 0) < (bg.nodeCount || 0));
  const routes: Array<{
    key: RouteKey;
    label: string;
    short: string;
    active: boolean;
    selected: boolean;
    color: string;
    status: string;
    detail: string;
    y: number;
    curve: number;
  }> = [
    {
      key: "direct",
      label: "直连抢跑",
      short: "直连",
      active: directActive,
      selected: selected === "direct",
      color: "#38bdf8",
      status: statusLabel(trace.directResult?.status) || "500ms内可用即命中",
      detail: trace.directResult
        ? `${fmtDur(trace.directResult.latency)} ${trace.directResult.error || ""}`
        : "本机解析，快速失败不阻塞",
      y: 29,
      curve: -25,
    },
    {
      key: "proxy",
      label: "默认/域名最佳代理",
      short: "代理",
      active: proxyActive,
      selected: selected === "proxy",
      color: "#34d399",
      status: statusLabel(trace.proxyResult?.status) || "规则组 → 冷却 → 负载均衡",
      detail: trace.proxyResult
        ? `${trace.proxyResult.nodeName || trace.proxyResult.nodeId || "代理"} · ${fmtDur(trace.proxyResult.latency)}`
        : "保留域名给节点解析",
      y: 50,
      curve: 0,
    },
    {
      key: "probe",
      label: "后台并发探测",
      short: "探测",
      active: probeActive,
      selected: false,
      color: "#a78bfa",
      status: bg
        ? `${statusLabel(bg.status)} ${bg.completedCount}/${bg.nodeCount}`
        : "等待触发",
      detail: bg
        ? `成功最佳 ${bg.bestName || "—"}${bg.bestLatency ? " · " + fmtDur(bg.bestLatency) : ""}${bg.failedCount ? ` · 失败 ${bg.failedCount}` : ""}`
        : "相同域名复用已有任务",
      y: 71,
      curve: 25,
    },
  ];
  const finalLabel =
    selected === "direct"
      ? "直连"
      : trace.selectedName || trace.selectedNode || (selected === "failed" ? "失败" : "处理中");
  const rawSteps = trace.decisionSteps || [];
  const latestRunningIndex = [...rawSteps]
    .map((s, i) => ({ s, i }))
    .reverse()
    .find((x) => x.s.status === "running" || x.s.status === "pending")?.i;
  const latestIndex = latestRunningIndex ?? (rawSteps.length ? rawSteps.length - 1 : -1);
  const laneSteps = routes.reduce(
    (acc, r) => ({ ...acc, [r.key]: [] as LaneStep[] }),
    {} as Record<RouteKey, LaneStep[]>,
  );
  rawSteps.forEach((step, originalIndex) => {
    const lane = inferStepPath(step, trace);
    laneSteps[lane].push({
      step,
      originalIndex,
      laneIndex: laneSteps[lane].length,
      latest: originalIndex === latestIndex,
    });
  });

  const stepPosition = (route: (typeof routes)[number], index: number, total: number) => {
    const safeTotal = Math.max(total, 1);
    const x = safeTotal === 1 ? 50 : 27 + (index * 46) / Math.max(safeTotal - 1, 1);
    const mid = (x - 50) / 50;
    const y = route.y + route.curve * (1 - mid * mid) * 0.22;
    return { left: `${x}%`, top: `${y}%` };
  };

  return (
    <div className="space-y-4">
      <div className="rounded-2xl border border-slate-800 bg-slate-950/40 p-4 overflow-hidden">
        <div className="flex items-center justify-between gap-3 mb-4">
          <div>
            <div className="text-xs text-slate-500">
              实时决策图 · 会话 {trace.sessionId?.slice(0, 8) || "—"} · {rawSteps.length} 个动作
            </div>
            <div className="font-mono text-sm text-white">{domain}</div>
          </div>
          <button
            onClick={() => onEditRule?.(domain)}
            className="px-3 py-1.5 rounded-lg bg-emerald-500/10 text-emerald-300 text-xs hover:bg-emerald-500/20"
          >
            为该域名编辑规则
          </button>
        </div>

        <div className="relative min-h-[560px] rounded-[2rem] border border-slate-800 bg-[radial-gradient(circle_at_18%_50%,rgba(59,130,246,.13),transparent_28%),radial-gradient(circle_at_82%_50%,rgba(16,185,129,.12),transparent_30%),radial-gradient(circle_at_50%_75%,rgba(139,92,246,.10),transparent_30%)] overflow-hidden p-4">
          <div className="pointer-events-none absolute inset-0 opacity-30 bg-[linear-gradient(90deg,transparent,rgba(148,163,184,.08),transparent)] route-scan" />
          <div className="absolute inset-5 rounded-[48%] border border-slate-700/70 shadow-[inset_0_0_80px_rgba(15,23,42,.8)]" />
          <svg className="absolute inset-0 h-full w-full" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
            <defs>
              <filter id="routeGlow" x="-20%" y="-20%" width="140%" height="140%">
                <feGaussianBlur stdDeviation="0.7" result="blur" />
                <feMerge>
                  <feMergeNode in="blur" />
                  <feMergeNode in="SourceGraphic" />
                </feMerge>
              </filter>
            </defs>
            {routes.map((r) => (
              <path
                key={r.key}
                d={`M 17 50 C 36 ${50 + r.curve}, 64 ${50 + r.curve}, 83 50`}
                fill="none"
                stroke={r.color}
                strokeWidth={r.selected ? 1.15 : r.active ? 0.9 : 0.45}
                strokeOpacity={r.selected ? 0.95 : r.active ? 0.72 : 0.32}
                className={r.active ? "route-flow-line" : undefined}
                filter="url(#routeGlow)"
              />
            ))}
          </svg>

          <div className="absolute left-[4%] top-1/2 -translate-y-1/2 w-[21%] max-w-[190px] rounded-3xl border border-blue-400/35 bg-blue-500/12 p-3 text-center shadow-xl backdrop-blur">
            <div className="text-[10px] text-blue-200">入口域名</div>
            <div className="mt-1 truncate font-mono text-xs text-white" title={domain}>{domain}</div>
            <div className="mt-2 text-[10px] text-slate-500">规范化：{trace.domainKey || "—"}</div>
          </div>

          <div className="absolute right-[4%] top-1/2 -translate-y-1/2 w-[21%] max-w-[200px] rounded-3xl border border-emerald-400/35 bg-emerald-500/12 p-3 text-center shadow-xl backdrop-blur">
            <div className="text-[10px] text-emerald-200">最终落点</div>
            <div className="mt-1 truncate text-sm font-semibold text-white" title={finalLabel}>{finalLabel}</div>
            <div className="mt-1 truncate text-[10px] text-slate-400" title={localizeMessage(trace.selectedReason)}>{localizeMessage(trace.selectedReason) || "等待决策完成"}</div>
            <div className="mt-2 text-[10px] text-slate-500">路径：{routeDisplay(selected)}</div>
          </div>

          {routes.map((r) => {
            const steps = laneSteps[r.key];
            return (
              <div key={r.key}>
                <div
                  className={`absolute left-1/2 -translate-x-1/2 rounded-full border px-3 py-1 text-[11px] font-semibold shadow-lg backdrop-blur ${routeBadgeTone(r.key, r.selected, r.active)}`}
                  style={{ top: `${r.y - 9}%` }}
                  title={`${r.status} · ${r.detail}`}
                >
                  <span className="inline-flex items-center gap-1.5">
                    <span className="h-2 w-2 rounded-full route-node-pulse" style={{ backgroundColor: r.color, boxShadow: `0 0 14px ${r.color}` }} />
                    {r.label}
                    <span className="text-slate-400">·</span>
                    {r.selected ? "已命中" : r.active ? "进行中" : "等待"}
                  </span>
                </div>
                {(steps.length ? steps : [{
                  step: { at: "", stage: r.label, message: r.detail, status: r.active ? "running" : "pending", path: r.key },
                  originalIndex: -1,
                  laneIndex: 0,
                  latest: r.active,
                } as LaneStep]).map((x, i, arr) => {
                  const pos = stepPosition(r, i, arr.length);
                  return (
                    <div
                      key={`${r.key}-${x.originalIndex}-${x.step.stage}-${i}`}
                      className={`absolute z-10 w-[min(220px,24vw)] -translate-x-1/2 -translate-y-1/2 rounded-2xl border px-3 py-2 text-[11px] shadow-xl backdrop-blur-md ${stepTone(x.step.status)} ${x.latest ? "route-action-live" : ""}`}
                      style={pos}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-[10px] text-slate-500">
                          {x.originalIndex >= 0 ? `#${x.originalIndex + 1}` : "等待"} {x.step.at ? `· ${fmtTime(x.step.at)}` : ""}
                        </span>
                        <span className={`text-[10px] font-semibold ${statusColor(x.step.status)}`}>{statusLabel(x.step.status)}</span>
                      </div>
                      <div className="mt-1 flex items-center gap-1.5 min-w-0">
                        <span className="h-1.5 w-1.5 shrink-0 rounded-full" style={{ backgroundColor: r.color }} />
                        <span className="font-semibold truncate" title={stageLabel(x.step.stage)}>{stageLabel(x.step.stage)}</span>
                      </div>
                      <div className="mt-1 text-slate-300/90 line-clamp-2" title={localizeMessage(x.step.message, x.step.error)}>
                        {localizeMessage(x.step.message, x.step.error)}
                      </div>
                      {(x.step.nodeName || x.step.nodeId || x.step.error) && (
                        <div className="mt-1 flex flex-wrap gap-1 text-[10px]">
                          {(x.step.nodeName || x.step.nodeId) && (
                            <span className="rounded-md bg-emerald-500/10 px-1.5 py-0.5 text-emerald-300 truncate max-w-[170px]" title={x.step.nodeName || x.step.nodeId}>
                              {x.step.nodeName || x.step.nodeId}
                            </span>
                          )}
                          {x.step.error && (
                            <span className="rounded-md bg-red-500/10 px-1.5 py-0.5 text-red-300 truncate max-w-[170px]" title={x.step.error}>
                              错误
                            </span>
                          )}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            );
          })}
        </div>

        <div className="mt-3 grid grid-cols-1 md:grid-cols-3 gap-3 text-[11px]">
          <div className="rounded-xl bg-slate-950/50 border border-slate-800 p-3">
            <span className="text-slate-500">DNS</span>
            <div className="text-slate-300 mt-1">直连用本机解析；代理路径保持域名交给节点解析。</div>
          </div>
          <div className="rounded-xl bg-slate-950/50 border border-slate-800 p-3">
            <span className="text-slate-500">后台探测</span>
            <div className="text-slate-300 mt-1">
              {bg
                ? `${statusLabel(bg.status)} · 完成 ${bg.completedCount}/${bg.nodeCount} · 失败 ${bg.failedCount || 0} · ${bg.bestName ? `当前最佳 ${bg.bestName}` : bg.lastError ? `最近错误 ${bg.lastError}` : "暂无最佳"}`
                : "当前没有可展示任务；新请求会创建或复用同域名任务。"}
            </div>
          </div>
          <div className="rounded-xl bg-slate-950/50 border border-slate-800 p-3">
            <span className="text-slate-500">冷却/规则</span>
            <div className="text-slate-300 mt-1">跳过 {trace.skippedNodes?.length || 0} 个节点 · 策略快照 {trace.domainPolicy?.length || 0} 条</div>
          </div>
        </div>
      </div>

      <ProbeNodeDetails probe={bg} />

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
        <div className="rounded-xl bg-slate-950/40 border border-slate-800 p-3">
          <div className="text-[11px] text-slate-500 mb-2">决策链文本备份</div>
          <div className="max-h-48 overflow-y-auto space-y-2">
            {rawSteps.map((s, i) => (
              <div key={i} className="text-[11px] text-slate-400">
                <span className="text-slate-600 mr-2">#{i + 1} {fmtTime(s.at)}</span>
                <span className={statusColor(s.status)}>{stageLabel(s.stage)} / {statusLabel(s.status)}</span>
                <span className="ml-2">{localizeMessage(s.message, s.error)}</span>
                {s.nodeName && <span className="text-emerald-300 ml-2">{s.nodeName}</span>}
              </div>
            ))}
          </div>
        </div>
        <div className="rounded-xl bg-slate-950/40 border border-slate-800 p-3">
          <div className="text-[11px] text-slate-500 mb-2">节点网络状态 / 黑屋</div>
          <div className="max-h-48 overflow-y-auto grid grid-cols-1 gap-2">
            <HealthList items={trace.domainPolicy || []} />
          </div>
        </div>
      </div>
    </div>
  );
}

function HealthList({ items }: { items: NodeHealthSnapshot[] }) {
  if (!items.length)
    return <div className="text-[11px] text-slate-600">暂无域名级节点状态</div>;
  return (
    <>
      {items.map((h) => (
        <div
          key={`${h.domainKey}-${h.nodeId}`}
          className="rounded-lg border border-slate-800 bg-slate-900/70 px-2 py-1.5 text-[11px]"
        >
          <div className="flex items-center justify-between gap-2">
            <span className="truncate text-slate-300">{h.nodeName}</span>
            <span className={statusColor(h.status)}>{statusLabel(h.status)}</span>
          </div>
          <div className="mt-1 flex flex-wrap gap-2 text-slate-500">
            <span>{h.protocol}</span>
            <span>失败 {h.failCount}</span>
            <span>{h.lastLatencyMs ? fmtDur(h.lastLatencyMs * 1e6) : "—"}</span>
            {h.cooldownUntil && (
              <span className="text-amber-300">
                冷却到 {fmtTime(h.cooldownUntil)}
              </span>
            )}
          </div>
        </div>
      ))}
    </>
  );
}

function DetailModal({
  conn,
  onClose,
  onEditRule,
}: {
  conn: ConnectionRecord;
  onClose: () => void;
  onEditRule: (domain: string) => void;
}) {
  const trace = conn.routeTrace;
  return (
    <div
      className="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
      onClick={onClose}
    >
      <div
        className="w-full max-w-6xl max-h-[90vh] overflow-y-auto bg-slate-950 border border-slate-800 rounded-3xl p-6 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between mb-4">
          <div>
            <h3 className="text-xl font-bold text-white">连接详情</h3>
            <p className="text-xs text-slate-500 font-mono mt-1">
              会话ID={conn.id} · {conn.target}
            </p>
          </div>
          <button onClick={onClose} className="text-slate-500 hover:text-white">
            ✕
          </button>
        </div>
        <div className="grid grid-cols-1 md:grid-cols-3 gap-3 mb-4">
          {[
            { l: "最新处理耗时", v: fmtLatestLatency(conn.latency), hint: "只取最近一次已完成处理，不使用当前持续时间" },
            { l: "实时上下行速度", v: metricPair(conn.speedIn, conn.speedOut), hint: "↓ 下载 / ↑ 上传" },
            { l: "当前会话总流量", v: metricPair(conn.bytesIn, conn.bytesOut, fmtBytes), hint: "↓ 已下载 / ↑ 已上传" },
          ].map((x) => (
            <div
              key={x.l}
              className="rounded-2xl border border-white/5 bg-white/[0.03] p-3"
            >
              <div className="text-[10px] text-slate-500">{x.l}</div>
              <div
                className="text-sm text-white font-mono truncate"
                title={x.v}
              >
                {x.v}
              </div>
              {x.hint && <div className="mt-1 text-[10px] text-slate-600">{x.hint}</div>}
            </div>
          ))}
        </div>
        <p className="text-[11px] text-slate-500 mb-4">
          成功标签：必须取到响应数据；可见 HTTP 状态码为 4xx/5xx
          时标记失败。HTTPS/ SOCKS
          隧道内状态码后端不可见，可后续配合浏览器扩展补齐。
        </p>
        <RouteGraph trace={trace} onEditRule={onEditRule} />
      </div>
    </div>
  );
}

export default function Connections({
  onNavigate,
}: {
  onNavigate: (page: Page, editId?: string, subPage?: string) => void;
}) {
  const [conns, setConns] = useState<ConnectionRecord[]>([]);
  const [selected, setSelected] = useState<ConnectionRecord | null>(null);
  const [paused, setPaused] = useState(false);
  const [scope, setScope] = useState<"all" | "active">("all");
  const [sortKey, setSortKey] = useState<SortKey>("start");
  const [domainQuery, setDomainQuery] = useState("");

  const fetchConns = async () => {
    try {
      setConns(await runtimeApi.connectionsScoped(scope));
    } catch {}
  };
  useEffect(() => {
    fetchConns();
    if (paused) return;
    const id = setInterval(fetchConns, 1000);
    return () => clearInterval(id);
  }, [paused, scope]);

  const rows = useMemo(() => {
    const q = domainQuery.trim().toLowerCase();
    const matches = (c: ConnectionRecord) => {
      if (!q) return true;
      const haystacks = [c.domainKey, c.domain, c.target]
        .filter(Boolean)
        .map((x) => String(x).toLowerCase());
      const tokens = q.split(/\s+/).filter(Boolean);
      const fuzzy = (needle: string, hay: string) => {
        if (hay.includes(needle)) return true;
        let pos = 0;
        for (const ch of hay) if (ch === needle[pos]) pos++;
        return pos === needle.length;
      };
      return tokens.every((token) => haystacks.some((h) => fuzzy(token, h)));
    };
    return conns.filter(matches).sort((a, b) => {
      const n = (x: ConnectionRecord) =>
        sortKey === "duration"
          ? x.latency || 0
          : sortKey === "download"
            ? x.speedIn
            : sortKey === "upload"
              ? x.speedOut
              : sortKey === "bytes"
                ? x.bytesIn + x.bytesOut
                : sortKey === "success"
                  ? x.success
                    ? 1
                    : 0
                  : 0;
      if (sortKey === "domain")
        return (a.domainKey || a.domain).localeCompare(b.domainKey || b.domain);
      if (sortKey === "node")
        return (a.currentNodeName || "").localeCompare(b.currentNodeName || "");
      if (sortKey === "start")
        return (
          new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime()
        );
      return n(b) - n(a);
    });
  }, [conns, sortKey, domainQuery]);
  const active = conns.filter((c) => c.status === "active").length;
  const history = conns.filter((c) => c.status === "closed").length;
  const editRule = (domain: string) => {
    localStorage.setItem("pp_proxy_rule_domain", domain);
    onNavigate("rules");
  };

  return (
    <div className="animate-slide-up space-y-6">
      <div className="flex items-center justify-between gap-4">
        <div>
          <div className="inline-flex items-center gap-2 rounded-full border border-blue-400/20 bg-blue-500/10 px-3 py-1 text-[11px] text-blue-200 mb-3">
            会话追踪 · 数据成功判定
          </div>
          <h2 className="text-3xl font-bold text-white tracking-tight">
            连接监控
          </h2>
          <p className="text-slate-400 text-sm mt-1">
            {active} 活跃 · {history} 历史 · 默认实时监控，可暂停查看历史
          </p>
        </div>
        <div className="flex gap-2 flex-wrap justify-end">
          <input
            value={domainQuery}
            onChange={(e) => setDomainQuery(e.target.value)}
            placeholder="按域名模糊搜索"
            className="min-w-[220px] px-3 py-2 text-xs bg-slate-900 border border-slate-700 text-slate-200 placeholder:text-slate-600 rounded-xl focus:outline-none focus:ring-2 focus:ring-blue-500/30"
          />
          <select
            value={scope}
            onChange={(e) => setScope(e.target.value as "all" | "active")}
            className="px-3 py-2 text-xs bg-slate-900 border border-slate-700 text-slate-300 rounded-xl"
          >
            <option value="all">实时 + 历史</option>
            <option value="active">仅活跃</option>
          </select>
          <select
            value={sortKey}
            onChange={(e) => setSortKey(e.target.value as SortKey)}
            className="px-3 py-2 text-xs bg-slate-900 border border-slate-700 text-slate-300 rounded-xl"
          >
            <option value="start">按开始时间</option>
            <option value="duration">按最新处理耗时</option>
            <option value="download">按实时下载速度</option>
            <option value="upload">按实时上传速度</option>
            <option value="bytes">按总流量</option>
            <option value="domain">按域名</option>
            <option value="node">按节点</option>
            <option value="success">按成功</option>
          </select>
          <button
            onClick={() => setPaused(!paused)}
            className={`px-3 py-2 text-xs rounded-xl border ${paused ? "bg-amber-500/10 text-amber-400 border-amber-500/20" : "bg-emerald-500/10 text-emerald-300 border-emerald-500/20"}`}
          >
            {paused ? "继续监控" : "暂停监控"}
          </button>
        </div>
      </div>
      {rows.length === 0 ? (
        <div className="text-center py-20 text-slate-600">
          暂无连接，启动代理后自动显示
        </div>
      ) : (
        <div className="glass-card rounded-3xl overflow-hidden">
          <div className="grid grid-cols-9 gap-3 px-4 py-3 text-[10px] font-semibold text-slate-500 uppercase bg-white/[0.03] border-b border-white/5">
            <div className="col-span-2">域名/session</div>
            <div>节点</div>
            <div>决策</div>
            <div className="text-center">最新处理耗时</div>
            <div className="text-center">实时速度</div>
            <div className="text-center">会话总量</div>
            <div className="text-center">探测</div>
            <div className="text-center">成功标签</div>
          </div>
          {rows.map((c) => {
            const tr = c.routeTrace;
            return (
              <div
                key={c.id}
                onClick={() => setSelected(c)}
                className="grid grid-cols-9 gap-3 px-4 py-3 items-center border-b border-white/5 last:border-0 text-xs hover:bg-white/[0.04] cursor-pointer transition-colors"
              >
                <div className="col-span-2 min-w-0">
                  <code className="text-slate-300 truncate block">
                    {c.domainKey || c.domain}
                  </code>
                  <code className="text-[10px] text-slate-600">{c.id}</code>
                </div>
                <span
                  className="text-slate-400 truncate"
                  title={c.currentNodeName}
                >
                  {c.currentNodeName || "决策中"}
                </span>
                <span className="text-slate-400 truncate" title={localizeMessage(tr?.selectedReason)}>
                  {routeDisplay(tr?.finalPath || (c.status === "active" ? "pending" : ""))} · {localizeMessage(tr?.selectedReason) || "—"}
                </span>
                <span className="text-center font-mono text-slate-300" title="只取最近一次已完成处理耗时，不使用当前连接持续时间">
                  {fmtLatestLatency(c.latency)}
                </span>
                <span
                  className="text-center font-mono text-blue-300"
                  title={`实时 ↓ ${fmtSpeed(c.speedIn)} / ↑ ${fmtSpeed(c.speedOut)} · 平均 ↓ ${fmtSpeed(c.avgSpeedIn)} / ↑ ${fmtSpeed(c.avgSpeedOut)}`}
                >
                  {metricPair(c.speedIn, c.speedOut)}
                </span>
                <span
                  className="text-center font-mono text-emerald-300"
                  title={`本会话累计下载/上传`}
                >
                  {metricPair(c.bytesIn, c.bytesOut, fmtBytes)}
                </span>
                <span className="text-center text-[10px] text-slate-500">
                  {tr?.backgroundProbe
                    ? `${tr.backgroundProbe.completedCount}/${tr.backgroundProbe.nodeCount}`
                    : "—"}
                </span>
                <span
                  className={`text-center text-[10px] rounded-full border px-2 py-1 ${dataStatusClass(c)}`}
                >
                  {dataStatusLabel(c)}
                </span>
              </div>
            );
          })}
        </div>
      )}
      {selected && (
        <DetailModal
          conn={selected}
          onClose={() => setSelected(null)}
          onEditRule={editRule}
        />
      )}
    </div>
  );
}
