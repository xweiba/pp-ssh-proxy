import { useEffect, useMemo, useState } from "react";
import { Page, RouteRuleGroup, Server } from "../types";
import { getToken, routeRulesApi, serversApi } from "../api/client";

interface Override {
  domain: string;
  node: string;
}
interface RulesProps {
  onNavigate: (page: Page) => void;
}

type RuleDraft = {
  id?: string;
  name: string;
  expression: string;
  nodeExpression: string;
  mode: "include" | "exclude";
  nodeIds: string[];
  priority: number;
  enabled: boolean;
};

const emptyDraft: RuleDraft = {
  name: "",
  expression: "",
  nodeExpression: "",
  mode: "include",
  nodeIds: [],
  priority: 100,
  enabled: true,
};

function normalizeDomain(input: string) {
  const raw = input
    .trim()
    .replace(/^https?:\/\//, "")
    .replace(/^\*\./, "")
    .split("/")[0]
    .split(":")[0]
    .toLowerCase();
  const parts = raw.split(".").filter(Boolean);
  if (parts.length <= 2) return raw;
  return parts.slice(-2).join(".");
}

function formatDate(s?: string) {
  if (!s) return "—";
  const d = new Date(s);
  return Number.isNaN(d.getTime()) ? "—" : d.toLocaleString();
}

function nodeLabel(id: string, servers: Server[]) {
  const s = servers.find((x) => x.id === id);
  return s ? `${s.name} · ${s.protocol}` : id.slice(0, 10);
}

function chipClass(mode: "include" | "exclude") {
  return mode === "include"
    ? "bg-emerald-500/10 text-emerald-300 border-emerald-400/20"
    : "bg-amber-500/10 text-amber-300 border-amber-400/20";
}

export default function Rules({}: RulesProps) {
  const [overrides, setOverrides] = useState<Override[]>([]);
  const [newDomain, setNewDomain] = useState("");
  const [newNode, setNewNode] = useState("direct");
  const [proxies, setProxies] = useState<{ id: string; name: string }[]>([]);
  const [servers, setServers] = useState<Server[]>([]);
  const [rules, setRules] = useState<RouteRuleGroup[]>([]);
  const [draft, setDraft] = useState<RuleDraft>(emptyDraft);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(
    null,
  );
  const [loading, setLoading] = useState(true);

  const token = getToken();
  const headers: Record<string, string> = token
    ? { Authorization: `Bearer ${token}` }
    : {};

  const proxyCapableServers = useMemo(
    () =>
      servers.filter(
        (s) => !["ssh", "ssh-chain"].includes((s.protocol || "").toLowerCase()),
      ),
    [servers],
  );
  const selectedServers = useMemo(
    () => proxyCapableServers.filter((s) => draft.nodeIds.includes(s.id)),
    [proxyCapableServers, draft.nodeIds],
  );

  const loadAll = async () => {
    setLoading(true);
    try {
      const [ovRes, pRes, serverList, ruleList] = await Promise.all([
        fetch("/api/routes/overrides", { headers }),
        fetch("/api/proxies", { headers }),
        serversApi.list(),
        routeRulesApi.list(),
      ]);
      if (ovRes.ok) setOverrides(await ovRes.json());
      if (pRes.ok) setProxies(await pRes.json());
      setServers(serverList);
      setRules(ruleList.sort((a, b) => (a.priority || 0) - (b.priority || 0)));
    } catch (err) {
      setMessage({
        ok: false,
        text: err instanceof Error ? err.message : "加载规则失败",
      });
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    const pending = localStorage.getItem("pp_proxy_rule_domain");
    if (pending) {
      const domain = normalizeDomain(pending);
      setDraft((prev) => ({
        ...prev,
        name: domain ? `${domain} 专用节点` : prev.name,
        expression: domain || pending,
      }));
      setModalOpen(true);
      localStorage.removeItem("pp_proxy_rule_domain");
    }
    loadAll();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const openCreate = () => {
    setEditingId(null);
    setDraft(emptyDraft);
    setMessage(null);
    setModalOpen(true);
  };

  const addOverride = async () => {
    if (!newDomain) return;
    await fetch("/api/routes/overrides", {
      method: "POST",
      headers: { ...headers, "Content-Type": "application/json" },
      body: JSON.stringify({
        domain: normalizeDomain(newDomain) || newDomain,
        node: newNode,
      }),
    });
    setNewDomain("");
    loadAll();
  };

  const removeOverride = async (domain: string) => {
    await fetch(`/api/routes/overrides?domain=${encodeURIComponent(domain)}`, {
      method: "DELETE",
      headers,
    });
    loadAll();
  };

  const toggleNode = (id: string) => {
    setDraft((prev) => ({
      ...prev,
      nodeIds: prev.nodeIds.includes(id)
        ? prev.nodeIds.filter((x) => x !== id)
        : [...prev.nodeIds, id],
    }));
  };

  const startEdit = (rule: RouteRuleGroup) => {
    setEditingId(rule.id);
    setDraft({
      id: rule.id,
      name: rule.name,
      expression: rule.expression,
      nodeExpression: rule.nodeExpression || "",
      mode: rule.mode,
      nodeIds: rule.nodeIds || [],
      priority: rule.priority || 100,
      enabled: rule.enabled,
    });
    setMessage(null);
    setModalOpen(true);
  };

  const closeModal = () => {
    setEditingId(null);
    setDraft(emptyDraft);
    setModalOpen(false);
  };

  const saveRule = async () => {
    setMessage(null);
    const body: Partial<RouteRuleGroup> = {
      name: draft.name.trim() || draft.expression.trim(),
      expression: draft.expression.trim(),
      nodeExpression: draft.nodeExpression.trim(),
      mode: draft.mode,
      nodeIds: draft.nodeIds,
      priority: Number(draft.priority) || 100,
      enabled: draft.enabled,
    };
    if (!body.expression) {
      setMessage({ ok: false, text: "请输入域名匹配表达式" });
      return;
    }
    if ((body.nodeIds || []).length === 0 && !body.nodeExpression) {
      setMessage({ ok: false, text: "请选择节点或填写节点匹配表达式" });
      return;
    }
    try {
      if (editingId) await routeRulesApi.update(editingId, body);
      else await routeRulesApi.create(body);
      setMessage({
        ok: true,
        text: "规则已保存，正在运行的智能代理会立即使用新规则。",
      });
      closeModal();
      loadAll();
    } catch (err) {
      setMessage({
        ok: false,
        text: err instanceof Error ? err.message : "保存规则失败",
      });
    }
  };

  const deleteRule = async (id: string) => {
    if (!confirm("删除这个规则组？")) return;
    try {
      await routeRulesApi.delete(id);
      setRules((prev) => prev.filter((x) => x.id !== id));
      setMessage({ ok: true, text: "规则已删除" });
    } catch (err) {
      setMessage({
        ok: false,
        text: err instanceof Error ? err.message : "删除规则失败",
      });
    }
  };

  const toggleRuleEnabled = async (rule: RouteRuleGroup) => {
    try {
      const updated = await routeRulesApi.update(rule.id, {
        ...rule,
        enabled: !rule.enabled,
      });
      setRules((prev) =>
        prev
          .map((x) => (x.id === rule.id ? updated : x))
          .sort((a, b) => (a.priority || 0) - (b.priority || 0)),
      );
    } catch (err) {
      setMessage({
        ok: false,
        text: err instanceof Error ? err.message : "切换规则失败",
      });
    }
  };

  if (loading)
    return (
      <div className="flex items-center justify-center h-64 text-slate-500">
        加载中...
      </div>
    );

  return (
    <div className="animate-slide-up space-y-6">
      <div className="flex flex-col gap-4 xl:flex-row xl:items-end xl:justify-between">
        <div>
          <h2 className="text-2xl font-bold text-white tracking-tight">
            规则管理
          </h2>
          <p className="text-slate-400 text-sm mt-1">
            规则由两个匹配值组成：域名表达式决定命中哪些请求，节点表达式/节点列表决定候选节点。
          </p>
        </div>
        <div className="flex flex-col sm:flex-row gap-3 sm:items-center">
          <div className="rounded-2xl border border-emerald-500/20 bg-emerald-500/10 px-4 py-3 text-xs text-emerald-200 max-w-2xl">
            支持关键字、<code className="mx-1 text-emerald-100">||</code>、
            <code className="mx-1 text-emerald-100">&&</code>、
            <code className="mx-1 text-emerald-100">()</code>
            ，不使用正则。域名和节点各自独立匹配。
          </div>
          <button
            onClick={openCreate}
            className="px-4 py-3 rounded-2xl bg-emerald-500 text-slate-950 text-sm font-semibold hover:bg-emerald-400 transition-colors shadow-lg shadow-emerald-950/20"
          >
            新增规则
          </button>
        </div>
      </div>

      {message && (
        <div
          className={`rounded-2xl px-4 py-3 text-sm ${message.ok ? "bg-emerald-500/10 text-emerald-300 border border-emerald-500/20" : "bg-red-500/10 text-red-300 border border-red-500/20"}`}
        >
          {message.text}
        </div>
      )}

      <div
        className={
          rules.length > 0
            ? "grid grid-cols-1 xl:grid-cols-3 gap-4"
            : "grid grid-cols-1 gap-4"
        }
      >
        {rules.length > 0 && (
          <div className="xl:col-span-2">
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
              {rules.map((rule) => (
                <div
                  key={rule.id}
                  className={`rounded-3xl border p-5 transition-colors ${rule.enabled ? "border-slate-800 bg-slate-900" : "border-slate-800/60 bg-slate-900/50 opacity-70"}`}
                >
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-base font-semibold text-white truncate">
                          {rule.name}
                        </h3>
                        <span
                          className={`px-2 py-1 rounded-lg border text-[11px] font-medium ${chipClass(rule.mode)}`}
                        >
                          {rule.mode === "include" ? "包含" : "排除"}
                        </span>
                        <span className="px-2 py-1 rounded-lg bg-slate-800 text-slate-400 text-[11px]">
                          P{rule.priority}
                        </span>
                        {!rule.enabled && (
                          <span className="px-2 py-1 rounded-lg bg-slate-800 text-slate-500 text-[11px]">
                            停用
                          </span>
                        )}
                      </div>
                      <div className="mt-3 grid gap-2">
                        <div className="rounded-xl bg-slate-950/60 border border-slate-800 px-3 py-2">
                          <div className="text-[10px] text-slate-500 mb-1">
                            Domain
                          </div>
                          <code className="text-sm text-emerald-200 break-all">
                            {rule.expression}
                          </code>
                        </div>
                        <div className="rounded-xl bg-slate-950/60 border border-slate-800 px-3 py-2">
                          <div className="text-[10px] text-slate-500 mb-1">
                            Node
                          </div>
                          {rule.nodeExpression ? (
                            <code className="text-sm text-blue-200 break-all">
                              {rule.nodeExpression}
                            </code>
                          ) : (
                            <span className="text-xs text-slate-500">
                              使用下方显式节点列表
                            </span>
                          )}
                        </div>
                      </div>
                    </div>
                    <div className="flex gap-1 shrink-0">
                      <button
                        onClick={() => toggleRuleEnabled(rule)}
                        className="px-2.5 py-1.5 rounded-lg text-xs text-slate-300 hover:bg-slate-800"
                      >
                        {rule.enabled ? "停用" : "启用"}
                      </button>
                      <button
                        onClick={() => startEdit(rule)}
                        className="px-2.5 py-1.5 rounded-lg text-xs text-emerald-300 hover:bg-slate-800"
                      >
                        编辑
                      </button>
                      <button
                        onClick={() => deleteRule(rule.id)}
                        className="px-2.5 py-1.5 rounded-lg text-xs text-red-300 hover:bg-slate-800"
                      >
                        删除
                      </button>
                    </div>
                  </div>
                  <div className="mt-3 flex flex-wrap gap-2">
                    {(rule.nodeIds || []).slice(0, 10).map((id) => (
                      <span
                        key={id}
                        className="px-2.5 py-1 rounded-xl bg-slate-800/80 text-xs text-slate-300"
                      >
                        {nodeLabel(id, servers)}
                      </span>
                    ))}
                    {(rule.nodeIds || []).length > 10 && (
                      <span className="px-2.5 py-1 rounded-xl bg-slate-800 text-xs text-slate-400">
                        +{(rule.nodeIds || []).length - 10}
                      </span>
                    )}
                    {(rule.nodeIds || []).length === 0 &&
                      !rule.nodeExpression && (
                        <span className="text-xs text-red-300">
                          未设置节点条件
                        </span>
                      )}
                  </div>
                  <div className="mt-3 text-[11px] text-slate-600">
                    更新于 {formatDate(rule.updatedAt)}
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}

        <div className="rounded-3xl border border-slate-800 bg-slate-900 p-5 h-fit">
          <div className="flex items-center justify-between mb-4">
            <div>
              <h3 className="text-sm font-semibold text-white">简单覆盖</h3>
              <p className="text-xs text-slate-500 mt-1">
                快速指定某个域名直连、智能或固定代理。
              </p>
            </div>
            <span className="text-[11px] text-slate-500">
              {overrides.length} 条
            </span>
          </div>
          <div className="flex flex-col sm:flex-row xl:flex-col gap-3">
            <input
              value={newDomain}
              onChange={(e) => setNewDomain(e.target.value)}
              placeholder="youtube.com"
              onKeyDown={(e) => e.key === "Enter" && addOverride()}
              className="flex-1 px-3.5 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30"
            />
            <select
              value={newNode}
              onChange={(e) => setNewNode(e.target.value)}
              className="px-3 py-2.5 bg-slate-800 border border-slate-700 rounded-xl text-sm text-white focus:outline-none focus:ring-2 focus:ring-emerald-500/30"
            >
              <option value="direct">直连</option>
              <option value="auto">智能路由</option>
              {proxies.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
            <button
              onClick={addOverride}
              className="px-4 py-2.5 bg-slate-100 text-slate-950 rounded-xl text-sm font-medium hover:bg-white transition-colors"
            >
              添加
            </button>
          </div>
          <div className="mt-4 grid gap-2">
            {overrides.length === 0 ? (
              <div className="text-xs text-slate-600">暂无简单覆盖。</div>
            ) : (
              overrides.map((o) => (
                <div
                  key={o.domain}
                  className="rounded-xl bg-slate-950/50 border border-slate-800 px-3 py-2"
                >
                  <div className="flex items-center justify-between gap-3">
                    <code className="text-xs text-slate-300 truncate">
                      {o.domain}
                    </code>
                    <button
                      onClick={() => removeOverride(o.domain)}
                      className="text-xs text-slate-500 hover:text-red-400 transition-colors"
                    >
                      删除
                    </button>
                  </div>
                  <span className="mt-2 inline-flex text-[11px] px-2 py-1 rounded-lg bg-slate-800 text-slate-300">
                    {o.node === "direct"
                      ? "直连"
                      : o.node === "auto"
                        ? "智能路由"
                        : proxies.find((p) => p.id === o.node)?.name || o.node}
                  </span>
                </div>
              ))
            )}
          </div>
        </div>
      </div>

      {modalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-950/75 backdrop-blur-sm"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) closeModal();
          }}
        >
          <div className="w-full max-w-5xl max-h-[90vh] overflow-hidden rounded-3xl border border-slate-700 bg-slate-900 shadow-2xl">
            <div className="flex items-start justify-between gap-4 border-b border-slate-800 px-6 py-5">
              <div>
                <h3 className="text-lg font-semibold text-white">
                  {editingId ? "编辑规则" : "新增规则"}
                </h3>
                <p className="text-xs text-slate-500 mt-1">
                  域名命中后，再用节点表达式和显式节点列表共同筛选候选节点。
                </p>
              </div>
              <button
                onClick={closeModal}
                className="rounded-xl px-3 py-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
              >
                ✕
              </button>
            </div>

            <div className="overflow-y-auto max-h-[calc(90vh-150px)] p-6 grid grid-cols-1 lg:grid-cols-[1fr,1.2fr] gap-6">
              <div className="space-y-4">
                <label className="block">
                  <span className="text-xs text-slate-400">规则名称</span>
                  <input
                    value={draft.name}
                    onChange={(e) =>
                      setDraft((prev) => ({ ...prev, name: e.target.value }))
                    }
                    placeholder="OpenAI / Claude 专用节点"
                    className="mt-1 w-full px-3 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30"
                  />
                </label>
                <label className="block">
                  <span className="text-xs text-slate-400">
                    Domain 匹配表达式
                  </span>
                  <input
                    value={draft.expression}
                    onChange={(e) =>
                      setDraft((prev) => ({
                        ...prev,
                        expression: e.target.value,
                      }))
                    }
                    placeholder="openai || claude || chatgpt"
                    className="mt-1 w-full px-3 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 font-mono focus:outline-none focus:ring-2 focus:ring-emerald-500/30"
                  />
                  <p className="text-[11px] text-slate-500 mt-1">
                    匹配请求域名，例：<code>youtube || googlevideo</code>
                  </p>
                </label>
                <label className="block">
                  <span className="text-xs text-slate-400">
                    Node 匹配表达式
                  </span>
                  <input
                    value={draft.nodeExpression}
                    onChange={(e) =>
                      setDraft((prev) => ({
                        ...prev,
                        nodeExpression: e.target.value,
                      }))
                    }
                    placeholder="tw || japan || vless"
                    className="mt-1 w-full px-3 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 font-mono focus:outline-none focus:ring-2 focus:ring-emerald-500/30"
                  />
                  <p className="text-[11px] text-slate-500 mt-1">
                    匹配节点名称/协议/ID；可为空，改用右侧显式节点。
                  </p>
                </label>
                <div className="grid grid-cols-2 gap-3">
                  <label className="block">
                    <span className="text-xs text-slate-400">模式</span>
                    <select
                      value={draft.mode}
                      onChange={(e) =>
                        setDraft((prev) => ({
                          ...prev,
                          mode: e.target.value as "include" | "exclude",
                        }))
                      }
                      className="mt-1 w-full px-3 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white focus:outline-none focus:ring-2 focus:ring-emerald-500/30"
                    >
                      <option value="include">包含：只能用命中节点</option>
                      <option value="exclude">排除：不用命中节点</option>
                    </select>
                  </label>
                  <label className="block">
                    <span className="text-xs text-slate-400">优先级</span>
                    <input
                      type="number"
                      value={draft.priority}
                      onChange={(e) =>
                        setDraft((prev) => ({
                          ...prev,
                          priority: Number(e.target.value),
                        }))
                      }
                      className="mt-1 w-full px-3 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white font-mono focus:outline-none focus:ring-2 focus:ring-emerald-500/30"
                    />
                  </label>
                </div>
                <label className="flex items-center gap-2 text-sm text-slate-300">
                  <input
                    type="checkbox"
                    checked={draft.enabled}
                    onChange={(e) =>
                      setDraft((prev) => ({
                        ...prev,
                        enabled: e.target.checked,
                      }))
                    }
                    className="accent-emerald-500"
                  />
                  启用规则
                </label>
              </div>

              <div>
                <div className="flex items-center justify-between mb-3">
                  <div>
                    <span className="text-xs text-slate-400">显式节点列表</span>
                    <p className="text-[11px] text-slate-500 mt-1">
                      可以和 Node 表达式组合，至少设置一个节点条件。
                    </p>
                  </div>
                  <span className="text-[11px] text-slate-500">
                    已选 {draft.nodeIds.length}
                  </span>
                </div>
                {selectedServers.length > 0 && (
                  <div className="mb-3 flex flex-wrap gap-2">
                    {selectedServers.slice(0, 10).map((s) => (
                      <span
                        key={s.id}
                        className="px-2 py-1 rounded-lg bg-emerald-500/10 text-emerald-300 text-[11px]"
                      >
                        {s.name}
                      </span>
                    ))}
                    {selectedServers.length > 10 && (
                      <span className="px-2 py-1 rounded-lg bg-slate-800 text-slate-400 text-[11px]">
                        +{selectedServers.length - 10}
                      </span>
                    )}
                  </div>
                )}
                <div className="max-h-[46vh] overflow-y-auto pr-1 grid grid-cols-1 md:grid-cols-2 gap-2">
                  {proxyCapableServers.map((s) => {
                    const selected = draft.nodeIds.includes(s.id);
                    return (
                      <button
                        key={s.id}
                        onClick={() => toggleNode(s.id)}
                        className={`text-left rounded-2xl border p-3 transition-all ${selected ? "border-emerald-500/50 bg-emerald-500/10" : "border-slate-800 bg-slate-950/40 hover:border-slate-700"}`}
                      >
                        <div className="flex items-start justify-between gap-3">
                          <div className="min-w-0">
                            <div className="truncate text-sm font-medium text-white">
                              {s.name}
                            </div>
                            <div className="mt-1 flex flex-wrap gap-2 text-[11px] text-slate-500">
                              <span className="uppercase text-emerald-300/80">
                                {s.protocol || "unknown"}
                              </span>
                              <span className="font-mono truncate">
                                {s.host}:{s.port}
                              </span>
                            </div>
                          </div>
                          <div
                            className={`h-5 w-5 rounded-full border flex items-center justify-center shrink-0 ${selected ? "border-emerald-400 bg-emerald-400 text-slate-950" : "border-slate-600 text-transparent"}`}
                          >
                            ✓
                          </div>
                        </div>
                      </button>
                    );
                  })}
                </div>
              </div>
            </div>

            <div className="flex items-center justify-between gap-3 border-t border-slate-800 px-6 py-4">
              <div className="text-[11px] text-slate-500">
                保存后会立即影响新的路由决策，详情图会展示命中的 domain/node
                条件。
              </div>
              <div className="flex gap-2">
                <button
                  onClick={closeModal}
                  className="px-4 py-2.5 rounded-xl border border-slate-700 text-slate-300 text-sm hover:bg-slate-800"
                >
                  取消
                </button>
                <button
                  onClick={saveRule}
                  className="px-4 py-2.5 bg-emerald-500 text-slate-950 rounded-xl text-sm font-semibold hover:bg-emerald-400"
                >
                  保存规则
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
