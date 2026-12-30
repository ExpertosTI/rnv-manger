"use client";

import { useState, useRef, useEffect, useCallback, useMemo } from "react";
import { ArrowUp, RotateCcw, X } from "lucide-react";
import { motion, AnimatePresence } from "framer-motion";
import { ai } from "@/lib/api";
import { avisaDatosNuevos } from "@/lib/useDatosNuevos";
import type { Message, MascotState } from "./ai/types";
import { genId } from "./ai/types";
import { parseRichBlocks, detectMascotAnimation, suggestionsForPath, stripRichBlocks } from "./ai/parse";
import { MessageBlocks } from "./ai/blocks";
import { ConeMascot } from "./ai/mascot";
import { Pensando } from "./ai/respuesta";

const HISTORY_KEY = "rnv_ai_history";
const CONTEXT_KEY = "rnv_ai_contexto";
const REPASO_KEY = "rnv_ai_repaso";
const HISTORY_LIMIT = 12;
const HISTORY_TO_API = 8;

const WELCOME: Message = {
    id: "welcome",
    role: "assistant",
    content:
        "¡Hola! ¿Qué necesita?\n\n:::quick-actions\n¿Quién me debe?\n¿Qué está caído?\nPróximos cobros\n¿Cuánto se vendió hoy?\n¿Qué está por aprobar?\n:::",
    timestamp: new Date(),
};

const BOTON_CABEZA = "grid h-9 w-9 place-items-center rounded-full text-violet-200/80 transition hover:bg-white/10 hover:text-white";

