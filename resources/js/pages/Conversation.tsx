import { Head, router, useForm } from '@inertiajs/react';
import { deliveryStatus, stageLabel } from '../lib/labels';
import { useUiMode } from '../lib/uiMode';
import { PageHead, Panel, Status, Workspace } from '../components/Workspace';

interface Turn {
    id: number;
    question: string;
    answer: string;
    status: string;
    created_at: string;
    media_kind: string;
    preview: boolean;
    receipt: string | null;
    remote_change: string | null;
    outgoing_change: string | null;
    agent_trace?: { agent: string; provider: string; model: string; tool: string; duration_ms: number }[];
}
interface Media {
    id: string;
    kind: string;
    status: string;
    created_at: string;
}
interface Props {
    business?: string;
    role: string;
    customer?: {
        name?: string;
        stage?: string;
        assignee?: string;
        labels?: string[];
        notes?: string;
        since?: string;
    };
    customer_ref?: string;
    channel_name?: string;
    operator_media: Media[];
    can_media: boolean;
    can_action: boolean;
    id: number;
    gateway: string;
    status: string;
    paused: boolean;
    turns: Turn[];
}

function mediaLabel(kind: string) {
    switch (kind) {
        case 'image':
            return 'Photo';
        case 'audio':
            return 'Audio';
        case 'video':
            return 'Video';
        default:
            return kind ? kind.charAt(0).toUpperCase() + kind.slice(1) : 'Attachment';
    }
}

