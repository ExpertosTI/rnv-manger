/**
 * RNV Manager - Go API Client
 * All API calls go to /api/* which nginx proxies to the Go backend.
 */

const API_BASE = "/api";

async function request<T>(
    path: string,
    options?: RequestInit
): Promise<T> {
    const res = await fetch(`${API_BASE}${path}`, {
        headers: { "Content-Type": "application/json" },
        credentials: "include",
        ...options,
    });

    if (!res.ok) {
        const err = await res.json().catch(() => ({ error: res.statusText }));
        throw new Error(err.error || err.message || `HTTP ${res.status}`);
    }

    return res.json();
}

/** SWR-compatible fetcher for /api paths */
export const fetcher = <T = unknown>(path: string): Promise<T> =>
    request<T>(path.startsWith("/api") ? path.slice(4) : path);

/** Extrae array de respuestas { success, data: T[] } */
export function unwrapList<T>(res: unknown): T[] {
    if (Array.isArray(res)) return res as T[];
    if (res && typeof res === "object" && "data" in res) {
        const d = (res as { data: unknown }).data;
        return Array.isArray(d) ? (d as T[]) : [];
    }
    return [];
}

export const listFetcher = <T>(path: string): Promise<T[]> =>
    fetcher<{ success?: boolean; data?: T[] }>(path).then(unwrapList<T>);

// ── Auth ────────────────────────────────────────────────────────────────────

export const auth = {
    requestOTP: (identifier: string, channel: "email" | "whatsapp" = "whatsapp") =>
        request<{ success: boolean; error?: string; channel?: string; warning?: string; message?: string }>("/auth/request-otp", {
            method: "POST",
            body: JSON.stringify({ email: identifier, identifier, channel }),
        }),
    verifyOTP: (identifier: string, code: string) =>
        request<{ success: boolean; token?: string; user?: User; error?: string }>("/auth/verify-otp", {
            method: "POST",
            body: JSON.stringify({ email: identifier, identifier, code }),
        }),
    login: (username: string, password: string) =>
        request<{ success: boolean; token: string; user: User }>("/auth/login", {
            method: "POST",
            body: JSON.stringify({ username, password }),
        }),
    logout: () => request<{ success: boolean }>("/auth/logout", { method: "POST" }),
    me: () => request<{ success: boolean; user: User }>("/auth/me"),
};

// ── AI ──────────────────────────────────────────────────────────────────────

export const ai = {
    chat: (
        message: string,
        history: { role: string; content: string }[],
        url?: string,
        contexto?: unknown
    ) =>
        request<{
            success: boolean;
            response: string;
            executedFunctions?: Array<{ name: string; args?: unknown; result?: { success?: boolean } }>;
            contexto?: unknown;
            cambio?: boolean;
            error?: string;
        }>("/ai/chat", {
            method: "POST",
            body: JSON.stringify({ message, history, url, contexto: contexto ?? {} }),
        }).then((data) => {
            if (!data.success) throw new Error(data.error || "Error del asistente");
            return data;
        }),
};

// ── VPS ─────────────────────────────────────────────────────────────────────

export const vps = {
    list: () => request<ApiList<VPS>>("/vps"),
    get: (id: string) => request<ApiItem<VPS>>(`/vps/${id}`),
    create: (data: Partial<VPS>) =>
        request<ApiItem<VPS>>("/vps", { method: "POST", body: JSON.stringify(data) }),
    update: (id: string, data: Partial<VPS>) =>
        request<ApiItem<VPS>>(`/vps/${id}`, { method: "PUT", body: JSON.stringify(data) }),
    delete: (id: string) => request<ApiSuccess>(`/vps/${id}`, { method: "DELETE" }),
    listServices: (vpsId: string) => request<ApiList<Service>>(`/vps/${vpsId}/services`),
    createService: (vpsId: string, data: Partial<Service>) =>
        request<ApiItem<Service>>(`/vps/${vpsId}/services`, { method: "POST", body: JSON.stringify(data) }),
};

// ── Clients ─────────────────────────────────────────────────────────────────

