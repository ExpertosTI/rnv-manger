"use client";

import { useEffect, useState } from "react";
import {
    CheckCircle2, Users, DollarSign, Server, FileText,
    Search, Trash2, Plus, CreditCard, BarChart3, ArrowRight,
    Check, Zap, RefreshCw, Eye, Download,
    Settings, Calendar, Mail, Shield, Database, Loader2, AppWindow,
} from "lucide-react";
import { motion } from "framer-motion";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { useRouter } from "next/navigation";
import { LineChart, Line, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid } from "recharts";
import type { RichBlock } from "./types";
import { Respuesta } from "./respuesta";

const ICON_MAP: Record<string, React.ElementType> = {
    crear: Plus, create: Plus, agregar: Plus, add: Plus,
    pago: DollarSign, payment: DollarSign, registrar: CreditCard,
    buscar: Search, search: Search, consultar: Search,
    cliente: Users, client: Users, listar: Users, list: Users,
    eliminar: Trash2, delete: Trash2, borrar: Trash2,
    factura: FileText, invoice: FileText,
    servidor: Server, vps: Server, server: Server,
    resumen: BarChart3, summary: BarChart3, reporte: BarChart3,
    asignar: ArrowRight, assign: ArrowRight,
    confirmar: Check, confirm: Check,
    ver: Eye, view: Eye,
    descargar: Download, download: Download,
    configurar: Settings, settings: Settings, config: Settings,
    calendario: Calendar, calendar: Calendar,
    correo: Mail, email: Mail, mail: Mail,
    seguridad: Shield, security: Shield,
    "base de datos": Database, database: Database, db: Database,
    refrescar: RefreshCw, refresh: RefreshCw, actualizar: RefreshCw,
    default: Zap,
};

function getActionIcon(text: string): React.ElementType {
    const lower = text.toLowerCase();
    for (const [key, icon] of Object.entries(ICON_MAP)) {
        if (key !== "default" && lower.includes(key)) return icon;
    }
    return ICON_MAP.default;
}

function NavigateBlock({ path }: { path: string }) {
    const router = useRouter();
    useEffect(() => {
        const cleanPath = path.replace(/:::[\s\S]*?:::/g, "").trim();
        if (cleanPath.startsWith("/")) router.push(cleanPath);
    }, [path, router]);

    return (
        <motion.div initial={{ opacity: 0 }} animate={{ opacity: 1 }} className="my-2 p-3 bg-violet-600/20 border border-violet-500/30 rounded-xl text-center">
            <Loader2 className="w-5 h-5 animate-spin mx-auto text-violet-400 mb-2" />
            <p className="text-sm font-medium text-violet-200">Navegando a {path}...</p>
        </motion.div>
    );
}

function MetricsChartBlock({ content }: { content: string }) {
    const lines = content.trim().split("\n");
    if (lines.length < 2) return null;
    const headers = lines[0].split(",").map((s) => s.trim());
    const data = lines.slice(1).map((line) => {
        const parts = line.split(",").map((p) => p.trim());
        const row: Record<string, string | number> = {};
        headers.forEach((h, i) => {
            const val = parts[i];
            row[h] = isNaN(Number(val)) ? val : Number(val);
        });
        return row;
    });

    const xKey = headers[0];
    const series = headers.slice(1);
    const colors = ["#8b5cf6", "#06b6d4", "#f59e0b", "#ec4899", "#10b981"];

    return (
        <div className="my-3 h-52 w-full bg-black/40 rounded-xl px-2 py-4 border border-violet-500/20">
            <ResponsiveContainer width="100%" height="100%">
                <LineChart data={data}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#ffffff10" vertical={false} />
                    <XAxis dataKey={xKey} stroke="#a78bfa" fontSize={10} tickLine={false} axisLine={false} />
                    <YAxis stroke="#a78bfa" fontSize={10} tickLine={false} axisLine={false} width={36} />
                    <Tooltip
                        contentStyle={{ backgroundColor: "rgba(0,0,0,0.85)", border: "1px solid rgba(139,92,246,0.4)", borderRadius: "12px" }}
                        itemStyle={{ fontSize: "12px" }}
                        labelStyle={{ color: "#e2e8f0", fontWeight: "bold", marginBottom: "4px" }}
                    />
                    {series.map((s, i) => (
                        <Line key={s} type="monotone" dataKey={s} stroke={colors[i % colors.length]} strokeWidth={3}
                            dot={{ r: 4, fill: colors[i % colors.length], stroke: "#000", strokeWidth: 2 }}
                            activeDot={{ r: 6 }} />
                    ))}
                </LineChart>
            </ResponsiveContainer>
        </div>
    );
}