export default function AIAssistant({ isWidget = false }: { isWidget?: boolean }) {
    const [isOpen, setIsOpen] = useState(false);
    const [messages, setMessages] = useState<Message[]>([]);
    const [input, setInput] = useState("");
    const [isLoading, setIsLoading] = useState(false);
    const [mascotState, setMascotState] = useState<MascotState>("idle");
    const [isHydrated, setIsHydrated] = useState(false);
    const [historyIndex, setHistoryIndex] = useState(-1);
    const [nuevoId, setNuevoId] = useState<string | null>(null); // solo la respuesta recién llegada se anima
    const [lastError, setLastError] = useState<string | null>(null);
    const [pos, setPos] = useState({ x: 0, y: 0 });
    const [dragging, setDragging] = useState(false);

    const dragOffset = useRef({ x: 0, y: 0 });
    const dragStartPos = useRef({ x: 0, y: 0 });
    const inputRef = useRef<HTMLInputElement>(null);
    const scrollRef = useRef<HTMLDivElement>(null);
    const messagesRef = useRef(messages);
    messagesRef.current = messages;
    // Lo que el asistente recuerda: el pedido a medias y de quién se habla
    const contexto = useRef<unknown>({});

    useEffect(() => {
        if (isWidget) {
            setIsOpen(true);
        } else {
            const margin = window.innerWidth < 768 ? 100 : 80;
            setPos({ x: window.innerWidth - margin, y: window.innerHeight - margin });
        }
    }, [isWidget]);

    useEffect(() => {
        // Si la respuesta no cabe entera, se empieza a leer por arriba
        const caja = scrollRef.current;
        if (!caja) return;
        const ultimo = caja.lastElementChild as HTMLElement | null;
        const alto = ultimo && ultimo.offsetHeight > caja.clientHeight;
        caja.scrollTo({ top: alto ? ultimo.offsetTop - 12 : caja.scrollHeight, behavior: "smooth" });
    }, [messages, isLoading, isOpen]);

    useEffect(() => {
        if (!isOpen) setNuevoId(null);
        // En el teléfono no: taparía media pantalla con el teclado
        else if (window.matchMedia("(pointer: fine)").matches) setTimeout(() => inputRef.current?.focus(), 100);
    }, [isOpen]);

    useEffect(() => {
        const handleOpen = () => setIsOpen(true);
        window.addEventListener("rnv-ai-open", handleOpen);
        if (typeof window !== "undefined" && window.location.search.includes("assistant=true")) {
            setIsOpen(true);
        }
        return () => window.removeEventListener("rnv-ai-open", handleOpen);
    }, []);

    useEffect(() => {
        try {
            contexto.current = JSON.parse(localStorage.getItem(CONTEXT_KEY) || "{}");
            const saved = localStorage.getItem(HISTORY_KEY);
            if (saved) {
                const parsed = JSON.parse(saved) as Message[];
                const restored = parsed.map((m) => ({ ...m, timestamp: new Date(m.timestamp) }));
                if (restored.length > 0) setMessages(restored);
            }
        } catch {
            /* ignore corrupt history */
        }
        setIsHydrated(true);
    }, []);

    useEffect(() => {
        if (isHydrated && messages.length === 0) {
            setMessages([{ ...WELCOME, content: `¡Hola! ¿Qué necesita?\n\n:::quick-actions\n${suggestionsForPath(window.location.pathname).join("\n")}\nCambia la cuota de un cliente\n:::`, id: genId(), timestamp: new Date() }]);
        }
    }, [isHydrated, messages.length]);

    useEffect(() => {
        if (isHydrated && messages.length > 0) {
            localStorage.setItem(HISTORY_KEY, JSON.stringify(messages.slice(-HISTORY_LIMIT)));
        }
    }, [messages, isHydrated]);

    const wipeMemory = useCallback(() => {
        localStorage.removeItem(HISTORY_KEY);
        localStorage.removeItem(CONTEXT_KEY);
        contexto.current = {};
        setMessages([{
            id: genId(),
            role: "assistant",
            content: "Empezamos de nuevo. ¿En qué le ayudo?",
            timestamp: new Date(),
        }]);
    }, []);

    // Dragging nativo para ventana flotante de macOS Tauri
    const handleWidgetDrag = useCallback(async (e: React.MouseEvent | React.PointerEvent) => {
        if (!isWidget) return;
        if (e.button === 0 && !(e.target as HTMLElement).closest("button") && !(e.target as HTMLElement).closest("input")) {
            try {
                const { invoke } = await import("@tauri-apps/api/core");
                await invoke("start_drag");
            } catch {
                try {
                    const { getCurrentWindow } = await import("@tauri-apps/api/window");
                    await getCurrentWindow().startDragging();
                } catch {
                    /* ignore */
                }
            }
        }
    }, [isWidget]);

    const handleCloseWidget = useCallback(async () => {
        try {
            const { invoke } = await import("@tauri-apps/api/core");
            await invoke("hide_window");
        } catch {
            try {
                const { getCurrentWindow } = await import("@tauri-apps/api/window");
                await getCurrentWindow().hide();
            } catch {
                setIsOpen(false);
            }
        }
    }, []);

    // Tecla Esc para ocultar ventana widget
    useEffect(() => {
        if (!isWidget) return;
        const onKey = (e: KeyboardEvent) => {
            if (e.key === "Escape") {
                handleCloseWidget();
            }
        };
        window.addEventListener("keydown", onKey);
        return () => window.removeEventListener("keydown", onKey);
    }, [isWidget, handleCloseWidget]);

    // Dragging en navegador dentro de la página
    const handlePointerDown = useCallback((e: React.PointerEvent) => {
        if (isWidget) return;
        e.preventDefault();
        e.stopPropagation();
        setDragging(true);
        dragStartPos.current = { x: e.clientX, y: e.clientY };
        dragOffset.current = { x: e.clientX - pos.x, y: e.clientY - pos.y };
        (e.target as HTMLElement).setPointerCapture(e.pointerId);
    }, [pos, isWidget]);

    const handlePointerMove = useCallback((e: React.PointerEvent) => {
        if (!dragging) return;
        e.preventDefault();
        setPos({
            x: Math.max(0, Math.min(window.innerWidth - 64, e.clientX - dragOffset.current.x)),
            y: Math.max(0, Math.min(window.innerHeight - 64, e.clientY - dragOffset.current.y)),
        });
    }, [dragging]);

    const handlePointerUp = useCallback((e: React.PointerEvent) => {
        setDragging(false);
        try {
            (e.target as HTMLElement).releasePointerCapture(e.pointerId);
        } catch { /* already released */ }
    }, []);

    const handleClick = useCallback((e: React.MouseEvent) => {
        if (isWidget) {
            setIsOpen((prev) => !prev);
            return;
        }
        const dx = e.clientX - dragStartPos.current.x;
        const dy = e.clientY - dragStartPos.current.y;
        if (Math.sqrt(dx * dx + dy * dy) < 10) setIsOpen((prev) => !prev);
    }, [isWidget]);

    const sendMessage = useCallback(async (overrideMessage?: string) => {
        const text = overrideMessage || input.trim();
        if (!text || isLoading) return;

        const userMessage: Message = { id: genId(), role: "user", content: text.startsWith("Sí, confirmo:") ? "Sí, confirmo" : text, timestamp: new Date() };
        setMessages((prev) => [...prev, userMessage]);
        if (!overrideMessage) setInput("");
        setIsLoading(true);
        setMascotState("thinking");
        if (!isOpen) setIsOpen(true);

        try {
            const history = messagesRef.current
                .filter((m, idx) => !(idx === 0 && m.role === "assistant" && !m.executedFunctions))
                .slice(-HISTORY_TO_API)
                .map((m) => ({
                    role: m.role,
                    content: stripRichBlocks(m.content).slice(0, 500),
                }))
                .filter((m) => m.content.length > 0);

            const data = await ai.chat(text, history, window.location.pathname, contexto.current);
            contexto.current = data.contexto ?? {};
            localStorage.setItem(CONTEXT_KEY, JSON.stringify(contexto.current));
            if (data.cambio) avisaDatosNuevos();

            const anim = detectMascotAnimation(data.response);
            setMascotState(anim || "success");

            const id = genId();
            setNuevoId(id);
            setMessages((prev) => [...prev, {
                id,
                role: "assistant",
                content: data.response,
                timestamp: new Date(),
                executedFunctions: data.executedFunctions,
            }]);
        } catch (error: unknown) {
            setMascotState("error");
            setLastError(text);
            const msg = error instanceof Error ? error.message : "Error desconocido";
            let errorMsg = `❌ ${msg.replace(/\.$/, "")}. Pruebe otra vez.`;
            if (msg.includes("429") || msg.includes("Quota")) {
                errorMsg = "⚠️ El asistente está ocupado. Espere un momento y pruebe otra vez.";
            }
            if (msg.includes("403") || msg.includes("ermisos")) {
                errorMsg = "⚠️ Su sesión no tiene permiso para usar el asistente.";
            }
            errorMsg += "\n\n:::quick-actions\nReintentar\n:::";
            setMessages((prev) => [...prev, { id: genId(), role: "assistant", content: errorMsg, timestamp: new Date() }]);
        } finally {
            setIsLoading(false);
            setTimeout(() => setMascotState("idle"), 2500);
        }
    }, [input, isLoading, isOpen]);

    // La primera vez que entra en el día, saluda con lo que hay por cobrar. No envía ni cambia nada.
    useEffect(() => {
        if (!isHydrated) return;
        const hoy = new Date().toLocaleDateString("en-CA", { timeZone: "America/Santo_Domingo" });
        if (localStorage.getItem(REPASO_KEY) === hoy) return;
        const t = setTimeout(async () => {
            if (localStorage.getItem(REPASO_KEY) === hoy) return;
            try {
                const data = await ai.chat("Repaso de hoy", [], window.location.pathname, contexto.current);
                localStorage.setItem(REPASO_KEY, hoy);
                contexto.current = data.contexto ?? {};
                localStorage.setItem(CONTEXT_KEY, JSON.stringify(contexto.current));
                const id = genId();
                setNuevoId(id);
                setMessages((prev) => [...(prev.length === 1 ? [] : prev), { id, role: "assistant", content: data.response, timestamp: new Date() }]);
                if (data.response.includes("Vamos uno por uno")) setIsOpen(true);
            } catch {
                /* sin sesión o sin permiso: no hay saludo */
            }
        }, 1500);
        return () => clearTimeout(t);
    }, [isHydrated]);

    const userMessages = useMemo(
        () => messages.filter((m) => m.role === "user").map((m) => m.content),
        [messages]
    );

    const handleKeyDown = (e: React.KeyboardEvent) => {
        if (e.key === "Enter" && !e.shiftKey) {
            e.preventDefault();
            sendMessage();
        }
        if (e.key === "ArrowUp" && userMessages.length > 0) {
            e.preventDefault();
            const newIdx = Math.min(historyIndex + 1, userMessages.length - 1);
            setHistoryIndex(newIdx);
            setInput(userMessages[userMessages.length - 1 - newIdx]);
        }
        if (e.key === "ArrowDown") {
            e.preventDefault();
            const newIdx = Math.max(historyIndex - 1, -1);
            setHistoryIndex(newIdx);
            setInput(newIdx >= 0 ? userMessages[userMessages.length - 1 - newIdx] : "");
        }
    };

    const handleAction = useCallback((cmd: string) => {
        if (cmd === "Reintentar" && lastError) {
            sendMessage(lastError);
            setLastError(null);
        } else {
            sendMessage(cmd);
        }
    }, [sendMessage, lastError]);

    const renderMessage = (msg: Message, i: number, todos: Message[]) => {
        if (msg.role === "user") {
            return (
                <motion.div
                    key={msg.id}
                    initial={{ opacity: 0, y: 14, scale: 0.96 }}
                    animate={{ opacity: 1, y: 0, scale: 1 }}
                    transition={{ duration: 0.24, ease: [0.2, 0.7, 0.2, 1] }}
                    className="flex origin-bottom-right justify-end"
                >
                    <div className="max-w-[85%] break-words rounded-2xl rounded-br-md bg-violet-600 px-3.5 py-2 text-sm leading-relaxed text-white">
                        {msg.content}
                    </div>
                </motion.div>
            );
        }
        return (
            <div key={msg.id} className={msg.id === nuevoId ? "ia-nace" : undefined}>
                <MessageBlocks
                    activo={i === todos.length - 1 && !isLoading}
                    blocks={parseRichBlocks(msg.content)}
                    executedFunctions={msg.executedFunctions}
                    onAction={handleAction}
                />
            </div>
        );
    };

    const bubbleStyle = useMemo(() => {
        if (typeof window === "undefined") {
            return { position: "fixed" as const, display: "none" };
        }
        if (isWidget) {
            return {
                position: "fixed" as const,
                bottom: 84,
                right: 20,
                zIndex: 59,
                display: "flex",
                flexDirection: "column" as const,
                alignItems: "flex-end" as const,
            };
        }
        const isNearBottom = pos.y > window.innerHeight * 0.5;
        const isNearRight = pos.x > window.innerWidth * 0.5;
        const esTelefono = window.innerWidth < 640;
        return {
            position: "fixed" as const,
            ...(isNearBottom
                ? { bottom: window.innerHeight - pos.y + 10 }
                : { top: pos.y + 68 }),
            ...(esTelefono
                ? { right: 12, maxWidth: "calc(100vw - 24px)" }
                : isNearRight
                ? { right: window.innerWidth - pos.x - 32 }
                : { left: pos.x - 10 }),
            zIndex: 59,
            display: "flex",
            flexDirection: "column" as const,
            alignItems: esTelefono || isNearRight ? ("flex-end" as const) : ("flex-start" as const),
        };
    }, [pos, isWidget]);

    const mascotStyle = useMemo(() => {
        if (isWidget) {
            return {
                position: "fixed" as const,
                right: 20,
                bottom: 20,
                zIndex: 61,
                touchAction: "none",
                userSelect: "none",
                cursor: "grab",
            };
        }
        return {
            position: "fixed" as const,
            visibility: pos.x || pos.y ? ("visible" as const) : ("hidden" as const), // hasta saber su sitio
            left: pos.x,
            top: pos.y,
            zIndex: 61,
            touchAction: "none",
            userSelect: "none",
            cursor: dragging ? "grabbing" : "grab",
        };
    }, [pos, dragging, isWidget]);

    return (
        <>
            <div
                data-tauri-drag-region
                onMouseDown={isWidget ? handleWidgetDrag : undefined}
                onPointerDown={!isWidget ? handlePointerDown : undefined}
                onPointerMove={!isWidget ? handlePointerMove : undefined}
                onPointerUp={!isWidget ? handlePointerUp : undefined}
                onPointerCancel={!isWidget ? handlePointerUp : undefined}
                onLostPointerCapture={!isWidget ? handlePointerUp : undefined}
                onClick={handleClick}
                style={mascotStyle as React.CSSProperties}
                className={`p-1.5 rounded-full
                           bg-gradient-to-br from-[#20153d] via-[#331c63] to-[#130b29]
                           border-2 border-violet-400/50
                           shadow-[0_6px_25px_rgba(139,92,246,0.4)]
                           transition-[transform,border-color,box-shadow] duration-200 hover:border-violet-300 hover:shadow-[0_8px_32px_rgba(139,92,246,0.65)]
                           ${dragging ? "scale-110 ring-2 ring-violet-400" : "hover:scale-105 active:scale-95"}`}
                title={isWidget ? "Arrastra para mover por tu pantalla • Toca para abrir/cerrar" : "Arrastra para mover • Toca para abrir"}
            >
                <ConeMascot state={mascotState} size={50} />
            </div>

            <AnimatePresence>
                {isOpen && (
                    <motion.div
                        initial={{ opacity: 0, scale: 0.94, y: 16 }}
                        animate={{ opacity: 1, scale: 1, y: 0 }}
                        exit={{ opacity: 0, scale: 0.96, y: 10, transition: { duration: 0.14 } }}
                        transition={{ duration: 0.26, ease: [0.2, 0.7, 0.2, 1] }}
                        style={{ ...bubbleStyle, transformOrigin: "bottom right" }}
                    >
                        <section
                            aria-label="Asistente de RNV"
                            className={`flex w-[min(calc(100vw-24px),400px)] flex-col overflow-hidden rounded-3xl bg-[#15121f] shadow-[0_24px_60px_-12px_rgba(24,12,60,0.55)] ring-1 ring-white/10
                                        ${isWidget ? "max-h-[calc(100vh-110px)]" : "max-h-[min(70vh,620px)]"}`}
                        >
                            <header
                                {...(isWidget ? { "data-tauri-drag-region": true, onMouseDown: handleWidgetDrag } : {})}
                                className={`flex items-center gap-1 py-2 pl-4 pr-2 ${isWidget ? "cursor-grab select-none active:cursor-grabbing" : ""}`}
                            >
                                <h2 className="mr-auto text-sm font-semibold text-white">Asistente</h2>
                                <button type="button" onClick={wipeMemory} title="Empezar de nuevo" aria-label="Empezar de nuevo" className={BOTON_CABEZA}>
                                    <RotateCcw className="h-4 w-4" />
                                </button>
                                <button type="button" onClick={isWidget ? handleCloseWidget : () => setIsOpen(false)} title="Cerrar" aria-label="Cerrar" className={BOTON_CABEZA}>
                                    <X className="h-4 w-4" />
                                </button>
                            </header>

                            <div ref={scrollRef} role="log" className="relative min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain px-4 pb-4 pt-1 [color-scheme:dark] [scrollbar-color:#4b4170_transparent] [scrollbar-width:thin]">
                                {messages.slice(-HISTORY_LIMIT).map(renderMessage)}
                                {isLoading && <div className="ia-nace"><Pensando /></div>}
                            </div>

                            <div className="p-2.5 pt-0">
                                <div className="flex items-center gap-1.5 rounded-2xl bg-white/[0.07] p-1.5 ring-1 ring-transparent transition focus-within:bg-white/[0.1] focus-within:ring-violet-400/60">
                                    <input
                                        ref={inputRef}
                                        type="text"
                                        value={input}
                                        onChange={(e) => setInput(e.target.value)}
                                        onKeyDown={handleKeyDown}
                                        aria-label="Escríbale al asistente"
                                        placeholder="Pregunte o pida un cambio"
                                        className="min-w-0 flex-1 bg-transparent px-2.5 py-2 text-base text-white placeholder:text-violet-200/60 focus:outline-none sm:text-sm"
                                    />
                                    <button
                                        onClick={() => sendMessage()}
                                        disabled={!input.trim() || isLoading}
                                        aria-label="Enviar"
                                        className="grid h-10 w-10 shrink-0 place-items-center rounded-xl bg-violet-500 text-white transition hover:bg-violet-400 active:scale-95 disabled:bg-white/10 disabled:text-violet-200/50"
                                    >
                                        <ArrowUp className="h-5 w-5" />
                                    </button>
                                </div>
                            </div>
                        </section>
                    </motion.div>
                )}
            </AnimatePresence>
        </>
    );
}