export const clients = {
    list: () => request<ApiList<Client>>("/clients"),
    get: (id: string) => request<ApiItem<Client>>(`/clients/${id}`),
    create: (data: Partial<Client>) =>
        request<ApiItem<Client>>("/clients", { method: "POST", body: JSON.stringify(data) }),
    update: (id: string, data: Partial<Client>) =>
        request<ApiItem<Client>>(`/clients/${id}`, { method: "PUT", body: JSON.stringify(data) }),
    delete: (id: string) => request<ApiSuccess>(`/clients/${id}`, { method: "DELETE" }),
    recordPayment: (clientId: string, data?: { amount?: number; notes?: string; date?: string }) =>
        request<{ success: boolean; data: Payment; invoiceName?: string; totalAmount?: number }>("/billing", {
            method: "POST",
            body: JSON.stringify({ clientId, ...data }),
        }),
    recordAbono: (
        clientId: string,
        data: {
            amount: number;
            currency?: string;
            type?: "implementation" | "monthly" | "custom";
            paymentMethod?: string;
            notes?: string;
            collaboratorAmount?: number;
            companyAmount?: number;
        }
    ) =>
        request<{
            success: boolean;
            data: Payment;
            receiptNumber: string;
            implementationPaid: number;
            implementationBalance: number;
            collaboratorAmount: number;
            companyAmount: number;
        }>(`/clients/${clientId}/abonos`, {
            method: "POST",
            body: JSON.stringify(data),
        }),
    updateStage: (
        clientId: string,
        data: {
            stage: string;
            assessmentNotes?: string;
            implementationChecklist?: Record<string, boolean>;
        }
    ) =>
        request<{ success: boolean; client?: Client; data?: Client }>(`/clients/${clientId}/stage`, {
            method: "PUT",
            body: JSON.stringify(data),
        }),
};

// ── Client Charges ──────────────────────────────────────────────────────────

export const charges = {
    listByClient: (clientId: string) => request<ApiList<ClientCharge>>(`/clients/${clientId}/charges`),
    create: (clientId: string, data: Partial<ClientCharge>) =>
        request<ApiItem<ClientCharge>>(`/clients/${clientId}/charges`, { method: "POST", body: JSON.stringify(data) }),
    get: (id: string) => request<ApiItem<ClientCharge>>(`/charges/${id}`),
    update: (id: string, data: Partial<ClientCharge>) =>
        request<ApiItem<ClientCharge>>(`/charges/${id}`, { method: "PUT", body: JSON.stringify(data) }),
    delete: (id: string) => request<ApiSuccess>(`/charges/${id}`, { method: "DELETE" }),
};

// ── Affiliates & Collaborators ────────────────────────────────────────────────

export const affiliates = {
    list: () => request<ApiList<Affiliate>>("/affiliates"),
    createInvite: (data: { name?: string; email?: string; phone?: string; note?: string; daysValid?: number }) =>
        request<{ success: boolean; data: AffiliateInvite; inviteUrl: string; whatsappMessage: string; whatsappUrl?: string; whatsappSent?: boolean; whatsappError?: string }>("/affiliates/invites", {
            method: "POST",
            body: JSON.stringify(data),
        }),
    listInvites: () => request<ApiList<AffiliateInvite>>("/affiliates/invites"),
    revokeInvite: (id: string) => request<ApiSuccess>(`/affiliates/invites/${id}`, { method: "DELETE" }),
    getInviteInfo: (token: string) =>
        request<{ success: boolean; data: { token: string; name?: string; email?: string; phone?: string; note?: string; expiresAt: string } }>(
            `/affiliates/invite-info?token=${encodeURIComponent(token)}`
        ),
    register: (data: { token: string; name: string; email?: string; phone?: string; password: string }) =>
        request<{ success: boolean; token: string; user: User }>("/affiliates/register", {
            method: "POST",
            body: JSON.stringify(data),
        }),
    assignClients: (affiliateId: string, clientIds: string[], action: "assign" | "unassign" = "assign") =>
        request<{ success: boolean; updated: number }>(`/affiliates/${affiliateId}/assign-clients`, {
            method: "POST",
            body: JSON.stringify({ clientIds, action }),
        }),
    toggleStatus: (id: string, isActive: boolean) =>
        request<{ success: boolean; isActive: boolean }>(`/affiliates/${id}/status`, {
            method: "PUT",
            body: JSON.stringify({ isActive }),
        }),
};