function ActionButtonsBlock({ items, onAction }: { items: string[]; onAction: (cmd: string) => void }) {
    return (
        <div className="flex flex-wrap gap-2 my-2.5">
            {items.map((item, i) => {
                const Icon = getActionIcon(item);
                return (
                    <motion.button
                        key={i}
                        whileHover={{ scale: 1.03, y: -1 }}
                        whileTap={{ scale: 0.96 }}
                        initial={{ opacity: 0, scale: 0.85 }}
                        animate={{ opacity: 1, scale: 1 }}
                        transition={{ delay: i * 0.05 }}
                        onClick={() => onAction(item)}
                        className="inline-flex items-center gap-2 px-3.5 py-2.5 rounded-xl text-xs font-semibold
                                   bg-gradient-to-r from-violet-600/35 via-fuchsia-600/25 to-violet-600/35
                                   hover:from-violet-500/50 hover:via-fuchsia-500/40 hover:to-violet-500/50
                                   text-white border border-violet-400/40 hover:border-violet-300
                                   shadow-[0_2px_14px_rgba(139,92,246,0.25)] hover:shadow-[0_4px_20px_rgba(139,92,246,0.5)]
                                   transition-all cursor-pointer text-left group"
                    >
                        <div className="w-5 h-5 rounded-lg bg-violet-500/30 flex items-center justify-center shrink-0 group-hover:scale-110 transition-transform">
                            <Icon className="w-3.5 h-3.5 text-violet-200" />
                        </div>
                        <span className="font-medium tracking-tight">{item}</span>
                        <ArrowRight className="w-3 h-3 text-violet-300/70 ml-auto opacity-0 group-hover:opacity-100 group-hover:translate-x-0.5 transition-all" />
                    </motion.button>
                );
            })}
        </div>
    );
}

const sinCodigo = (t: string) => t.replace(/\s*\(código \d{8}\)\s*$/, "");

function ConfirmBlock({ content, onConfirm, onCancel }: {
    content: string;
    onConfirm: () => void;
    onCancel: () => void;
}) {
    const [elegido, setElegido] = useState(false);
    const elige = (f: () => void) => () => {
        if (elegido) return;
        setElegido(true);
        f();
    };
    return (
        <div className="ia-fila mt-3 rounded-2xl bg-violet-400/10 p-3.5" style={{ "--i": 12 } as React.CSSProperties}>
            <p className="mb-3 break-words text-sm font-semibold leading-snug text-white">{sinCodigo(content)}</p>
            <div className="flex gap-2">
                <button
                    onClick={elige(onConfirm)}
                    disabled={elegido}
                    className="inline-flex min-h-11 flex-1 items-center justify-center gap-2 rounded-xl bg-violet-500 px-4 text-sm font-semibold text-white
                               transition hover:bg-violet-400 active:scale-[0.97] disabled:opacity-60
                               focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-violet-300"
                >
                    <Check className="h-4 w-4" /> Confirmar
                </button>
                <button
                    onClick={elige(onCancel)}
                    disabled={elegido}
                    className="inline-flex min-h-11 items-center justify-center rounded-xl bg-white/[0.07] px-4 text-sm font-medium text-violet-100
                               transition hover:bg-white/[0.13] active:scale-[0.97] disabled:opacity-60
                               focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-violet-300"
                >
                    Cancelar
                </button>
            </div>
        </div>
    );
}

