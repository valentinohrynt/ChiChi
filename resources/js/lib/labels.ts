export type NamedConnection = { id?: string; type?: string };

const channelNames: Record<string, string> = {
    gowa: 'WhatsApp',
    whatsapp: 'WhatsApp',
    gramrift: 'Instagram',
    instagram: 'Instagram',
    telegram: 'Telegram',
    email: 'Email',
    webchat: 'Website chat',
    website: 'Website chat',
};

export function channelName(value?: string): string {
    return channelNames[(value ?? '').toLowerCase()] ?? 'Messaging';
}

export function channelNameForConnection(gatewayId?: string, connections: NamedConnection[] = []): string {
    const found = connections.find((c) => c.id === gatewayId);
    if (found?.type) return channelName(found.type);
    return channelNames[(gatewayId ?? '').toLowerCase()] ?? 'Messaging';
}

export function stageLabel(value?: string): string {
    switch ((value ?? '').toLowerCase()) {
        case 'new':
            return 'New';
        case 'lead':
            return 'Lead';
        case 'qualified':
            return 'Qualified';
        case 'customer':
            return 'Customer';
        case 'closed':
            return 'Closed';
        default:
            return value ? value.charAt(0).toUpperCase() + value.slice(1).replaceAll('_', ' ') : 'New';
    }
}

export function roleLabel(value?: string): string {
    switch ((value ?? '').toLowerCase()) {
        case 'admin':
            return 'Administrator';
        case 'support':
            return 'Support team';
        case 'viewer':
            return 'Viewer';
        case 'catalog':
            return 'Catalog manager';
        case 'publisher':
            return 'Publisher';
        default:
            return value ? value.charAt(0).toUpperCase() + value.slice(1) : 'Team member';
    }
}

export type StatusDisplay = { label: string; tone: '' | 'good' | 'wait' | 'bad' };

export function deliveryStatus(status: string): StatusDisplay {
    switch (status) {
        case 'sent':
        case 'confirmed':
            return { label: 'Delivered', tone: 'good' };
        case 'delivery_deferred':
            return { label: 'Retry scheduled', tone: 'wait' };
        case 'failed':
        case 'delivery_rejected':
            return { label: 'Delivery failed', tone: 'bad' };
        case 'gateway_unavailable':
            return { label: 'Gateway unavailable', tone: 'bad' };
        case 'delivery_unknown':
        case 'unknown':
            return { label: 'Delivery needs verification', tone: 'wait' };
        case 'invalid':
            return { label: 'Needs review', tone: 'bad' };
        case 'human_pending':
            return { label: 'Waiting for team', tone: 'wait' };
        case 'pending':
        case 'ready':
        case 'manual_ready':
        case 'sending':
        case 'queued':
            return { label: 'Waiting to send', tone: 'wait' };
        default:
            return {
                label: status ? status.charAt(0).toUpperCase() + status.slice(1).replaceAll('_', ' ') : 'Unknown',
                tone: '',
            };
    }
}