// ── Services ─────────────────────────────────────────────────────────────────

export interface ProbeResult {
    url: string;
    hostname: string;
    title?: string;
    description?: string;
    faviconUrl?: string;
    suggestedName: string;
    suggestedType: string;
    reachable: boolean;
    statusCode: number;
    status: string;
    isRenaceApp?: boolean;
    suggestedClientId?: string;
    suggestedClientName?: string;
    clientMatchReason?: string;
    suggestedVpsId?: string;
    suggestedVpsName?: string;
    vpsMatchReason?: string;
}

export const services = {
    list: () => request<ApiList<Service>>("/services"),
    get: (id: string) => request<ApiItem<Service>>(`/services/${id}`),
    create: (data: Partial<Service>) =>
        request<ApiItem<Service>>("/services", { method: "POST", body: JSON.stringify(data) }),
    update: (id: string, data: Partial<Service>) =>
        request<ApiItem<Service>>(`/services/${id}`, { method: "PUT", body: JSON.stringify(data) }),
    delete: (id: string) => request<ApiSuccess>(`/services/${id}`, { method: "DELETE" }),
    control: (id: string, action: "start" | "stop" | "restart" | "status") =>
        request<{ success: boolean; output?: string; error?: string; status?: string }>(
            `/services/${id}/control`,
            { method: "POST", body: JSON.stringify({ action }) }
        ),
    overview: () =>
        request<{ success: boolean; data: ServiceOverviewGroup[]; count: number }>("/services/overview"),
    scan: (vpsId?: string) =>
        request<{
            success: boolean;
            results: VPSScanResult[];
            totals: { found: number; created: number; updated: number; vps: number };
        }>(`/services/scan${vpsId ? "?vpsId=" + vpsId : ""}`, { method: "POST" }),
    probe: (url: string) =>
        request<{
            success: boolean;
            data: ProbeResult;
        }>("/services/probe", { method: "POST", body: JSON.stringify({ url }) }),
    listTasks: (id: string, status?: string) =>
        request<{ success: boolean; data: ScheduledTask[] }>(
            `/services/${id}/tasks${status ? "?status=" + status : ""}`
        ),
    offline: () =>
        request<{ success: boolean; data: Service[]; count: number }>("/services/offline"),
    healthCheck: () =>
        request<{ success: boolean; results: unknown[]; summary: { checked: number; online: number; offline: number; changed: number } }>(
            "/services/health-check",
            { method: "POST" }
        ),
    probeHealth: (id: string) =>
        request<{ success: boolean; data: { serviceId: string; serviceName: string; online: boolean; newStatus: string } }>(
            `/services/${id}/health-check`,
            { method: "POST" }
        ),
    bulkOrganize: (items: Array<{
        id: string;
        clientId?: string | null;
        purpose?: string;
        billingCycle?: "monthly" | "annual";
        monthlyCost?: number;
        annualCost?: number;
        amount?: number;
    }>) =>
        request<{ success: boolean; updated: number; failed: number; message: string }>("/services/bulk-organize", {
            method: "POST",
            body: JSON.stringify({ items }),
        }),
};

// ── SSH ─────────────────────────────────────────────────────────────────────

export const ssh = {
    exec: (params: { host: string; port?: number; username: string; password: string; command: string }) =>
        request<SSHResult>("/ssh", { method: "POST", body: JSON.stringify({ ...params, action: "exec" }) }),
    test: (params: { host: string; port?: number; username: string; password: string }) =>
        request<{ success: boolean; message: string; latency: number }>("/ssh", {
            method: "POST",
            body: JSON.stringify({ ...params, action: "test" }),
        }),
    info: (params: { host: string; port?: number; username: string; password: string }) =>
        request<{ success: boolean; data: ServerInfo }>("/ssh", {
            method: "POST",
            body: JSON.stringify({ ...params, action: "info" }),
        }),
    // WebSocket terminal URL
    terminalUrl: () => {
        const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
        return `${proto}//${window.location.host}/api/ssh/terminal`;
    },
};