function SummaryCardBlock({ items }: { items: string[] }) {
    return (
        <div className="grid grid-cols-2 gap-2 my-2">
            {items.map((item, i) => {
                const [label, ...rest] = item.split(":");
                const value = rest.join(":").trim();
                const Icon = getActionIcon(label);
                return (
                    <motion.div
                        key={i}
                        initial={{ opacity: 0, y: 6 }}
                        animate={{ opacity: 1, y: 0 }}
                        transition={{ delay: i * 0.06 }}
                        className="p-3 rounded-xl bg-white/5 border border-cyan-500/20"
                    >
                        <div className="flex items-center gap-2 mb-1">
                            <Icon className="w-3.5 h-3.5 text-cyan-400" />
                            <span className="text-[10px] uppercase tracking-wider text-cyan-300/70 font-semibold">{label}</span>
                        </div>
                        <span className="text-sm font-bold text-cyan-50">{value || label}</span>
                    </motion.div>
                );
            })}
        </div>
    );
}

function QuickActionsBlock({ items, onAction }: { items: string[]; onAction: (cmd: string) => void }) {
    return (
        <div className="mt-3 flex flex-wrap gap-2">
            {items.map((item, i) => (
                <button
                    key={i}
                    onClick={() => onAction(item)}
                    style={{ "--i": 10 + i * 2 } as React.CSSProperties}
                    className="ia-fila min-h-9 rounded-full bg-white/[0.07] px-3.5 py-1.5 text-left text-[13px] font-medium text-violet-100
                               transition-colors hover:bg-violet-500/50 active:bg-violet-500/70
                               focus-visible:outline focus-visible:outline-2 focus-visible:outline-violet-300"
                >
                    {item}
                </button>
            ))}
        </div>
    );
}

function MarkdownBlock({ content, onAction }: { content: string; onAction: (cmd: string) => void }) {
    return (
        <div className="prose prose-invert max-w-none prose-sm prose-p:leading-relaxed
            prose-pre:bg-black/60 prose-pre:text-cyan-100 prose-a:text-cyan-300
            prose-a:font-semibold hover:prose-a:no-underline
            prose-th:text-cyan-200 prose-th:bg-white/5 prose-td:border-cyan-500/10
            prose-table:border prose-table:border-cyan-500/20 prose-table:rounded-xl
            prose-th:px-3 prose-th:py-2 prose-td:px-3 prose-td:py-2 prose-th:text-left text-violet-50">
            <ReactMarkdown
                remarkPlugins={[remarkGfm]}
                urlTransform={(value: string) => value}
                components={{
                    a: ({ ...props }) => {
                        const href = props.href || "";
                        if (href.startsWith("action:assign-service:")) {
                            const parts = href.split(":");
                            const serviceId = parts[2];
                            const clientName = decodeURIComponent(parts[3] || "");
                            const amount = parts[4] || "0";
                            return (
                                <button
                                    onClick={(e) => {
                                        e.preventDefault();
                                        onAction(`Asigna el servicio con ID "${serviceId}" a "${clientName}" por el monto de ${amount}`);
                                    }}
                                    className="inline-flex items-center gap-2 bg-violet-500/15 hover:bg-violet-500/25
                                               text-violet-200 font-semibold py-2 px-4 rounded-xl text-xs
                                               border border-violet-400/40 transition-all my-1"
                                >
                                    <ArrowRight className="w-3 h-3" />
                                    {props.children}
                                </button>
                            );
                        }
                        return <a {...props} target="_blank" rel="noopener noreferrer" />;
                    },
                    table: ({ children }) => (
                        <div className="overflow-x-auto my-2 rounded-xl border border-cyan-500/20">
                            <table className="w-full text-sm">{children}</table>
                        </div>
                    ),
                }}
            >
                {content}
            </ReactMarkdown>
        </div>
    );
}

