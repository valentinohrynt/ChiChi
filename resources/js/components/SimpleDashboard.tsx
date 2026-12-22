import { Link, router } from '@inertiajs/react';
import { useState } from 'react';
import { channelName, deliveryStatus } from '../lib/labels';
import { Metric, Panel } from './Workspace';

type Gateway = { id: string; type: string; enabled: boolean; allowed: number };
type Row = {
    id: number;
    gateway: string;
    scope: string;
    status: string;
    created_at: string;
    delivery_retry_count?: number;
    next_retry_at?: string | null;
};
type Checklist = {
    business_profile: boolean;
    ai_service: boolean;
    channel: boolean;
    assistant: boolean;
    knowledge: boolean;
    onboarding: boolean;
};
type Props = {
    business: string;
    profile?: { name?: string; category?: string; description?: string };
    settings: { provider?: string; model?: string; business?: string; has_key?: boolean };
    live: boolean;
    gateways: Gateway[];
    counts: { status: string; total: number }[];
    rows: Row[];
    todayConversations: number;
    aiCalls24h: number;
    knowledgeTotal: number;
    catalogTotal: number;
    publishedTotal: number;
    onboarding: { state: { step: number; completed: boolean; skipped: boolean }; checklist: Checklist };
    messageDetails?: Record<
        string,
        {
            customer_name?: string;
            customer_ref?: string;
            channel_name?: string;
            latest_message?: string;
            customer_stage?: string;
            assignee?: string;
            labels?: string[];
        }
    >;
};

function greeting() {
    const hour = new Date().getHours();
    if (hour < 12) return 'Good morning';
    if (hour < 18) return 'Good afternoon';
    return 'Good evening';
}

function statusText(status: string) {
    switch (status) {
        case 'sent':
        case 'confirmed':
            return 'Your assistant responded to a customer.';
        case 'failed':
        case 'gateway_unavailable':
        case 'delivery_rejected':
            return 'A message could not be delivered.';
        case 'delivery_deferred':
            return 'A reply is waiting to be retried.';
        case 'unknown':
        case 'delivery_unknown':
            return 'A message delivery needs verification.';
        case 'invalid':
            return 'A message delivery needs review.';
        case 'human_pending':
            return 'A customer is waiting for a team member.';
        case 'pending':
        case 'ready':
        case 'manual_ready':
        case 'sending':
        case 'queued':
            return 'A reply is waiting to be sent.';
        default:
            return 'Customer activity recorded.';
    }
}

function csrfHeaders(): Record<string, string> {
    const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
    return {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
        'X-XSRF-TOKEN': decodeURIComponent(cookie?.slice(11) ?? ''),
    };
}

function retryable(status: string) {
    return [
        'delivery_rejected',
        'delivery_deferred',
        'failed',
        'gateway_unavailable',
        'delivery_unknown',
        'unknown',
    ].includes(status);
}

function needsRetryConfirmation(status: string) {
    return status === 'delivery_unknown' || status === 'unknown';
}