// ── Monitor ─────────────────────────────────────────────────────────────────

export const monitor = {
    metrics: (params: { host: string; port?: number; username: string; password: string }) =>
        request<{ success: boolean; data: Record<string, string> }>("/monitor", {
            method: "POST",
            body: JSON.stringify(params),
        }),
};

// ── Audit ────────────────────────────────────────────────────────────────────

export const audit = {
    list: (params?: { page?: number; limit?: number; action?: string; entity?: string; search?: string }) => {
        const q = new URLSearchParams(params as Record<string, string>).toString();
        return request<AuditListResponse>(`/audit${q ? "?" + q : ""}`);
    },
    stats: () => request<{ success: boolean; data: AuditStats }>("/audit/stats"),
};

// ── Users ─────────────────────────────────────────────────────────────────────

export const users = {
    list: () => request<ApiList<User>>("/users"),
    create: (data: { username: string; email: string; password: string; name: string; role?: string }) =>
        request<ApiItem<User>>("/users", { method: "POST", body: JSON.stringify(data) }),
    delete: (id: string) => request<ApiSuccess>(`/users/${id}`, { method: "DELETE" }),
};

// ── Notifications ────────────────────────────────────────────────────────────

export const notifications = {
    list: (unreadOnly?: boolean) =>
        request<{ success: boolean; data: Notification[]; unreadCount: number }>(
            `/notifications${unreadOnly ? "?unread=true" : ""}`
        ),
    markRead: (ids?: string[]) =>
        request<ApiSuccess>("/notifications", {
            method: "PUT",
            body: JSON.stringify(ids ? { ids } : { all: true }),
        }),
};

// ── Stats ─────────────────────────────────────────────────────────────────────

export const stats = {
    dashboard: () => request<{ success: boolean; data: DashboardStats }>("/stats"),
};

// ── Settings ─────────────────────────────────────────────────────────────────

export const settings = {
    get: (key?: string) => request<{ success: boolean; data: AppSettings | AppSettings[] }>(`/settings${key ? "?key=" + key : ""}`),
    set: (key: string, value: string, category?: string) =>
        request<ApiItem<AppSettings>>("/settings", { method: "POST", body: JSON.stringify({ key, value, category }) }),
    delete: (key: string) => request<ApiSuccess>(`/settings?key=${key}`, { method: "DELETE" }),
};

// ── WhatsApp (Evolution API) ──────────────────────────────────────────────────

export interface EvolutionInstanceInfo {
    name: string;
    state: string;
    ownerNumber?: string;
    isCompany: boolean;
    isCurrent: boolean;
}

export const whatsapp = {
    config: () => request<{ success: boolean; data: any }>("/whatsapp"),
    instances: () => request<{ success: boolean; data: EvolutionInstanceInfo[] }>("/whatsapp/instances"),
    selectInstance: (instance: string) =>
        request<{ success: boolean; message: string; instance: string }>("/whatsapp/select-instance", {
            method: "POST",
            body: JSON.stringify({ instance }),
        }),
    qr: () => request<{ success: boolean; data: any }>("/whatsapp/qr"),
    logout: () => request<{ success: boolean; message: string }>("/whatsapp/logout", { method: "POST" }),
    contacts: () => request<{ success: boolean; data: any }>("/whatsapp/contacts"),
    send: (to: string, text: string) =>
        request<{ success: boolean; message: string }>("/whatsapp/send", {
            method: "POST",
            body: JSON.stringify({ to, text }),
        }),
    test: () => request<{ success: boolean; message: string; [key: string]: any }>("/whatsapp/test", { method: "POST" }),
};

// ── Billing ───────────────────────────────────────────────────────────────────