function OpenAppBlock({ content }: { content: string }) {
    const [status, setStatus] = useState<string>("Abriendo en macOS...");
    const [isDone, setIsDone] = useState(false);

    useEffect(() => {
        const appName = content.trim();
        (async () => {
            try {
                const { invoke } = await import("@tauri-apps/api/core");
                const res = await invoke<string>("open_app", { name: appName });
                setStatus(res || `Abierto: ${appName}`);
                setIsDone(true);
            } catch {
                if (appName.toLowerCase().includes("pizarra") || appName.toLowerCase().includes("whiteboard")) {
                    window.open("https://rnv.renace.tech/whiteboard-app/index.html", "_blank");
                    setStatus("🎨 Pizarra de arquitectura abierta");
                    setIsDone(true);
                } else {
                    setStatus(`⚠️ "${appName}" requiere la App nativa de Mac para ejecutarse`);
                }
            }
        })();
    }, [content]);

    return (
        <motion.div
            initial={{ opacity: 0, scale: 0.95 }}
            animate={{ opacity: 1, scale: 1 }}
            className="my-2 p-3 rounded-2xl bg-gradient-to-r from-violet-600/20 to-fuchsia-600/20 border border-violet-500/30 flex items-center gap-2.5 shadow-sm"
        >
            <div className="w-8 h-8 rounded-xl bg-violet-500/20 flex items-center justify-center text-violet-300 shrink-0">
                <AppWindow className="w-4 h-4" />
            </div>
            <div className="flex-1 min-w-0">
                <p className="text-xs font-bold text-violet-200">{content.trim()}</p>
                <p className="text-[11px] text-violet-300/80">{status}</p>
            </div>
            {isDone && <CheckCircle2 className="w-4 h-4 text-emerald-400 shrink-0" />}
        </motion.div>
    );
}

export function MessageBlocks({
    blocks,
    executedFunctions,
    onAction,
    activo = true,
}: {
    /** Los botones solo valen en el último mensaje: los de antes ya pasaron. */
    activo?: boolean;
    blocks: RichBlock[];
    executedFunctions?: { name: string; result?: { success?: boolean } }[];
    onAction: (cmd: string) => void;
}) {
    return (
        <>
            {blocks.map((block, bi) => {
                if (!activo && ["action-buttons", "quick-actions"].includes(block.type)) return null;
                if (!activo && block.type === "confirm")
                    return <p key={bi} className="mt-2 text-sm text-violet-200/70">{sinCodigo(block.content)}</p>;
                if (!activo && ["navigate", "open-app"].includes(block.type)) return null;
                switch (block.type) {
                    case "action-buttons":
                        return <ActionButtonsBlock key={bi} items={block.items || []} onAction={onAction} />;
                    case "confirm":
                        return (
                            <ConfirmBlock
                                key={bi}
                                content={block.content}
                                onConfirm={() => onAction(`Sí, confirmo: ${block.content}`)}
                                onCancel={() => onAction("Cancelar")}
                            />
                        );
                    case "summary-card":
                        return <SummaryCardBlock key={bi} items={block.items || []} />;
                    case "quick-actions":
                        return <QuickActionsBlock key={bi} items={block.items || []} onAction={onAction} />;
                    case "navigate":
                        return <NavigateBlock key={bi} path={block.content} />;
                    case "metrics-chart":
                        return <MetricsChartBlock key={bi} content={block.content} />;
                    case "open-app":
                        return <OpenAppBlock key={bi} content={block.content} />;
                    default:
                        // Tablas, enlaces y títulos van con markdown; lo demás, con el dibujo propio
                        if (!/^\s*(\||#|- |\d+\. |```)|\]\(/m.test(block.content)) return <Respuesta key={bi} texto={block.content} />;
                        return <MarkdownBlock key={bi} content={block.content} onAction={onAction} />;
                }
            })}

            {executedFunctions && executedFunctions.some((fn) => fn?.result?.success !== false && !fn.name.startsWith("local_")) && (
                <div className="mt-2 flex flex-wrap gap-1">
                    {executedFunctions
                        .filter((fn) => fn?.result?.success !== false && !fn.name.startsWith("local_"))
                        .map((fn, i) => (
                            <span
                                key={i}
                                className="inline-flex items-center gap-1 text-[10px] bg-green-500/15 text-green-300
                                           px-2 py-0.5 rounded-full border border-green-400/25"
                            >
                                <CheckCircle2 className="w-2.5 h-2.5" /> {fn.name}
                            </span>
                        ))}
                </div>
            )}
        </>
    );
}
