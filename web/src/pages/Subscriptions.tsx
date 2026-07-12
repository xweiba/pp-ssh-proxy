import { useEffect, useState } from "react";
import {
  Subscription,
  SubscriptionConfig,
  SubscriptionImportResult,
} from "../types";
import { subApi } from "../api/client";

function resultText(r: SubscriptionImportResult) {
  const parts = [`解析${r.total}个`, `新增${r.imported}`, `更新${r.updated}`];
  if (r.skipped) parts.push(`跳过${r.skipped}`);
  if (r.filtered) parts.push(`过滤${r.filtered}`);
  if (r.logPath) parts.push(`日志: ${r.logPath}`);
  return parts.join("，");
}

export default function Subscriptions() {
  const [subs, setSubs] = useState<Subscription[]>([]);
  const [subUrl, setSubUrl] = useState("");
  const [subMsg, setSubMsg] = useState<{ ok: boolean; text: string } | null>(
    null,
  );
  const [importing, setImporting] = useState(false);
  const [refreshing, setRefreshing] = useState<string | null>(null);
  const [editing, setEditing] = useState<Record<string, string>>({});
  const [intervals, setIntervals] = useState<Record<string, string>>({});
  const [filterText, setFilterText] = useState("");
  const [filterOpen, setFilterOpen] = useState(false);
  const [filterMsg, setFilterMsg] = useState<{
    ok: boolean;
    text: string;
  } | null>(null);

  const fetchSubs = async () => {
    try {
      setSubs(await subApi.list());
    } catch (err) {
      console.error(err);
    }
  };
  const fetchConfig = async () => {
    try {
      const cfg: SubscriptionConfig = await subApi.getConfig();
      setFilterText(
        (
          cfg.excludeNameExpression ||
          (cfg.excludeNameKeywords || []).join(" || ")
        ).trim(),
      );
    } catch (err) {
      console.error(err);
    }
  };
  useEffect(() => {
    fetchSubs();
    fetchConfig();
  }, []);

  const handleImport = async () => {
    if (!subUrl) return;
    setImporting(true);
    setSubMsg(null);
    try {
      const r = await subApi.importSub(subUrl, "");
      setSubMsg({ ok: true, text: resultText(r) });
      setSubUrl("");
      fetchSubs();
    } catch (err) {
      setSubMsg({
        ok: false,
        text: err instanceof Error ? err.message : "导入失败",
      });
    } finally {
      setImporting(false);
    }
  };

  const handleRefresh = async (id: string) => {
    setRefreshing(id);
    setSubMsg(null);
    try {
      const r = await subApi.refreshSub(id);
      setSubMsg({ ok: true, text: `刷新完成：${resultText(r)}` });
      fetchSubs();
    } catch (err) {
      setSubMsg({
        ok: false,
        text: err instanceof Error ? err.message : "刷新失败",
      });
    } finally {
      setRefreshing(null);
    }
  };

  const handleDelete = async (id: string) => {
    if (!confirm("删除此订阅？节点将保留但取消关联")) return;
    try {
      await subApi.deleteSub(id, false);
      fetchSubs();
    } catch (err) {
      setSubMsg({
        ok: false,
        text: err instanceof Error ? err.message : "删除失败",
      });
    }
  };

  const handleRename = async (id: string) => {
    const name = (editing[id] || "").trim();
    if (!name) return;
    try {
      await subApi.updateSub(id, { name });
      setEditing((prev) => {
        const next = { ...prev };
        delete next[id];
        return next;
      });
      fetchSubs();
    } catch (err) {
      setSubMsg({
        ok: false,
        text: err instanceof Error ? err.message : "重命名失败",
      });
    }
  };

  const handleSaveInterval = async (id: string, fallback: number) => {
    const raw = intervals[id] ?? String(fallback || 0);
    const refreshInterval = Math.max(0, Number.parseInt(raw, 10) || 0);
    try {
      await subApi.updateSub(id, { refreshInterval });
      setIntervals((prev) => {
        const next = { ...prev };
        delete next[id];
        return next;
      });
      fetchSubs();
    } catch (err) {
      setSubMsg({
        ok: false,
        text: err instanceof Error ? err.message : "保存刷新时间失败",
      });
    }
  };

  const saveFilters = async () => {
    setFilterMsg(null);
    try {
      const expression = filterText.trim();
      const cfg = await subApi.updateConfig({
        excludeNameKeywords: [],
        excludeNameExpression: expression,
      });
      setFilterText((cfg.excludeNameExpression || "").trim());
      setFilterMsg({
        ok: true,
        text: expression ? "节点名称过滤规则已保存" : "节点名称过滤已清空",
      });
      setFilterOpen(false);
    } catch (err) {
      setFilterMsg({
        ok: false,
        text: err instanceof Error ? err.message : "保存失败",
      });
    }
  };

  return (
    <div className="animate-slide-up space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-2xl font-bold text-white">订阅管理</h2>
          <p className="text-slate-400 text-sm mt-1">{subs.length} 个订阅</p>
        </div>
      </div>

      <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
        <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">
          添加订阅
        </h3>
        <div className="flex gap-2 flex-wrap">
          <input
            value={subUrl}
            onChange={(e) => setSubUrl(e.target.value)}
            placeholder="订阅 URL (支持 Clash / base64 / SIP008 等)"
            className="min-w-[260px] flex-1 px-3 py-2.5 bg-slate-800 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 font-mono"
          />
          <button
            onClick={handleImport}
            disabled={importing || !subUrl}
            className="px-5 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 disabled:opacity-40"
          >
            {importing ? "导入中..." : "导入"}
          </button>
          <button
            onClick={() => {
              setFilterMsg(null);
              setFilterOpen(true);
            }}
            className="px-4 py-2.5 bg-slate-800 text-slate-200 rounded-xl text-sm font-medium hover:bg-slate-700 border border-slate-700"
          >
            节点名称过滤
          </button>
        </div>
        {subMsg && (
          <div
            className={`text-xs font-medium p-2.5 rounded-lg whitespace-pre-wrap ${subMsg.ok ? "bg-emerald-500/10 text-emerald-400" : "bg-red-500/10 text-red-400"}`}
          >
            {subMsg.text}
          </div>
        )}
        <p className="text-[11px] text-slate-600">
          导入时自动生成订阅名称；如需改名，请在导入后编辑订阅标题。
        </p>
      </div>

      {filterMsg && (
        <div
          className={`text-xs p-2 rounded-lg ${filterMsg.ok ? "bg-emerald-500/10 text-emerald-400" : "bg-red-500/10 text-red-400"}`}
        >
          {filterMsg.text}
        </div>
      )}

      {filterOpen && (
        <div
          className="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setFilterOpen(false);
          }}
        >
          <div className="bg-slate-900 border border-slate-700 rounded-3xl p-6 w-full max-w-2xl shadow-2xl">
            <div className="flex items-start justify-between gap-4 mb-4">
              <div>
                <h3 className="text-lg font-semibold text-white">
                  节点名称过滤
                </h3>
                <p className="text-xs text-slate-500 mt-1">
                  导入/刷新时按节点名称过滤。支持关键字、
                  <code className="mx-1 text-emerald-300">()</code>
                  <code className="mx-1 text-emerald-300">||</code>
                  <code className="mx-1 text-emerald-300">&&</code>
                  ，不使用正则。
                </p>
              </div>
              <button
                onClick={() => setFilterOpen(false)}
                className="rounded-xl px-3 py-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
              >
                ✕
              </button>
            </div>
            <textarea
              autoFocus
              value={filterText}
              onChange={(e) => setFilterText(e.target.value)}
              rows={6}
              placeholder="例如：(剩余 || 流量 || test) || (将在 && 恢复)"
              className="w-full px-3 py-2.5 bg-slate-950 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-600 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 font-mono"
            />
            <div className="mt-3 grid grid-cols-1 md:grid-cols-2 gap-2 text-[11px] text-slate-500">
              <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-3">
                命中表达式的节点会被排除，不会写入节点列表。
              </div>
              <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-3">
                留空表示不过滤；表达式错误时后端会拒绝保存并返回原因。
              </div>
            </div>
            {filterMsg && (
              <div
                className={`mt-3 text-xs p-2 rounded-lg ${filterMsg.ok ? "bg-emerald-500/10 text-emerald-400" : "bg-red-500/10 text-red-400"}`}
              >
                {filterMsg.text}
              </div>
            )}
            <div className="mt-5 flex justify-end gap-2">
              <button
                onClick={() => setFilterText("")}
                className="px-4 py-2 rounded-xl text-slate-400 hover:bg-slate-800"
              >
                清空
              </button>
              <button
                onClick={() => setFilterOpen(false)}
                className="px-4 py-2 rounded-xl text-slate-400 hover:bg-slate-800"
              >
                取消
              </button>
              <button
                onClick={saveFilters}
                className="px-4 py-2 rounded-xl bg-emerald-500 text-white hover:bg-emerald-600"
              >
                保存过滤规则
              </button>
            </div>
          </div>
        </div>
      )}

      {subs.length === 0 ? (
        <div className="text-center py-16 text-slate-600">
          暂无订阅，添加订阅地址自动导入节点
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
          {subs.map((s) => {
            const editingName = Object.prototype.hasOwnProperty.call(
              editing,
              s.id,
            );
            return (
              <div
                key={s.id}
                className="bg-slate-900 border border-slate-800 rounded-3xl p-5 hover:border-slate-700/70 shadow-xl shadow-black/5 flex flex-col min-h-[240px]"
              >
                <div className="flex items-start justify-between mb-4 gap-4">
                  <div className="min-w-0 flex-1">
                    {editingName ? (
                      <div className="flex gap-2 mb-1">
                        <input
                          value={editing[s.id]}
                          onChange={(e) =>
                            setEditing((prev) => ({
                              ...prev,
                              [s.id]: e.target.value,
                            }))
                          }
                          className="flex-1 px-2 py-1 bg-slate-800 border border-slate-700 rounded-lg text-sm text-white"
                        />
                        <button
                          onClick={() => handleRename(s.id)}
                          className="px-2 py-1 text-xs text-emerald-400 hover:bg-slate-800 rounded-lg"
                        >
                          保存
                        </button>
                        <button
                          onClick={() =>
                            setEditing((prev) => {
                              const next = { ...prev };
                              delete next[s.id];
                              return next;
                            })
                          }
                          className="px-2 py-1 text-xs text-slate-400 hover:bg-slate-800 rounded-lg"
                        >
                          取消
                        </button>
                      </div>
                    ) : (
                      <button
                        onClick={() =>
                          setEditing((prev) => ({ ...prev, [s.id]: s.name }))
                        }
                        className="text-left text-base font-semibold text-white hover:text-emerald-400"
                      >
                        {s.name}
                      </button>
                    )}
                    <p className="text-xs text-slate-500 font-mono mt-1 line-clamp-2 break-all">
                      {s.url}
                    </p>
                  </div>
                  <div className="flex flex-col items-end gap-2 shrink-0">
                    <button
                      onClick={() => handleRefresh(s.id)}
                      disabled={refreshing === s.id}
                      className="px-3 py-1.5 text-xs text-blue-400 hover:bg-slate-800 rounded-lg disabled:opacity-40"
                    >
                      {refreshing === s.id ? "刷新中..." : "刷新"}
                    </button>
                    <button
                      onClick={() => handleDelete(s.id)}
                      className="px-3 py-1.5 text-xs text-red-400 hover:bg-slate-800 rounded-lg"
                    >
                      删除
                    </button>
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-3 text-xs text-slate-500 mt-auto pt-4 border-t border-slate-800/50">
                  <span>{s.nodeCount} 节点</span>
                  <span className="font-mono">ID: {s.id.slice(0, 12)}</span>
                  <span>
                    上次刷新: {new Date(s.lastFetched).toLocaleString()}
                  </span>
                  <label className="flex items-center gap-2">
                    <span>自动刷新(分钟，0=手动)</span>
                    <input
                      type="number"
                      min={0}
                      value={intervals[s.id] ?? String(s.refreshInterval || 0)}
                      onChange={(e) =>
                        setIntervals((prev) => ({
                          ...prev,
                          [s.id]: e.target.value,
                        }))
                      }
                      className="w-20 px-2 py-1 bg-slate-800 border border-slate-700 rounded-lg text-slate-200 font-mono"
                    />
                    <button
                      onClick={() =>
                        handleSaveInterval(s.id, s.refreshInterval || 0)
                      }
                      className="px-2 py-1 text-[11px] text-emerald-400 hover:bg-slate-800 rounded-lg"
                    >
                      保存
                    </button>
                  </label>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