export default function SimpleDashboard(p: Props) {
    const [retryingId, setRetryingId] = useState(0);
    const [retryError, setRetryError] = useState('');

    async function retryMessage(row: Row) {
        if (needsRetryConfirmation(row.status)) {
            const ok = window.confirm(
                'This delivery outcome is unknown. Retrying can send a duplicate message. Check the original channel first. Continue?',
            );
            if (!ok) return;
        }
        setRetryingId(row.id);
        setRetryError('');
        try {
            const res = await fetch('/admin/messages/' + row.id + '/retry', {
                method: 'POST',
                credentials: 'same-origin',
                headers: csrfHeaders(),
                body: JSON.stringify({ confirm: needsRetryConfirmation(row.status) }),
            });
            let data: { error?: string } = {};
            try {
                data = (await res.json()) as { error?: string };
            } catch {
                data = {};
            }
            if (!res.ok) {
                setRetryError(data.error || 'Could not retry this message.');
                return;
            }
            router.reload({ only: ['counts', 'rows', 'message_details', 'role', 'gateways'] });
        } catch {
            setRetryError('Could not reach ChiChi. Check the connection and try again.');
        } finally {
            setRetryingId(0);
        }
    }

    const businessName = p.profile?.name || p.settings.business || p.business || 'your business';
    const delivered = p.counts
        .filter((c) => ['sent', 'confirmed'].includes(c.status))
        .reduce((sum, c) => sum + c.total, 0);
    const needsAttention = p.counts
        .filter((c) =>
            ['failed', 'delivery_rejected', 'unknown', 'delivery_unknown', 'invalid', 'human_pending'].includes(
                c.status,
            ),
        )
        .reduce((sum, c) => sum + c.total, 0);
    const enabledChannels = p.gateways.filter((g) => g.enabled).length;
    const aiConnected = !!p.settings.has_key && !!p.settings.model;
    const assistantReady = aiConnected && p.onboarding.checklist.assistant;
    const checklist = [
        {
            key: 'business_profile',
            done: p.onboarding.checklist.business_profile,
            label: 'Add your business profile',
            help: 'Tell your assistant your business name, type and description.',
            href: '/admin?section=company',
        },
        {
            key: 'ai_service',
            done: p.onboarding.checklist.ai_service,
            label: 'Connect an AI service',
            help: 'Your assistant needs an AI service to understand and reply to customers.',
            href: '/admin/onboarding?step=2',
        },
        {
            key: 'channel',
            done: p.onboarding.checklist.channel,
            label: 'Connect a messaging channel',
            help: 'Choose where customers can talk to your assistant, such as WhatsApp or Instagram.',
            href: '/admin?section=gateways',
        },
        {
            key: 'assistant',
            done: p.onboarding.checklist.assistant,
            label: 'Configure your AI assistant',
            help: 'Choose how your assistant talks and what it can help customers with.',
            href: '/admin/agents',
        },
        {
            key: 'knowledge',
            done: p.onboarding.checklist.knowledge,
            label: 'Add business knowledge',
            help: 'Add products, policies, FAQs or documents so answers are accurate.',
            href: '/admin?section=knowledge',
        },
        {
            key: 'onboarding',
            done: p.onboarding.checklist.onboarding,
            label: 'Finish setup',
            help: 'Review what is ready and finish setup. Live customer messaging is turned on separately.',
            href: '/admin/onboarding?step=7',
        },
    ];
    const incomplete = checklist.filter((item) => !item.done);
    const nextStep = incomplete[0];

    return (
        <>
            <div className="cc-simple-welcome">
                <div>
                    <p className="cc-simple-eyebrow">{greeting()}</p>
                    <h1>Here's how your assistant is performing.</h1>
                    <p className="cc-hint">
                        {businessName} ·{' '}
                        {p.live
                            ? 'Live customer messaging is on. Your assistant can reply to customers on connected channels.'
                            : 'Live customer messaging is off. You can configure and test your assistant safely before going live.'}
                    </p>
                </div>
                <Link href="/admin?section=conversations" className="cc-btn">
                    Open inbox
                </Link>
            </div>

            {incomplete.length > 0 && (
                <Panel
                    title={`Getting started · ${checklist.length - incomplete.length}/${checklist.length} complete`}
                    description="Finish these steps to get your business assistant ready. You can complete them in any order."
                >
                    <div className="cc-setup-list">
                        {checklist.map((item) => (
                            <div className={'cc-setup-item' + (item.done ? ' cc-done' : '')} key={item.key}>
                                <span className="cc-setup-check" aria-hidden="true">
                                    {item.done ? '✓' : ''}
                                </span>
                                <div className="cc-setup-copy">
                                    <strong>{item.label}</strong>
                                    <span>{item.help}</span>
                                </div>
                                {!item.done && (
                                    <Link href={item.href} className="cc-btn secondary">
                                        {nextStep?.key === item.key ? 'Continue' : 'Open'}
                                    </Link>
                                )}
                                {item.done && <span className="cc-pill good">Completed</span>}
                            </div>
                        ))}
                    </div>
                    <div className="cc-actions">
                        <Link href={'/admin/onboarding?step=' + p.onboarding.state.step} className="cc-btn">
                            {p.onboarding.state.skipped ? 'Resume guided setup' : 'Open guided setup'}
                        </Link>
                    </div>
                </Panel>
            )}

            <div className="cc-grid-4">
                <Metric
                    label="Messaging channels"
                    value={enabledChannels + ' / ' + p.gateways.length}
                    note={p.gateways.length === 0 ? 'No channel connected yet' : enabledChannels + ' enabled'}
                />
                <Metric
                    label="Assistant status"
                    value={assistantReady ? 'Ready' : 'Needs setup'}
                    note={aiConnected ? 'AI service connected' : 'AI service not connected'}
                />
                <Metric label="Conversations today" value={p.todayConversations} note="Customers who wrote today" />
                <Metric
                    label="Requires attention"
                    value={needsAttention}
                    note={needsAttention > 0 ? 'Open the inbox to review' : 'Nothing needs attention'}
                />
            </div>

            <div className="cc-grid">
                <Panel title="Customer replies">
                    <div className="cc-simple-stats">
                        <div>
                            <span>Messages successfully delivered</span>
                            <strong>{delivered}</strong>
                        </div>
                        <div>
                            <span>Assistant activity (last 24 hours)</span>
                            <strong>{p.aiCalls24h}</strong>
                            <small>Assistant requests processed</small>
                        </div>
                        <div>
                            <span>Business knowledge</span>
                            <strong>{p.knowledgeTotal}</strong>
                            <small>Information entries available to your assistant</small>
                        </div>
                        <div>
                            <span>Products & services</span>
                            <strong>{p.publishedTotal + ' / ' + p.catalogTotal}</strong>
                            <small>Items available to customers</small>
                        </div>
                    </div>
                </Panel>
                <Panel title="Quick actions">
                    <div className="cc-quick-actions">
                        <Link href="/admin?section=conversations" className="cc-btn secondary">
                            Open inbox
                        </Link>
                        <Link href="/admin?section=catalog" className="cc-btn secondary">
                            Add a product
                        </Link>
                        <Link href="/admin?section=company" className="cc-btn secondary">
                            Update business info
                        </Link>
                        <Link href="/admin/agents" className="cc-btn secondary">
                            Improve assistant
                        </Link>
                        <Link href="/admin?section=gateways" className="cc-btn secondary">
                            Connect a channel
                        </Link>
                        <Link href="/admin/automation" className="cc-btn secondary">
                            Review automation
                        </Link>
                    </div>
                </Panel>
            </div>

            <Panel title="Recent activity" description="What has been happening with your customers and assistant.">
                {p.rows.length === 0 && p.gateways.length === 0 && (
                    <div className="cc-empty">
                        <strong>No customer conversations yet.</strong>
                        <p>Once you connect a messaging channel, customer conversations will appear here.</p>
                        <Link href="/admin?section=gateways" className="cc-btn secondary">
                            Connect a channel
                        </Link>
                    </div>
                )}
                {p.rows.length === 0 && p.gateways.length > 0 && (
                    <div className="cc-empty">
                        <strong>No customer messages yet.</strong>
                        <p>Your connected channels are ready to receive conversations.</p>
                    </div>
                )}
                {p.rows.length > 0 && retryError && (
                    <div role="alert" className="cc-notice error cc-mt">
                        {retryError}
                    </div>
                )}
                {p.rows.length > 0 && (
                    <div className="cc-activity-list">
                        {p.rows.slice(0, 8).map((row) => {
                            const detail = p.messageDetails?.[String(row.id)];
                            const channel = detail?.channel_name || channelName(row.gateway);
                            const customerName = detail?.customer_name || channel + ' Customer';
                            const state = deliveryStatus(row.status);
                            const attempts = row.delivery_retry_count ?? 0;
                            const automatic = row.next_retry_at && retryable(row.status);
                            return (
                                <div key={row.id} className="cc-activity-item">
                                    <Link href={'/admin/messages/' + row.id} className="cc-activity-main">
                                        <span className={'cc-activity-dot cc-' + state.tone} aria-hidden="true" />
                                        <div>
                                            <strong>{statusText(row.status)}</strong>
                                            <span>
                                                {customerName} · {channel} ·{' '}
                                                {new Date(row.created_at).toLocaleString()}
                                            </span>
                                            {detail?.latest_message && (
                                                <span className="cc-activity-preview">
                                                    “{detail.latest_message}”
                                                </span>
                                            )}
                                            {automatic && (
                                                <span className="cc-activity-retry">
                                                    Automatic retry scheduled{' '}
                                                    {new Date(row.next_retry_at as string).toLocaleTimeString()} (
                                                    {attempts}/{3})
                                                </span>
                                            )}
                                            {!automatic &&
                                                attempts >= 3 &&
                                                (row.status === 'delivery_rejected' ||
                                                    row.status === 'delivery_deferred') && (
                                                    <span className="cc-activity-retry">
                                                        Automatic retries exhausted
                                                    </span>
                                                )}
                                        </div>
                                        <span className={'cc-pill ' + state.tone}>{state.label}</span>
                                    </Link>
                                    {retryable(row.status) && (
                                        <button
                                            type="button"
                                            className="cc-btn secondary"
                                            disabled={retryingId === row.id}
                                            onClick={() => void retryMessage(row)}
                                        >
                                            {retryingId === row.id ? 'Retrying...' : 'Retry'}
                                        </button>
                                    )}
                                </div>
                            );
                        })}
                    </div>
                )}
                {p.gateways.some((g) => !g.enabled) && (
                    <div className="cc-notice cc-mt">
                        A messaging channel is paused. Open <strong>Channels</strong> to turn it back on.
                    </div>
                )}
            </Panel>
        </>
    );
}