export default function Conversation({
    business,
    customer,
    customer_ref,
    channel_name,
    id,
    gateway,
    status,
    paused,
    turns,
    operator_media,
    can_media,
    can_action,
    role,
}: Props) {
    const simple = useUiMode(role) === 'simple';
    const upload = useForm<{ file: File | null; kind: string; key: string }>({
        file: null,
        kind: 'image',
        key: crypto.randomUUID(),
    });
    const op = useForm({ action: 'read', value: '', key: '' });
    const form = useForm({ action: paused ? 'resume' : 'pause', text: '' });
    const actions = [
        paused ? 'resume' : 'pause',
        ...(status === 'human_pending' ? ['manual_reply', 'dismiss'] : []),
        ...(status === 'delivery_unknown' ? ['review_unknown'] : []),
        ...(role === 'admin' ? ['erase'] : []),
    ];
    const control = (action: string, text = '') =>
        router.post('/admin/messages/' + id + '/control', { action, text }, { preserveScroll: true });
    const friendly = deliveryStatus(status);
    const channelLabel = channel_name || gateway;
    const displayName = customer?.name || channelLabel + ' Customer';

    if (simple) {
        return (
            <Workspace role={role} section="conversations" business={business}>
                <Head title={'ChiChi · Conversation with ' + displayName} />
                <div className="cc-conversation-top">
                    <a className="cc-btn secondary" href="/admin?section=conversations">
                        ← Back to inbox
                    </a>
                    <span className="cc-hint">
                        {channelLabel} · {paused ? 'Assistant paused' : 'Assistant active'}
                    </span>
                </div>
                <PageHead title={displayName} description={'Conversation with ' + displayName + ' on ' + channelLabel}>
                    <span className={'cc-pill ' + friendly.tone}>{friendly.label}</span>
                </PageHead>
                <Panel title="Customer details" description="Saved customer information from your customer records.">
                    <dl className="cc-detail">
                        <dt>Name</dt>
                        <dd>{customer?.name || 'Not saved yet'}</dd>
                        <dt>Channel</dt>
                        <dd>{channelLabel}</dd>
                        {customer_ref && (
                            <>
                                <dt>Customer reference</dt>
                                <dd>{customer_ref}</dd>
                            </>
                        )}
                        <dt>Stage</dt>
                        <dd>{stageLabel(customer?.stage)}</dd>
                        <dt>Assigned to</dt>
                        <dd>{customer?.assignee || 'Unassigned'}</dd>
                        {!!customer?.labels?.length && (
                            <>
                                <dt>Labels</dt>
                                <dd>{customer.labels.join(', ')}</dd>
                            </>
                        )}
                        {customer?.notes && (
                            <>
                                <dt>Notes</dt>
                                <dd>{customer.notes}</dd>
                            </>
                        )}
                        {customer?.since && (
                            <>
                                <dt>Customer since</dt>
                                <dd>{new Date(customer.since).toLocaleDateString()}</dd>
                            </>
                        )}
                    </dl>
                    <div className="cc-actions">
                        <a className="cc-btn secondary" href="/admin/crm">
                            Open Customers
                        </a>
                    </div>
                </Panel>
                {(status === 'failed' ||
                    status === 'delivery_rejected' ||
                    status === 'delivery_unknown' ||
                    status === 'unknown' ||
                    status === 'invalid') && (
                    <div className="cc-notice error" role="alert">
                        <strong>What happened: </strong>a message could not be confirmed as delivered.
                        <br />
                        <strong>What you can do next: </strong>check the original messaging channel before retrying. Do
                        not resend uncertain deliveries blindly.
                    </div>
                )}
                {status === 'human_pending' && (
                    <div className="cc-notice">
                        A customer is waiting for a team member. You can reply below or mark the conversation as
                        resolved.
                    </div>
                )}
                <section className="cc-conversation">
                    {turns.map((t) => (
                        <div className="cc-chat-turn" key={t.id}>
                            <div className="cc-chat-bubble cc-customer">
                                <small>Customer · {new Date(t.created_at).toLocaleString()}</small>
                                <p>{t.question}</p>
                                {t.remote_change && <p className="cc-hint">Updated on channel: {t.remote_change}</p>}
                                {t.media_kind && (
                                    <p className="cc-hint">
                                        {mediaLabel(t.media_kind)}
                                        {t.preview && (
                                            <a
                                                className="ml-2 underline"
                                                href={'/admin/messages/' + t.id + '/attachment'}
                                            >
                                                Download attachment
                                            </a>
                                        )}
                                    </p>
                                )}
                            </div>
                            {t.answer && (
                                <div className="cc-chat-bubble cc-assistant">
                                    <small>
                                        Assistant ·{' '}
                                        {t.status === 'sent' || t.status === 'confirmed'
                                            ? 'Delivered'
                                            : 'Delivery not confirmed'}
                                        {t.outgoing_change ? ' · ' + t.outgoing_change : ''}
                                    </small>
                                    <p>{t.answer}</p>
                                </div>
                            )}
                        </div>
                    ))}
                    {turns.length === 0 && <p className="cc-empty">No messages in this conversation yet.</p>}
                </section>

                {role !== 'viewer' && (
                    <Panel
                        title="Conversation controls"
                        description="Pause or resume the assistant, reply, or mark the request as resolved."
                    >
                        <div className="cc-actions" style={{ marginTop: 0 }}>
                            <button
                                type="button"
                                className="cc-btn"
                                onClick={() => control(paused ? 'resume' : 'pause')}
                            >
                                {paused ? 'Resume assistant' : 'Pause assistant'}
                            </button>
                        </div>
                        {status === 'human_pending' && (
                            <div className="cc-conversation-reply">
                                <label className="cc-field">
                                    Reply to customer
                                    <textarea
                                        rows={3}
                                        value={form.data.text}
                                        maxLength={2000}
                                        onChange={(e) => form.setData('text', e.target.value)}
                                        placeholder="Write a clear reply for the customer…"
                                    />
                                </label>
                                <div className="cc-actions">
                                    <button
                                        type="button"
                                        className="cc-btn"
                                        disabled={!form.data.text.trim()}
                                        onClick={() => control('manual_reply', form.data.text)}
                                    >
                                        Send reply
                                    </button>
                                    <button
                                        type="button"
                                        className="cc-btn secondary"
                                        onClick={() => control('dismiss')}
                                    >
                                        Mark as resolved
                                    </button>
                                </div>
                            </div>
                        )}
                        {status === 'delivery_unknown' && (
                            <div className="cc-conversation-reply">
                                <p className="cc-hint">
                                    Check the original messaging channel first. Marking this as reviewed does not resend
                                    the message.
                                </p>
                                <div className="cc-actions">
                                    <button
                                        type="button"
                                        className="cc-btn secondary"
                                        onClick={() => control('review_unknown', 'REVIEWED')}
                                    >
                                        I checked the channel — mark reviewed
                                    </button>
                                </div>
                            </div>
                        )}
                        {role === 'admin' && (
                            <div className="cc-actions">
                                <button
                                    type="button"
                                    className="cc-btn secondary"
                                    onClick={() => {
                                        if (window.confirm('Delete this conversation history? This cannot be undone.'))
                                            control('erase', 'ERASE');
                                    }}
                                >
                                    Delete conversation
                                </button>
                            </div>
                        )}
                    </Panel>
                )}

                {role !== 'viewer' && paused && can_media && (
                    <Panel
                        title="Send photo or file"
                        description="Maximum 4 MiB. If a send is uncertain, check the conversation before trying again."
                    >
                        <form
                            className="cc-grid"
                            onSubmit={(e) => {
                                e.preventDefault();
                                upload.post('/admin/messages/' + id + '/media', {
                                    forceFormData: true,
                                    onSuccess: () => {
                                        upload.setData({ file: null, kind: 'image', key: crypto.randomUUID() });
                                    },
                                });
                            }}
                        >
                            <label className="cc-field">
                                File type
                                <select
                                    value={upload.data.kind}
                                    onChange={(e) => upload.setData('kind', e.target.value)}
                                >
                                    {['image', 'audio', 'video'].map((k) => (
                                        <option key={k} value={k}>
                                            {mediaLabel(k)}
                                        </option>
                                    ))}
                                </select>
                            </label>
                            <label className="cc-field">
                                File
                                <input
                                    type="file"
                                    required
                                    onChange={(e) => upload.setData('file', e.target.files?.[0] ?? null)}
                                />
                            </label>
                            <div className="cc-actions" style={{ marginTop: 0, alignItems: 'end' }}>
                                <button className="cc-btn" disabled={upload.processing}>
                                    {upload.processing ? 'Sending…' : 'Send attachment'}
                                </button>
                            </div>
                        </form>
                    </Panel>
                )}
            </Workspace>
        );
    }

    return (
        <Workspace role={role} section="conversations" business={business}>
            <Head title={'ChiChi · Conversation #' + id} />
            <header className="flex justify-between gap-4">
                <a className="text-sm underline" href="/admin?section=conversations">
                    Back to inbox
                </a>
                <span className="text-sm">
                    {gateway} · {paused ? 'AI paused' : 'AI active'}
                </span>
            </header>
            <PageHead title={'Conversation #' + id} description="Customer messages and verified delivery history.">
                <Status value={status} />
            </PageHead>
            <section className="space-y-4 rounded-2xl border border-neutral-200 bg-white p-5">
                {turns.map((t) => (
                    <div key={t.id} className="space-y-2">
                        <div className="mr-10 rounded-2xl bg-neutral-100 p-4">
                            <p className="mb-2 text-xs text-neutral-500">
                                <a href={'/admin/messages/' + t.id}>#{t.id}</a> · {t.status} ·{' '}
                                {new Date(t.created_at).toLocaleString()}
                            </p>
                            <p className="whitespace-pre-wrap break-words text-sm">{t.question}</p>
                            {t.remote_change && <p className="text-xs text-neutral-500">Remote: {t.remote_change}</p>}
                            {t.media_kind && (
                                <p className="mt-2 text-xs">
                                    {t.media_kind}
                                    {t.preview && (
                                        <a className="ml-2 underline" href={'/admin/messages/' + t.id + '/attachment'}>
                                            Download attachment
                                        </a>
                                    )}
                                </p>
                            )}
                        </div>
                        {t.agent_trace && t.agent_trace.length > 0 && (
                            <details className="text-xs text-neutral-600">
                                <summary>AI execution trace</summary>
                                {t.agent_trace.map((step, i) => (
                                    <p key={i}>
                                        {step.agent} · {step.provider}/{step.model} · {step.tool} · {step.duration_ms}{' '}
                                        ms
                                    </p>
                                ))}
                            </details>
                        )}
                        {t.answer && (
                            <div className="ml-10 rounded-2xl bg-neutral-900 p-4 text-white">
                                <p className="mb-2 text-xs text-neutral-300">
                                    {t.status === 'sent' ? 'Confirmed reply' : 'Prepared or unconfirmed reply'}
                                    {t.receipt ? ' · ' + t.receipt : ''}
                                    {t.outgoing_change ? ' · ' + t.outgoing_change : ''}
                                </p>
                                <p className="whitespace-pre-wrap break-words text-sm">{t.answer}</p>
                            </div>
                        )}
                    </div>
                ))}
            </section>
            {role !== 'viewer' && (
                <section className="mt-4 rounded-2xl border border-neutral-200 bg-white p-5">
                    <h2 className="font-semibold">Operator control</h2>
                    <p className="my-2 text-sm text-neutral-500">
                        Unknown deliveries must be inspected in the original gateway. Reviewing does not mark them sent
                        or resend them. Local erasure retains the deduplication key.
                    </p>
                    <form
                        className="grid gap-3"
                        onSubmit={(e) => {
                            e.preventDefault();
                            form.post('/admin/messages/' + id + '/control', { onSuccess: () => form.reset('text') });
                        }}
                    >
                        <select
                            className="rounded-lg border border-neutral-300 p-2"
                            value={form.data.action}
                            onChange={(e) => form.setData('action', e.target.value)}
                        >
                            {actions.map((a) => (
                                <option key={a}>{a}</option>
                            ))}
                        </select>
                        {['manual_reply', 'review_unknown', 'erase'].includes(form.data.action) && (
                            <textarea
                                className="rounded-lg border border-neutral-300 p-3"
                                value={form.data.text}
                                onChange={(e) => form.setData('text', e.target.value)}
                                placeholder={
                                    form.data.action === 'erase'
                                        ? 'Type ERASE'
                                        : form.data.action === 'review_unknown'
                                          ? 'Type REVIEWED after verification'
                                          : 'Type manual reply'
                                }
                                required
                                maxLength={2000}
                            />
                        )}
                        <button className="rounded-lg bg-neutral-900 p-2 text-white" disabled={form.processing}>
                            Apply
                        </button>
                    </form>
                </section>
            )}
            {role !== 'viewer' && paused && can_media && (
                <section className="mt-4 rounded-2xl border border-neutral-200 bg-white p-5">
                    <h2 className="font-semibold">Send attachment</h2>
                    <p className="text-sm text-neutral-500">Max 4 MiB. Uncertain sends are not retried.</p>
                    <form
                        className="mt-3 grid gap-3"
                        onSubmit={(e) => {
                            e.preventDefault();
                            upload.post('/admin/messages/' + id + '/media', {
                                forceFormData: true,
                                onSuccess: () => {
                                    upload.setData({ file: null, kind: 'image', key: crypto.randomUUID() });
                                },
                            });
                        }}
                    >
                        <select value={upload.data.kind} onChange={(e) => upload.setData('kind', e.target.value)}>
                            {['image', 'audio', 'video'].map((k) => (
                                <option key={k}>{k}</option>
                            ))}
                        </select>
                        <input
                            type="file"
                            required
                            onChange={(e) => upload.setData('file', e.target.files?.[0] ?? null)}
                        />
                        <button className="rounded-lg bg-neutral-900 p-2 text-white" disabled={upload.processing}>
                            Send attachment
                        </button>
                    </form>
                </section>
            )}
            {role !== 'viewer' && can_action && (
                <section className="mt-4 rounded-2xl border border-neutral-200 bg-white p-5">
                    <h2 className="font-semibold">Gateway actions</h2>
                    <form
                        className="grid gap-2"
                        onSubmit={(e) => {
                            e.preventDefault();
                            op.post('/admin/messages/' + id + '/action');
                        }}
                    >
                        <select value={op.data.action} onChange={(e) => op.setData('action', e.target.value)}>
                            {['read', 'reaction', 'typing'].map((k) => (
                                <option key={k}>{k}</option>
                            ))}
                        </select>
                        <input
                            value={op.data.value}
                            onChange={(e) => op.setData('value', e.target.value)}
                            placeholder="Reaction or start/stop"
                        />
                        <button disabled={op.processing}>Apply</button>
                    </form>
                </section>
            )}
            {(operator_media ?? []).length > 0 && (
                <section className="mt-4 rounded-2xl border border-neutral-200 bg-white p-5">
                    <h2 className="font-semibold">Attachment deliveries</h2>
                    {operator_media.map((m) => (
                        <div className="flex justify-between py-2 text-sm" key={m.id}>
                            <span>
                                {m.kind} · {m.status}
                            </span>
                            {role !== 'viewer' && m.status === 'delivery_unknown' && (
                                <button
                                    onClick={() => {
                                        if (window.confirm('Have you checked the original gateway?'))
                                            router.post('/admin/messages/' + id + '/action', {
                                                action: 'review_media',
                                                key: m.id,
                                                value: 'REVIEWED',
                                            });
                                    }}
                                >
                                    Mark reviewed
                                </button>
                            )}
                        </div>
                    ))}
                </section>
            )}
        </Workspace>
    );
}