export const billing = {
    summary: () => request<{ success: boolean; data: BillingSummary }>("/billing"),
    overdue: () =>
        request<{ success: boolean; data: OverdueClient[]; count: number }>("/billing/overdue"),
    createPayment: (data: Partial<Payment>) =>
        request<ApiItem<Payment>>("/billing", { method: "POST", body: JSON.stringify(data) }),
    // Llamar solo después de que la persona apruebe la pregunta en pantalla
    remind: (data: { clientId?: string; all?: boolean }) =>
        request<{ success: boolean; sent: number; skipped: number; failed: number; errors?: string[] }>(
            "/billing/remind",
            { method: "POST", body: JSON.stringify({ ...data, approved: true }) }
        ),
};

// ── Calendar ──────────────────────────────────────────────────────────────────

export const calendar = {
    events: (from?: string, to?: string) =>
        request<{ success: boolean; data: CalendarEvent[]; count: number }>(
            `/calendar?from=${from || ""}&to=${to || ""}`
        ),
    listTasks: (opts?: { status?: string; serviceId?: string; type?: string }) => {
        const q = new URLSearchParams();
        if (opts?.status) q.set("status", opts.status);
        if (opts?.serviceId) q.set("serviceId", opts.serviceId);
        if (opts?.type) q.set("type", opts.type);
        const qs = q.toString();
        return request<{ success: boolean; data: ScheduledTask[] }>(
            `/calendar/tasks${qs ? "?" + qs : ""}`
        );
    },
    createTask: (data: Partial<ScheduledTask> & { title: string; scheduledAt: string }) =>
        request<{ success: boolean; data: ScheduledTask }>("/calendar/tasks", {
            method: "POST", body: JSON.stringify(data),
        }),
    updateTask: (id: string, data: Partial<ScheduledTask>) =>
        request<{ success: boolean; data: ScheduledTask }>(`/calendar/tasks/${id}`, {
            method: "PUT", body: JSON.stringify(data),
        }),
    postponeTask: (id: string, minutes: number = 15) =>
        request<{ success: boolean; message: string; data: ScheduledTask }>(`/calendar/tasks/${id}/postpone`, {
            method: "POST", body: JSON.stringify({ minutes }),
        }),
    cancelTask: (id: string) =>
        request<{ success: boolean }>(`/calendar/tasks/${id}`, { method: "DELETE" }),
    sendDailySummary: (phone?: string, date?: string) =>
        request<{ success: boolean; message: string; tasksCount: number }>("/calendar/daily-summary", {
            method: "POST", body: JSON.stringify({ phone, date }),
        }),
    getExportICSUrl: () => `${API_BASE}/calendar/export/ics`,
};

// ── Topology (infra map) ────────────────────────────────────────────────────

export interface TopologyCluster {
    vpsId: string;
    vpsName: string;
    ip: string;
    status: string;
    clientId?: string;
    clientName?: string;
    monthlyCost?: number;
    serviceCount: number;
    servicesMonthlyCost?: number;
    totalClusterCost?: number;
    services: {
        id?: string;
        name: string;
        type?: string;
        status: string;
        charge?: number;
        chargeCycle?: string;
        url?: string;
        clientName?: string;
    }[];
}

export interface TopologyNode {
    id: string;
    type: "client" | "vps" | "service" | string;
    label: string;
    status?: string;
    parentId?: string;
    meta?: Record<string, unknown>;
}

export interface TopologyEdge {
    from: string;
    to: string;
    kind: "owns" | "hosts" | "bills" | string;
}

export const topology = {
    map: () =>
        request<{
            success: boolean;
            nodes: TopologyNode[];
            edges: TopologyEdge[];
            clusters: TopologyCluster[];
            totals: { clients: number; vps: number; services: number; monthlyRevenue: number };
        }>("/topology"),
};

export interface DNSZoneRecordAudit {
    host: string;
    fqdn: string;
    ip: string;
    proxied: boolean;
    inRnv: boolean;
    serviceId?: string;
    serviceName?: string;
    status?: string;
}

export interface DNSIPGroup {
    ip: string;
    label: string;
    vpsId?: string;
    vpsName?: string;
    vpsStatus?: string;
    recordCount: number;
    proxiedCount: number;
    records: DNSZoneRecordAudit[];
}

export interface DNSZoneAudit {
    domain: string;
    totalRecords: number;
    uniqueIPs: number;
    byIp: DNSIPGroup[];
    inRnvOnly: string[];
    dnsOnly: number;
    matched: number;
}

