import { Link } from '@inertiajs/react';
import { channelName, deliveryStatus, stageLabel } from '../lib/labels';
import { PageHead, Panel } from './Workspace';

type Row = { id: number; gateway: string; scope: string; status: string; created_at: string };
type Detail = {
    customer_name?: string;
    customer_ref?: string;
    channel_name?: string;
    latest_message?: string;
    customer_stage?: string;
    assignee?: string;
    labels?: string[];
};
type Count = { status: string; total: number };
type Props = {
    rows: Row[];
    counts: Count[];
    search: string;
    filter: string;
    onSearch: (value: string) => void;
    onFilter: (value: string) => void;
    messageDetails?: Record<string, Detail>;
};

const attention = ['failed', 'delivery_rejected', 'unknown', 'delivery_unknown', 'invalid', 'human_pending'];
const waiting = ['pending', 'ready', 'manual_ready', 'sending', 'queued'];
const delivered = ['sent', 'confirmed'];

function inFilter(status: string, filter: string) {
    if (filter === 'attention') return attention.includes(status);
    if (filter === 'waiting') return waiting.includes(status);
    if (filter === 'delivered') return delivered.includes(status);
    return true;
}

export default function SimpleInbox({ rows, counts, search, filter, onSearch, onFilter, messageDetails = {} }: Props) {
    const countFor = (key: string) =>
        counts.filter((c) => (key === 'all' ? true : inFilter(c.status, key))).reduce((sum, c) => sum + c.total, 0);
    const detailFor = (row: Row) => messageDetails[String(row.id)] ?? {};
    const nameFor = (row: Row) => {
        const d = detailFor(row);
        if (d.customer_name) return d.customer_name;
        const channel = d.channel_name || channelName(row.gateway);
        return channel + ' Customer';
    };
    const filtered = rows.filter((row) => {
        const d = detailFor(row);
        const haystack = [
            row.gateway,
            channelName(row.gateway),
            row.scope,
            String(row.id),
            d.customer_name,
            d.customer_ref,
            d.latest_message,
            d.channel_name,
        ]
            .filter(Boolean)
            .join(' ')
            .toLowerCase();
        return inFilter(row.status, filter) && haystack.includes(search.toLowerCase());
    });
    const filters = [
        ['all', 'All conversations'],
        ['attention', 'Needs attention'],
        ['waiting', 'Waiting for response'],
        ['delivered', 'Delivered'],
    ] as const;

    return (
        <>
            <PageHead
                title="Inbox"
                description="See what customers are asking and step in when someone needs a hand."
            />
            <Panel title="Conversations" description="Latest customer conversations across your connected channels.">
                <div className="cc-inbox-filters" role="group" aria-label="Conversation filters">
                    {filters.map(([key, label]) => (
                        <button
                            key={key}
                            type="button"
                            aria-pressed={filter === key}
                            className={'cc-filter-tab' + (filter === key ? ' cc-active' : '')}
                            onClick={() => onFilter(key)}
                        >
                            {label}
                            <span>{countFor(key)}</span>
                        </button>
                    ))}
                </div>
                <label className="cc-field">
                    Search conversations
                    <input
                        value={search}
                        onChange={(e) => onSearch(e.target.value)}
                        placeholder="Search by customer, channel or message"
                    />
                </label>
                {filtered.length === 0 ? (
                    <div className="cc-empty">
                        {rows.length === 0 ? (
                            <>
                                <strong>No customer conversations yet.</strong>
                                <p>
                                    Once customers contact your connected channels, their conversations will appear
                                    here.
                                </p>
                                <Link href="/admin?section=gateways" className="cc-btn secondary">
                                    Connect a channel
                                </Link>
                            </>
                        ) : (
                            <>
                                <strong>No conversations match this filter.</strong>
                                <p>Try another filter or clear the search.</p>
                            </>
                        )}
                    </div>
                ) : (
                    <div className="cc-inbox-list">
                        {filtered.map((row) => {
                            const detail = detailFor(row);
                            const name = nameFor(row);
                            const state = deliveryStatus(row.status);
                            const channel = detail.channel_name || channelName(row.gateway);
                            return (
                                <Link key={row.id} href={'/admin/messages/' + row.id} className="cc-inbox-row">
                                    <div className="cc-inbox-avatar" aria-hidden="true">
                                        {name.slice(0, 2).toUpperCase()}
                                    </div>
                                    <div className="cc-inbox-main">
                                        <strong>{name}</strong>
                                        <span>
                                            {channel}
                                            {detail.customer_ref ? ' · ' + detail.customer_ref : ''} ·{' '}
                                            {new Date(row.created_at).toLocaleString()}
                                        </span>
                                        {detail.latest_message && (
                                            <span className="cc-inbox-preview">{detail.latest_message}</span>
                                        )}
                                        {(detail.customer_stage || detail.assignee) && (
                                            <span className="cc-inbox-meta">
                                                {detail.customer_stage
                                                    ? 'Stage: ' + stageLabel(detail.customer_stage)
                                                    : ''}
                                                {detail.customer_stage && detail.assignee ? ' · ' : ''}
                                                {detail.assignee ? 'Assigned to ' + detail.assignee : ''}
                                            </span>
                                        )}
                                    </div>
                                    <span className={'cc-pill ' + state.tone}>{state.label}</span>
                                </Link>
                            );
                        })}
                    </div>
                )}
            </Panel>
        </>
    );
}
