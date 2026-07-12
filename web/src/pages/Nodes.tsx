import { useEffect, useMemo, useState } from "react";
import { Page, Server, Subscription, SpeedTestResult } from "../types";
import { useServers } from "../hooks/useServers";
import { serversApi, subApi, speedApi } from "../api/client";
import ConfirmDialog from "../components/ConfirmDialog";

interface Props {
  onNavigate: (page: Page, editId?: string, subPage?: string) => void;
}

type SortKey = "default" | "speed" | "name";

const protocols = [
  "ssh",
  "ssh-chain",
  "ss",
  "vmess",
  "vless",
  "trojan",
  "hysteria2",
  "hy2",
  "anytls",
  "http",
  "socks5",
  "ssr",
];
const protoLabel = (p: string) =>
  (
    ({
      ssh: "SSH",
      "ssh-chain": "SSH链",
      ss: "Shadowsocks",
      vmess: "VMess",
      vless: "VLESS",
      trojan: "Trojan",
      hysteria2: "Hysteria2",
      hy2: "Hysteria2",
      anytls: "AnyTLS",
      http: "HTTP",
      socks5: "SOCKS5",
      ssr: "SSR",
    }) as Record<string, string>
  )[p] ||
  p ||
  "SSH";

function speedLabel(r?: SpeedTestResult) {
  if (!r) return "未测试";
  return r.reachable ? `${r.latency}ms` : `失败 ${r.latency}ms`;
}

function speedTone(r?: SpeedTestResult) {
  return r ? (r.reachable ? "ok" : "bad") : undefined;
}

function testRank(r?: SpeedTestResult) {
  if (!r) return Number.POSITIVE_INFINITY;
  if (!r.reachable) return Number.POSITIVE_INFINITY - 1;
  return r.latency;
}