export const dns = {
    audit: () => request<{ success: boolean; data: DNSZoneAudit }>("/dns/audit"),
};

// ── History ───────────────────────────────────────────────────────────────────

export const history = {
    list: (year?: number) => request<ApiList<RevenueHistory>>(`/history${year ? "?year=" + year : ""}`),
    upsert: (data: Partial<RevenueHistory>) =>
        request<ApiItem<RevenueHistory>>("/history", { method: "POST", body: JSON.stringify(data) }),
};

// ── Types ─────────────────────────────────────────────────────────────────────

type ApiList<T> = { success: boolean; data: T[]; count?: number };
type ApiItem<T> = { success: boolean; data: T };
type ApiSuccess = { success: boolean; message: string };

export interface User {
    id: string;
    username: string;
    email: string;
    name: string;
    role: "superadmin" | "admin" | "viewer" | "affiliate" | "collaborator";
    avatar?: string;
    phone?: string;
    isActive: boolean;
    lastLoginAt?: string;
    createdAt: string;
}

export interface Affiliate {
    id: string;
    username: string;
    email: string;
    name: string;
    phone?: string;
    role: string;
    isActive: boolean;
    lastLoginAt?: string;
    createdAt: string;
    clientCount: number;
    activeClients: number;
    monthlyRevenue: number;
}

export interface AffiliateInvite {
    id: string;
    token: string;
    name?: string;
    email?: string;
    phone?: string;
    note?: string;
    createdBy: string;
    expiresAt: string;
    used: boolean;
    usedAt?: string;
    usedById?: string;
    usedBy?: User;
    createdAt: string;
}

export interface ClientCharge {
    id: string;
    clientId: string;
    concepto: string;
    monto: number;
    moneda: "USD" | "DOP";
    ciclo: "mensual" | "trimestral" | "semestral" | "anual" | "unico";
    diaCobro: number;
    meses: string;
    metodoPago: "transferencia" | "efectivo" | "tarjeta" | "paypal" | "otro";
    montoColaborador: number;
    montoRenace: number;
    activo: boolean;
    notas?: string;
    createdAt?: string;
    updatedAt?: string;
}

export interface Client {
    id: string;
    name: string;
    email?: string;
    phone?: string;
    companyName?: string;
    notes?: string;
    isActive: boolean;
    affiliateId?: string;
    affiliate?: User;
    stage?: "levantamiento" | "cotizacion" | "implementacion" | "activo" | "suspendido";
    assessmentNotes?: string;
    implementationFee?: number;
    implementationFeeCollaborator?: number;
    implementationFeeCompany?: number;
    monthlyFeeCollaborator?: number;
    monthlyFeeCompany?: number;
    implementationChecklist?: Record<string, boolean>;
    implementationPaid?: number;
    implementationBalance?: number;
    totalCollaboratorEarned?: number;
    totalCompanyEarned?: number;
    billingCycle?: "monthly" | "annual";
    monthlyFee: number;
    annualFee?: number;
    currency: string;
    paymentDay: number;
    paymentMonth?: number;
    totalMonthlyCost: number;
    odooPartnerId?: number;
    vpsList?: VPS[];
    services?: Service[];
    payments?: Payment[];
    charges?: ClientCharge[];
    monthlyEquivalent?: number;
    chargesCount?: number;
    calculatedCosts?: { vps: number; services: number; baseFee: number; total: number };
    syncedWithOdoo?: boolean;
    isOverdue?: boolean;
    daysLate?: number;
    amountDue?: number;
    paidThisPeriod?: boolean;
    billingStatus?: "paid" | "due_today" | "overdue" | "pending" | "unconfigured" | "inactive";
    healthIssues?: string[];
    lastPaymentDate?: string;
    serviceCount?: number;
    vpsCount?: number;
    createdAt: string;
    updatedAt: string;
}

export interface VPS {
    id: string;
    name: string;
    ipAddress: string;
    provider: string;
    hostingerId?: string;
    status: string;
    sshUser: string;
    sshPort: number;
    monthlyCost: number;
    configFiles: string[];
    clientId?: string;
    client?: Client;
    services?: Service[];
    createdAt: string;
    updatedAt: string;
}

