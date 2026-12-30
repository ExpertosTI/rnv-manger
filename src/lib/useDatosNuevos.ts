"use client";

import { useEffect, useRef } from "react";

const EVENTO = "rnv-datos-nuevos";

/** El asistente avisa aquí cuando una persona confirmó un cambio. */
export function avisaDatosNuevos() {
    window.dispatchEvent(new Event(EVENTO));
}

/** Vuelve a leer los datos de la página sin recargarla ni mostrar la pantalla de carga. */
export function useDatosNuevos(leer: () => void) {
    const ultima = useRef(leer);
    useEffect(() => {
        ultima.current = leer;
    });
    useEffect(() => {
        const f = () => ultima.current();
        window.addEventListener(EVENTO, f);
        return () => window.removeEventListener(EVENTO, f);
    }, []);
}