export default function Nodes({ onNavigate }: Props) {
  const { servers, loading, refetch } = useServers();
  const [subs, setSubs] = useState<Subscription[]>([]);
  const [filterProto, setFilterProto] = useState("");
  const [filterSub, setFilterSub] = useState("__all");
  const [filterName, setFilterName] = useState("");
  const [sortKey, setSortKey] = useState<SortKey>("default");
  const [testingNode, setTestingNode] = useState<string | null>(null);
  const [testingAll, setTestingAll] = useState(false);
  const [testProgress, setTestProgress] = useState<{
    done: number;
    total: number;
  }>({ done: 0, total: 0 });
  const [speedResults, setSpeedResults] = useState<
    Record<string, SpeedTestResult>
  >({});
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null);
  const [renameNode, setRenameNode] = useState<Server | null>(null);
  const [viewNode, setViewNode] = useState<Server | null>(null);
  const [newName, setNewName] = useState("");

  useEffect(() => {
    subApi
      .list()
      .then(setSubs)
      .catch(() => {});
  }, []);
  const subLabel = (id?: string) =>
    id ? subs.find((x) => x.id === id)?.name || id.slice(0, 8) : "手动添加";

  const filtered = useMemo(() => {
    const base = servers.filter((s) => {
      if (filterProto && s.protocol !== filterProto) return false;
      if (filterSub === "__manual" && s.subscriptionId) return false;
      if (
        filterSub !== "__all" &&
        filterSub !== "__manual" &&
        s.subscriptionId !== filterSub
      )
        return false;
      if (
        filterName &&
        !`${s.name} ${s.host}`.toLowerCase().includes(filterName.toLowerCase())
      )
        return false;
      return true;
    });
    if (sortKey === "default") return base;
    return [...base].sort((a, b) => {
      if (sortKey === "name")
        return a.name.localeCompare(b.name, undefined, {
          numeric: true,
          sensitivity: "base",
        });
      const da = testRank(speedResults[a.id]);
      const db = testRank(speedResults[b.id]);
      if (da === db)
        return a.name.localeCompare(b.name, undefined, {
          numeric: true,
          sensitivity: "base",
        });
      return da - db;
    });
  }, [servers, filterProto, filterSub, filterName, sortKey, speedResults]);

  const handleNodeTest = async (id: string) => {
    setTestingNode(id);
    try {
      const r = await speedApi.one(id);
      setSpeedResults((p) => ({ ...p, [id]: r }));
    } catch (err) {
      const s = servers.find((x) => x.id === id);
      setSpeedResults((p) => ({
        ...p,
        [id]: {
          id,
          name: s?.name || id,
          protocol: s?.protocol || "",
          reachable: false,
          latency: 0,
          error: err instanceof Error ? err.message : "测试失败",
        },
      }));
    } finally {
      setTestingNode(null);
    }
  };

  const handleAllTest = async () => {
    const list = filtered.length ? [...filtered] : [...servers];
    setTestingAll(true);
    setTestProgress({ done: 0, total: list.length });
    try {
      for (let i = 0; i < list.length; i++) {
        const s = list[i];
        setTestingNode(s.id);
        try {
          const r = await speedApi.one(s.id);
          setSpeedResults((p) => ({ ...p, [s.id]: r }));
        } catch (err) {
          setSpeedResults((p) => ({
            ...p,
            [s.id]: {
              id: s.id,
              name: s.name,
              protocol: s.protocol,
              reachable: false,
              latency: 0,
              error: err instanceof Error ? err.message : "测试失败",
            },
          }));
        } finally {
          setTestProgress({ done: i + 1, total: list.length });
        }
      }
    } finally {
      setTestingNode(null);
      setTestingAll(false);
    }
  };

  const handleRename = async () => {
    if (!renameNode || !newName.trim()) return;
    await serversApi.rename(renameNode.id, newName.trim());
    setRenameNode(null);
    setNewName("");
    refetch();
  };
  const handleDelete = async (id: string) => {
    await serversApi.delete(id);
    setConfirmDelete(null);
    refetch();
  };

  if (loading)
    return (
      <div className="flex items-center justify-center h-64 text-slate-500">
        加载中...
      </div>
    );

  return (
    <div className="animate-slide-up space-y-5">
      <div className="flex items-center justify-between gap-4 flex-wrap">
        <div>
          <h2 className="text-2xl font-bold text-white">节点管理</h2>
          <p className="text-slate-400 text-sm mt-1">
            {filtered.length}/{servers.length} 个节点 · 非 SSH 走
            embedded-singbox 单节点执行
          </p>
        </div>
        <div className="flex gap-2 items-center flex-wrap">
          {testingAll && (
            <span className="text-xs text-blue-300 rounded-xl border border-blue-500/20 bg-blue-500/10 px-3 py-2">
              正在测试：{testProgress.done}/{testProgress.total} ·{" "}
              {servers.find((s) => s.id === testingNode)?.name || "准备中"}
            </span>
          )}
          <button
            onClick={handleAllTest}
            disabled={testingAll || filtered.length === 0}
            className="px-4 py-2.5 bg-slate-800 text-slate-100 rounded-xl text-sm font-medium hover:bg-slate-700 disabled:opacity-50"
          >
            {testingAll ? "测试中..." : "一键测试"}
          </button>
          <button
            onClick={() => onNavigate("nodes", undefined, "server-editor")}
            className="px-4 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600"
          >
            + 添加节点
          </button>
        </div>
      </div>

      <div className="bg-slate-900/70 border border-slate-800 rounded-2xl p-4 flex items-center gap-3 flex-wrap">
        <input
          value={filterName}
          onChange={(e) => setFilterName(e.target.value)}
          placeholder="搜索名称/地址..."
          className="w-56 px-3 py-2 bg-slate-950 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500"
        />
        <select
          value={filterProto}
          onChange={(e) => setFilterProto(e.target.value)}
          className="px-3 py-2 bg-slate-950 border border-slate-700 rounded-xl text-sm text-slate-300"
        >
          <option value="">全部协议</option>
          {protocols.map((p) => (
            <option key={p} value={p}>
              {protoLabel(p)}
            </option>
          ))}
        </select>
        <select
          value={filterSub}
          onChange={(e) => setFilterSub(e.target.value)}
          className="px-3 py-2 bg-slate-950 border border-slate-700 rounded-xl text-sm text-slate-300"
        >
          <option value="__all">全部来源</option>
          <option value="__manual">手动添加</option>
          {subs.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </select>
        <select
          value={sortKey}
          onChange={(e) => setSortKey(e.target.value as SortKey)}
          className="px-3 py-2 bg-slate-950 border border-slate-700 rounded-xl text-sm text-slate-300"
        >
          <option value="default">默认排序</option>
          <option value="speed">按速度</option>
          <option value="name">按名称</option>
        </select>
        {(filterProto ||
          filterSub !== "__all" ||
          filterName ||
          sortKey !== "default") && (
          <button
            onClick={() => {
              setFilterProto("");
              setFilterSub("__all");
              setFilterName("");
              setSortKey("default");
            }}
            className="text-xs text-slate-500 hover:text-slate-300"
          >
            清除过滤
          </button>
        )}
      </div>

      {filtered.length === 0 ? (
        <div className="text-center py-16 text-slate-600">
          {servers.length === 0
            ? "暂无节点，前往「订阅」导入或手动添加"
            : "无匹配节点"}
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
          {filtered.map((s) => {
            const speed = speedResults[s.id];
            const isTesting = testingNode === s.id;
            const fromSub = !!s.subscriptionId;
            return (
              <div
                key={s.id}
                className={`relative overflow-hidden group bg-slate-900 border rounded-2xl p-4 transition shadow-lg shadow-black/10 ${isTesting ? "border-blue-400/60 node-test-active" : "border-slate-800 hover:border-emerald-500/30"}`}
              >
                {isTesting && (
                  <div className="absolute inset-x-0 top-0 h-1 bg-gradient-to-r from-blue-500 via-emerald-400 to-blue-500 node-test-bar" />
                )}
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <h3 className="font-semibold text-white truncate">
                        {s.name}
                      </h3>
                      {isTesting && (
                        <span className="text-[10px] px-1.5 py-0.5 rounded bg-blue-500/10 text-blue-300 animate-pulse">
                          测试中
                        </span>
                      )}
                      {s.stale && (
                        <span className="text-[10px] px-1.5 py-0.5 rounded bg-amber-500/10 text-amber-400">
                          stale
                        </span>
                      )}
                    </div>
                    <div className="text-xs text-slate-500 mt-1 font-mono truncate">
                      {s.host}:{s.port}
                    </div>
                  </div>
                  <span className="shrink-0 text-[11px] px-2 py-1 rounded-lg bg-emerald-500/10 text-emerald-300 border border-emerald-500/20">
                    {protoLabel(s.protocol)}
                  </span>
                </div>
                <div className="mt-4 grid grid-cols-2 gap-2 text-xs">
                  <Info label="来源" value={subLabel(s.subscriptionId)} />
                  <Info
                    label="传输"
                    value={
                      [s.network, s.security || (s.tls ? "tls" : ""), s.flow]
                        .filter(Boolean)
                        .join(" / ") || "-"
                    }
                  />
                  <Info
                    label="测试"
                    value={isTesting ? "测试中..." : speedLabel(speed)}
                    tone={isTesting ? undefined : speedTone(speed)}
                  />
                  <Info
                    label="节点"
                    value={fromSub ? "订阅节点" : "手动节点"}
                  />
                </div>
                {speed?.error && (
                  <p className="mt-3 text-[11px] text-red-300/80 line-clamp-2">
                    {speed.error}
                  </p>
                )}
                <div className="mt-4 flex flex-wrap gap-2">
                  <button
                    onClick={() => handleNodeTest(s.id)}
                    disabled={!!testingNode}
                    className="px-3 py-1.5 rounded-lg bg-slate-800 text-slate-300 text-xs hover:bg-slate-700 disabled:opacity-50"
                  >
                    {isTesting ? "测试中" : "测试"}
                  </button>
                  <button
                    onClick={() => setViewNode(s)}
                    className="px-3 py-1.5 rounded-lg bg-slate-800 text-slate-300 text-xs hover:bg-slate-700"
                  >
                    查看
                  </button>
                  {!fromSub && (
                    <>
                      <button
                        onClick={() => {
                          setRenameNode(s);
                          setNewName(s.name);
                        }}
                        className="px-3 py-1.5 rounded-lg bg-blue-500/10 text-blue-300 text-xs hover:bg-blue-500/20"
                      >
                        改名
                      </button>
                      <button
                        onClick={() =>
                          onNavigate("nodes", s.id, "server-editor")
                        }
                        className="px-3 py-1.5 rounded-lg bg-slate-800 text-slate-300 text-xs hover:bg-slate-700"
                      >
                        编辑
                      </button>
                      <button
                        onClick={() => setConfirmDelete(s.id)}
                        className="ml-auto px-3 py-1.5 rounded-lg bg-red-500/10 text-red-300 text-xs hover:bg-red-500/20"
                      >
                        删除
                      </button>
                    </>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}

      {viewNode && (
        <NodeViewModal
          node={viewNode}
          source={subLabel(viewNode.subscriptionId)}
          onClose={() => setViewNode(null)}
        />
      )}
      {renameNode && (
        <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4">
          <div className="bg-slate-900 border border-slate-700 rounded-2xl p-6 w-full max-w-md shadow-2xl">
            <h3 className="text-lg font-semibold text-white mb-1">
              修改节点名称
            </h3>
            <p className="text-xs text-slate-500 mb-4 font-mono">
              {renameNode.host}:{renameNode.port}
            </p>
            <input
              autoFocus
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && handleRename()}
              className="w-full px-4 py-3 bg-slate-950 border border-slate-700 rounded-xl text-white"
            />
            <div className="flex justify-end gap-2 mt-5">
              <button
                onClick={() => setRenameNode(null)}
                className="px-4 py-2 rounded-xl text-slate-400 hover:bg-slate-800"
              >
                取消
              </button>
              <button
                onClick={handleRename}
                className="px-4 py-2 rounded-xl bg-emerald-500 text-white"
              >
                保存
              </button>
            </div>
          </div>
        </div>
      )}
      {confirmDelete && (
        <ConfirmDialog
          title="删除节点"
          message="确定删除该节点？相关代理链可能失效。"
          confirmLabel="删除"
          danger
          onConfirm={() => {
            if (confirmDelete) void handleDelete(confirmDelete);
          }}
          onCancel={() => setConfirmDelete(null)}
        />
      )}
    </div>
  );
}

function NodeViewModal({
  node,
  source,
  onClose,
}: {
  node: Server;
  source: string;
  onClose: () => void;
}) {
  const rows = [
    ["名称", node.name],
    ["协议", protoLabel(node.protocol)],
    ["来源", source],
    ["地址", `${node.host}:${node.port}`],
    [
      "传输",
      [node.network, node.security || (node.tls ? "tls" : ""), node.flow]
        .filter(Boolean)
        .join(" / ") || "-",
    ],
    ["SNI/Host", node.hostHeader || "-"],
    ["路径/服务", node.path || node.serviceName || "-"],
    ["订阅ID", node.subscriptionId || "-"],
    ["更新时间", node.updatedAt || "-"],
  ];
  return (
    <div
      className="fixed inset-0 z-50 bg-black/60 backdrop-blur-sm flex items-center justify-center p-4"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="bg-slate-900 border border-slate-700 rounded-3xl p-6 w-full max-w-2xl shadow-2xl">
        <div className="flex items-start justify-between gap-4 mb-4">
          <div>
            <h3 className="text-lg font-semibold text-white">节点详情</h3>
            <p className="text-xs text-slate-500 mt-1">
              订阅节点默认隐藏编辑、改名、删除，仅提供查看。
            </p>
          </div>
          <button
            onClick={onClose}
            className="rounded-xl px-3 py-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
          >
            ✕
          </button>
        </div>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
          {rows.map(([label, value]) => (
            <Info key={label} label={label} value={value} />
          ))}
        </div>
      </div>
    </div>
  );
}

function Info({
  label,
  value,
  tone,
}: {
  label: string;
  value: string;
  tone?: "ok" | "bad";
}) {
  return (
    <div className="rounded-xl bg-slate-950/60 border border-slate-800 p-3 min-w-0">
      <div className="text-[10px] text-slate-500 mb-1">{label}</div>
      <div
        className={`truncate font-medium ${tone === "ok" ? "text-emerald-300" : tone === "bad" ? "text-red-300" : "text-slate-300"}`}
        title={value}
      >
        {value}
      </div>
    </div>
  );
}