export interface Service {
    id: string;
    name: string;
    type: string;
    runtime?: string;
    image?: string;
    projectPath?: string;
    purpose?: string;
    domains?: string[];
    whatsappPhone?: string;
    port?: number;
    url?: string;
    faviconUrl?: string;
    status: string;
    monthlyCost: number;
    vpsId?: string;
    clientId?: string;
    vps?: VPS;
    client?: Client;
    createdAt: string;
    updatedAt: string;
}

export interface ServiceOverviewGroup {
    id: string;
    name: string;
    ipAddress: string;
    status: string;
    clientId?: string;
    client?: Client;
    services: Service[];
}

export interface VPSScanResult {
    vpsId: string;
    vpsName: string;
    ip: string;
    success: boolean;
    error?: string;
    found: { name: string; type: string; status: string }[];
    created: number;
    updated: number;
}

export interface OverdueClient {
    id: string;
    name: string;
    email?: string;
    amount: number;
    paymentDay: number;
    paymentMonth?: number;
    billingCycle?: string;
    daysLate: number;
    hasEmail: boolean;
}

export interface CalendarEvent {
    id: string;
    type: "due" | "overdue" | "paid" | "task" | "reminder";
    title: string;
    description?: string;
    date: string;
    clientId?: string;
    clientName?: string;
    amount?: number;
    status?: string;
    billingCycle?: string;
}

export interface ScheduledTask {
    id: string;
    title: string;
    description?: string;
    type: string;
    scheduledAt: string;
    clientId?: string;
    serviceId?: string;
    service?: { id: string; name: string; url?: string; type?: string };
    client?: { id: string; name: string };
    status: string;
    notifyEmail: boolean;
}

export interface Payment {
    id: string;
    amount: number;
    currency: string;
    date: string;
    status: string;
    clientId: string;
    type?: "implementation" | "monthly" | "custom";
    collaboratorAmount?: number;
    companyAmount?: number;
    paymentMethod?: string;
    receiptNumber?: string;
    notes?: string;
    createdAt: string;
}

export interface RevenueHistory {
    id: string;
    year: number;
    month: number;
    revenue: number;
    expenses: number;
    clients: number;
    vps: number;
    services: number;
}

export interface AppSettings {
    id: string;
    key: string;
    value: string;
    category: string;
}

export interface Notification {
    id: string;
    type: "alert" | "info" | "warning" | "success";
    title: string;
    message: string;
    isRead: boolean;
    metadata?: { serviceId?: string; vpsId?: string; type?: string; [key: string]: unknown };
    createdAt: string;
}

export interface SSHResult {
    success: boolean;
    output: string;
    error?: string;
    exitCode: number;
}

export interface ServerInfo {
    hostname: string;
    uptime: string;
    memory: { total: string; used: string; free: string };
    disk: { total: string; used: string; free: string; percent: string };
    cpu: string;
    os: string;
}

export interface AuditLog {
    id: string;
    action: string;
    entity: string;
    entityId?: string;
    description: string;
    metadata?: Record<string, unknown>;
    ipAddress?: string;
    userId?: string;
    user?: User;
    createdAt: string;
}

export interface AuditListResponse {
    success: boolean;
    data: AuditLog[];
    pagination: { total: number; page: number; limit: number; pages: number };
}

export interface AuditStats {
    totals: { total: number; today: number; week: number; month: number };
    actionBreakdown: Array<{ action: string; count: number }>;
    entityBreakdown: Array<{ entity: string; count: number }>;
    recentActivity: AuditLog[];
}

export interface DashboardStats {
    totals: {
        clients: number;
        activeClients: number;
        vps: number;
        services: number;
        monthlyRevenue: number;
        monthlyExpense: number;
        netProfit: number;
    };
    revenueHistory: RevenueHistory[];
    recentActivity: AuditLog[];
    vpsStatus: Array<{ status: string; count: number }>;
}

export interface BillingSummary {
    totalRevenue: number;
    totalExpenses: number;
    netProfit: number;
    clientCount: number;
    upcomingPayments: Client[];
}
