"use client";

import { useState, useEffect } from "react";
import { usePathname } from "next/navigation";
import dynamic from "next/dynamic";
import { auth, type User } from "@/lib/api";

const AIAssistant = dynamic(() => import("@/components/AIAssistant"), { ssr: false });

export function AIAssistantShell() {
    const pathname = usePathname();
    const [user, setUser] = useState<User | null>(null);

    useEffect(() => {
        auth.me().then(res => {
            if (res.success && res.user) setUser(res.user);
        }).catch(() => {});
    }, []);

    if (pathname === "/widget" || pathname.startsWith("/widget/")) {
        return null;
    }

    // Only master (superadmin / admin) can view the AI Assistant
    const isMaster = user?.role === "superadmin" || user?.role === "admin";
    if (!isMaster) {
        return null;
    }

    return <AIAssistant />;
}
