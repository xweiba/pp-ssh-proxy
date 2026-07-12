import { useEffect, useMemo, useRef, useState } from "react";
import { logsApi } from "../api/client";
import { LogFileInfo } from "../types";

function fmtSize(bytes?: number) {
  const b = bytes || 0;
  return b < 1024
    ? `${b} B`
    : b < 1024 * 1024
      ? `${(b / 1024).toFixed(1)} KB`
      : `${(b / 1024 / 1024).toFixed(1)} MB`;
}

export default function Logs() {
  const [files, setFiles] = useState<LogFileInfo[]>([]);
  const [selected, setSelected] = useState("proxy.log");
  const [lines, setLines] = useState<string[]>([]);
  const [paused, setPaused] = useState(false);
  const [tail, setTail] = useState(400);
  const logRequestSeq = useRef(0);

  const selectedInfo = useMemo(
    () => files.find((f) => f.name === selected),
    [files, selected],
  );

  const loadFiles = () =>
    logsApi
      .list()
      .then((f) => {
        setFiles(f);
        if (f.length && !f.find((x) => x.name === selected)) {
          logRequestSeq.current++;
          setLines([]);
          setSelected(f[0].name);
        }
      })
      .catch(() => {});
  const loadLog = () => {
    const requestId = ++logRequestSeq.current;
    return logsApi
      .get(selected, tail)
      .then((d) => {
        if (requestId === logRequestSeq.current) setLines(d.lines || []);
      })
      .catch(() => {});
  };
  const changeSelected = (name: string) => {
    logRequestSeq.current++;
    setLines([]);
    setSelected(name);
  };

  useEffect(() => {
    loadFiles();
  }, []);
  useEffect(() => {
    setLines([]);
    loadLog();
  }, [selected, tail]);
  useEffect(() => {
    if (paused) return;
    const id = window.setInterval(() => {
      loadFiles();
      loadLog();
    }, 1200);
    return () => window.clearInterval(id);
  }, [paused, selected, tail]);

  return (
    <div className="animate-slide-up space-y-5">
      <div className="flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
        <div>
          <h2 className="text-2xl font-bold text-white">实时日志</h2>
          <p className="text-sm text-slate-400 mt-1">
            读取 ~/.pp-proxy/logs，文件选择、行数和暂停控制集中在一行。
          </p>
        </div>
        <div className="flex flex-wrap items-end gap-3 rounded-2xl border border-slate-800 bg-slate-900/80 p-3">
          <label className="min-w-[180px]">
            <span className="block text-[11px] text-slate-500 mb-1">
              日志文件
            </span>
            <select
              value={selected}
              onChange={(e) => changeSelected(e.target.value)}
              className="w-full bg-slate-800 border border-slate-700 rounded-xl px-3 py-2 text-sm text-white"
            >
              {files.map((f) => (
                <option key={f.name} value={f.name}>
                  {f.name}
                </option>
              ))}
              {files.length === 0 && (
                <option value={selected}>{selected}</option>
              )}
            </select>
          </label>
          <label>
            <span className="block text-[11px] text-slate-500 mb-1">
              显示行数
            </span>
            <select
              value={tail}
              onChange={(e) => setTail(Number(e.target.value))}
              className="bg-slate-800 border border-slate-700 rounded-xl px-3 py-2 text-sm text-white"
            >
              <option value={100}>100</option>
              <option value={200}>200</option>
              <option value={400}>400</option>
              <option value={1000}>1000</option>
              <option value={3000}>3000</option>
            </select>
          </label>
          <button
            onClick={() => setPaused((p) => !p)}
            className={`px-4 py-2 rounded-xl text-sm font-medium border ${paused ? "bg-emerald-500/10 text-emerald-300 border-emerald-500/30" : "bg-amber-500/10 text-amber-300 border-amber-500/30"}`}
          >
            {paused ? "开始实时" : "暂停"}
          </button>
          <div className="text-[11px] text-slate-500 min-w-[170px]">
            <div>大小：{fmtSize(selectedInfo?.size)}</div>
            <div className="truncate">
              更新：{selectedInfo?.updatedAt || "—"}
            </div>
          </div>
        </div>
      </div>

      <div className="bg-[#05070d] border border-slate-800 rounded-2xl overflow-hidden shadow-2xl">
        <div className="px-4 py-3 border-b border-slate-800 flex items-center justify-between">
          <span className="font-mono text-xs text-slate-300">{selected}</span>
          <span
            className={`text-[11px] ${paused ? "text-amber-400" : "text-emerald-400"}`}
          >
            {paused ? "paused" : "live"}
          </span>
        </div>
        <pre className="h-[72vh] overflow-auto p-4 text-[11px] leading-5 text-slate-300 font-mono whitespace-pre-wrap">
          {lines.length ? lines.join("\n") : "暂无日志"}
        </pre>
      </div>
    </div>
  );
}
