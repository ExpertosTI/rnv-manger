"use client";

import { Fragment, useEffect, useState, type CSSProperties, type ReactNode } from "react";
import { AlertTriangle, ArrowRight, XCircle } from "lucide-react";

const retraso = (i: number) => ({ "--i": Math.min(i, 40) }) as CSSProperties;

/** Texto con *negritas* que se va formando palabra por palabra (la animación vive en globals.css). */
function Palabras({ texto, desde = 0 }: { texto: string; desde?: number }) {
    let n = desde;
    return (
        <>
            {texto.split(/(\*\*?[^*\n]+\*\*?)/).map((parte, i) => {
                const fuerte = /^\*.+\*$/.test(parte);
                const palabras = (fuerte ? parte.replace(/^\*+|\*+$/g, "") : parte).split(/(\s+)/).map((w, j) =>
                    w.trim() ? <span key={j} className="ia-palabra" style={retraso(n++)}>{w}</span> : <Fragment key={j}>{w}</Fragment>
                );
                return fuerte
                    ? <strong key={i} className="font-semibold text-white">{palabras}</strong>
                    : <Fragment key={i}>{palabras}</Fragment>;
            })}
        </>
    );
}

const limpio = (t: string) => t.replace(/\*/g, "").trim();

/** Una línea «• …»: un cambio (antes → después), un dato con su nombre, o texto corrido. */
function Fila({ linea, i }: { linea: string; i: number }) {
    const cambio = linea.match(/^([^:]{1,30}): (.+?) → (.+)$/);
    let dentro: ReactNode;
    if (cambio) {
        dentro = (
            <>
                <span className="block text-xs text-violet-200/70">{cambio[1]}</span>
                <span className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5">
                    <span className="break-all text-violet-200/60 line-through decoration-violet-200/40">{limpio(cambio[2])}</span>
                    <ArrowRight aria-label="pasa a" className="h-3.5 w-3.5 shrink-0 text-violet-300" />
                    <span className="break-all font-semibold text-emerald-300">{limpio(cambio[3])}</span>
                </span>
            </>
        );
    } else {
        const dato = linea.match(/^(\*[^*]+\*|[^:*]{1,24}): (.+)$/);
        dentro = dato ? (
            <>
                <span className={dato[1].startsWith("*") ? "block font-semibold text-white" : "block text-xs text-violet-200/70"}>{limpio(dato[1])}</span>
                <span className="block break-words tabular-nums text-violet-50/90">{limpio(dato[2])}</span>
            </>
        ) : (
            <span className="block break-words tabular-nums text-violet-50/90">{limpio(linea)}</span>
        );
    }
    return <li className="ia-fila px-3 py-2" style={retraso(i)}>{dentro}</li>;
}

/** Dibuja las respuestas del motor propio: párrafos, listas en filas y avisos de hecho o error. */
export function Respuesta({ texto }: { texto: string }) {
    const aviso = texto.match(/^(✅|❌|⚠️)\s*([^\n]+)\n*([\s\S]*)$/);
    if (aviso) {
        const bien = aviso[1] === "✅";
        return (
            <>
            <div className={`ia-fila flex items-start gap-3 rounded-2xl p-3 ${bien ? "bg-emerald-400/10" : "bg-amber-400/10"}`}>
                {bien ? (
                    <svg viewBox="0 0 24 24" className="h-6 w-6 shrink-0" fill="none" aria-hidden="true">
                        <circle cx="12" cy="12" r="10" className="fill-emerald-400/20" />
                        <path d="M7.5 12.5l3 3 6-6.5" pathLength={1} className="ia-visto stroke-emerald-300" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
                    </svg>
                ) : aviso[1] === "❌"
                    ? <XCircle className="h-6 w-6 shrink-0 text-red-300" />
                    : <AlertTriangle className="h-6 w-6 shrink-0 text-amber-300" />}
                <p className="min-w-0 break-words pt-0.5 text-sm leading-relaxed text-white"><Palabras texto={aviso[2].trim()} desde={4} /></p>
            </div>
            {aviso[3].trim() && <div className="mt-4"><Respuesta texto={aviso[3].trim()} /></div>}
            </>
        );
    }

    const grupos: { lista: boolean; lineas: string[] }[] = [];
    for (const l of texto.split("\n").map((x) => x.trim()).filter(Boolean)) {
        const lista = l.startsWith("• ");
        const ultimo = grupos[grupos.length - 1];
        if (ultimo && lista && ultimo.lista) ultimo.lineas.push(l.slice(2));
        else grupos.push({ lista, lineas: [lista ? l.slice(2) : l] });
    }
    let paso = 0;
    return (
        <div className="space-y-2.5">
            {grupos.map((g, gi) => {
                const desde = paso;
                paso += g.lista ? g.lineas.length * 2 : g.lineas[0].split(/\s+/).length;
                return g.lista ? (
                    <ul key={gi} className="divide-y divide-white/[0.07] overflow-hidden rounded-2xl bg-white/[0.05] text-sm leading-snug">
                        {g.lineas.map((l, i) => <Fila key={i} linea={l} i={desde + i * 2} />)}
                    </ul>
                ) : (
                    <p key={gi} className="break-words text-sm leading-relaxed text-violet-50"><Palabras texto={g.lineas[0]} desde={desde} /></p>
                );
            })}
        </div>
    );
}

const PASOS: [number, string][] = [[0, "Leyendo su mensaje"], [2500, "Buscando en RNV"], [7000, "Preparando la respuesta"], [16000, "Sigo en eso"]];

/** Lo que se ve mientras responde: la burbuja de la respuesta ya empezando a formarse. */
export function Pensando() {
    const [paso, setPaso] = useState(0);
    useEffect(() => {
        const t = PASOS.slice(1).map(([ms], i) => setTimeout(() => setPaso(i + 1), ms));
        return () => t.forEach(clearTimeout);
    }, []);
    return (
        <div role="status" className="ia-fila space-y-2.5 pb-1">
            <span key={paso} className="ia-brillo block w-fit text-sm font-medium">{PASOS[paso][1]}…</span>
            <span aria-hidden="true" className="block space-y-2">
                <span className="ia-hueso block h-2.5 w-11/12 rounded-full" />
                <span className="ia-hueso block h-2.5 w-2/3 rounded-full" />
            </span>
        </div>
    );
}
