import { Link } from '@inertiajs/react';
import { useEffect, useState } from 'react';
import { friendlyError } from '../lib/errors';
import { channelName } from '../lib/labels';
import ErrorNotice from './ErrorNotice';
import KnowledgeDocs from './KnowledgeDocs';
import { Empty, Panel } from './Workspace';

export type SimpleAgent = {
    id: string;
    name: string;
    description: string;
    instructions: string;
    model: string;
    provider?: string;
    key?: string;
    has_key?: boolean;
    clear_key?: boolean;
    commerce: boolean;
    restrict_tools?: boolean;
    tools?: string[];
    custom_tools?: string[];
    retrieval?: string;
    human_handoff?: boolean;
    parallel_advice?: boolean;
    documents: string[];
    delegates: string[];
    provider_id?: string;
    route_id?: string;
};

export type SimpleStudio = {
    default: string;
    gateways: Record<string, string>;
    agents: SimpleAgent[];
    max_calls?: number;
    max_depth?: number;
    sticky?: boolean;
};

type Doc = { id: string; title: string; chunk_count?: number | null };
type Trace = { agent: string; provider: string; model: string; tool: string; duration_ms: number };
type PlayResult = { status: string; answer: string; trace: Trace[] };
type Turn = { customer: string; assistant: string };

type Props = {
    studio: SimpleStudio;
    selected: string;
    onSelect: (id: string) => void;
    agent?: SimpleAgent;
    onUpdate: (patch: Partial<SimpleAgent>) => void;
    onSetDefault: (id: string) => void;
    onRouteChannel: (gateway: string, agentId: string) => void;
    onSave: () => void;
    busy: boolean;
    result?: string;
    gateways: string[];
    documents: Doc[];
    indexProgress?: Record<string, number>;
    embeddingReady?: boolean;
};

const personalities = [
    {
        id: 'friendly',
        label: 'Friendly and helpful',
        text: 'Be warm, friendly and helpful while staying clear and accurate.',
    },
    {
        id: 'professional',
        label: 'Professional and concise',
        text: 'Be professional, concise and precise in every reply.',
    },
    {
        id: 'casual',
        label: 'Casual and conversational',
        text: 'Be casual and conversational while remaining respectful and accurate.',
    },
    { id: 'formal', label: 'Formal', text: 'Be formal, polite and structured in every reply.' },
];

const capabilityDefs = [
    {
        key: 'recommend_products',
        label: 'Recommend products and services',
        help: 'Search your published products and services when customers ask for suggestions.',
    },
    {
        key: 'explain_products',
        label: 'Explain product details',
        help: 'Look up prices, stock, categories and descriptions from your catalog.',
    },
    {
        key: 'customer_info',
        label: 'Check customer or order information',
        help: 'Help customers check their own order, booking or request status.',
    },
    {
        key: 'bookings',
        label: 'Assist with bookings and requests',
        help: 'Collect booking or order details and prepare a request for your team to confirm.',
    },
    {
        key: 'escalate',
        label: 'Transfer to a team member',
        help: 'Let the assistant ask for a person when a request is unclear or sensitive.',
    },
] as const;

function csrfHeaders(): Record<string, string> {
    const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
    return {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
        'X-XSRF-TOKEN': decodeURIComponent(cookie?.slice(11) ?? ''),
    };
}

function hasAnyTools(agent: SimpleAgent, keys: string[]) {
    if (!agent.commerce) return false;
    if (!agent.restrict_tools) return true;
    return keys.some((k) => (agent.tools ?? []).includes(k));
}

export default function SimpleAssistant({
    studio,
    selected,
    onSelect,
    agent,
    onUpdate,
    onSetDefault,
    onRouteChannel,
    onSave,
    busy,
    result,
    gateways,
    documents,
    indexProgress = {},
    embeddingReady = false,
}: Props) {
    const [question, setQuestion] = useState('');
    const [turns, setTurns] = useState<Turn[]>([]);
    const [play, setPlay] = useState<PlayResult | null>(null);
    const [playing, setPlaying] = useState(false);
    const [testError, setTestError] = useState('');
    const [testAgent, setTestAgent] = useState(agent?.id ?? studio.default ?? '');
    const [playSession] = useState(
        () =>
            'simple-test-' +
            (typeof crypto.randomUUID === 'function'
                ? crypto.randomUUID()
                : Math.random().toString(36).slice(2) + Date.now().toString(36)),
    );
    useEffect(() => {
        if (testAgent && studio.agents.some((x) => x.id === testAgent)) return;
        setTestAgent(agent?.id ?? studio.default ?? studio.agents[0]?.id ?? '');
    }, [agent?.id, studio.default, studio.agents, testAgent]);

    const a = agent;
    const activeDefault = !!a && studio.default === a.id;
    const enabledChannels = gateways.filter((id) => (studio.gateways[id] ?? studio.default) === a?.id);

    function toggleCapability(key: (typeof capabilityDefs)[number]['key'], enabled: boolean) {
        if (!a) return;
        const caps: Record<string, boolean> = {
            recommend_products: hasAnyTools(a, ['search_offerings', 'catalog_overview']),
            explain_products: hasAnyTools(a, ['get_offering_details', 'filter_offerings', 'count_offerings']),
            customer_info: hasAnyTools(a, ['lookup_customer_status']),
            bookings: hasAnyTools(a, ['prepare_business_request']),
            escalate: !!a.human_handoff,
        };
        caps[key] = enabled;
        const tools = new Set<string>();
        if (caps.recommend_products)
            ['catalog_overview', 'search_offerings', 'get_knowledge'].forEach((t) => tools.add(t));
        if (caps.explain_products)
            [
                'catalog_overview',
                'search_offerings',
                'get_offering_details',
                'filter_offerings',
                'count_offerings',
                'find_similar_offerings',
                'get_knowledge',
            ].forEach((t) => tools.add(t));
        if (caps.customer_info) ['lookup_customer_status', 'get_knowledge'].forEach((t) => tools.add(t));
        if (caps.bookings)
            ['prepare_business_request', 'get_knowledge', 'lookup_customer_status'].forEach((t) => tools.add(t));
        const commerce = tools.size > 0;
        onUpdate({
            commerce,
            restrict_tools: commerce,
            tools: [...tools],
            human_handoff: caps.escalate,
        });
    }

    async function runTest() {
        if (!question.trim() || playing) return;
        setPlaying(true);
        setPlay(null);
        setTestError('');
        try {
            const res = await fetch('/admin/agents/playground', {
                method: 'POST',
                credentials: 'same-origin',
                headers: csrfHeaders(),
                body: JSON.stringify({
                    agent_id: testAgent,
                    question,
                    history: turns.slice(-6),
                    conversation_id: playSession,
                }),
            });
            if (!res.ok) throw new Error('Playground request failed (' + res.status + ').');
            const value = (await res.json()) as PlayResult;
            setPlay(value);
            if (value.status === 'ok') {
                setTurns((old) => [...old, { customer: question, assistant: value.answer }].slice(-6));
                setQuestion('');
            }
        } catch (e) {
            setTestError(friendlyError(e instanceof Error ? e.message : ''));
        } finally {
            setPlaying(false);
        }
    }

    if (!a) {
        return (
            <Panel title="My Assistant" description="Choose an assistant to get started.">
                <Empty>
                    No assistant selected. Choose an assistant from the list or switch to Advanced Mode to create one.
                </Empty>
            </Panel>
        );
    }

    const ready = (doc: Doc) =>
        doc.chunk_count != null && doc.chunk_count > 0 && (indexProgress[doc.id] ?? 0) >= doc.chunk_count;

    return (
        <>
            <Panel
                title="My Assistant"
                description="This is the assistant customers talk to. Save changes after editing."
            >
                <div className="cc-grid">
                    <label className="cc-field">
                        Choose assistant
                        <select value={selected} onChange={(e) => onSelect(e.target.value)}>
                            {studio.agents.map((x) => (
                                <option key={x.id} value={x.id}>
                                    {x.name}
                                </option>
                            ))}
                        </select>
                    </label>
                    <label className="cc-field">
                        Assistant name
                        <input value={a.name} maxLength={100} onChange={(e) => onUpdate({ name: e.target.value })} />
                    </label>
                </div>
                <div className="cc-assistant-status">
                    <span className={'cc-pill cc-plain ' + (activeDefault ? 'good' : '')}>
                        {activeDefault ? 'Used for customer conversations' : 'Not the default assistant'}
                    </span>
                    <span className="cc-hint">
                        {enabledChannels.length > 0
                            ? 'Connected to: ' + enabledChannels.map((id) => channelName(id)).join(', ')
                            : gateways.length === 0
                              ? 'No messaging channel connected yet.'
                              : 'Uses your main assistant for all channels.'}
                    </span>
                </div>
                <label className="cc-check">
                    <input
                        type="checkbox"
                        checked={activeDefault}
                        onChange={(e) => onSetDefault(e.target.checked ? a.id : '')}
                    />
                    <span>Use this assistant for customer conversations</span>
                </label>
                {gateways.length > 0 && (
                    <>
                        <h3 className="cc-subhead">Which assistant handles each channel</h3>
                        <div className="cc-grid">
                            {gateways.map((gateway) => (
                                <label className="cc-field" key={gateway}>
                                    Assistant for {channelName(gateway)}
                                    <select
                                        value={studio.gateways[gateway] ?? ''}
                                        onChange={(e) => onRouteChannel(gateway, e.target.value)}
                                    >
                                        <option value="">Use my main assistant</option>
                                        {studio.agents.map((x) => (
                                            <option key={x.id} value={x.id}>
                                                {x.name}
                                            </option>
                                        ))}
                                    </select>
                                </label>
                            ))}
                        </div>
                    </>
                )}
                <div className="cc-actions">
                    <button type="button" className="cc-btn secondary" onClick={onSave} disabled={busy}>
                        {busy ? 'Saving…' : 'Save changes'}
                    </button>
                    <Link href="/admin?section=gateways" className="cc-btn secondary">
                        Manage channels
                    </Link>
                </div>
                {result && (
                    <p role="status" className="cc-notice">
                        Assistant saved.
                    </p>
                )}
            </Panel>

            <Panel
                title="Assistant personality"
                description="Choose how your assistant talks to customers. You can add your own instructions in plain language."
            >
                <div className="cc-personality-grid">
                    {personalities.map((p) => (
                        <button
                            key={p.id}
                            type="button"
                            className={'cc-personality' + (a.instructions.startsWith(p.text) ? ' cc-active' : '')}
                            onClick={() => {
                                const rest = personalities.reduce(
                                    (text, x) => text.replace(x.text, '').trim(),
                                    a.instructions,
                                );
                                onUpdate({ instructions: (p.text + (rest ? ' ' + rest : '')).slice(0, 4000) });
                            }}
                        >
                            {p.label}
                        </button>
                    ))}
                </div>
                <label className="cc-field">
                    What should your assistant know or do?
                    <textarea
                        rows={5}
                        maxLength={4000}
                        value={a.instructions}
                        onChange={(e) => onUpdate({ instructions: e.target.value })}
                        placeholder="Example: Always greet customers warmly. Ask for the order number when checking an order."
                    />
                </label>
                <p className="cc-hint">
                    Write normal instructions. Your assistant uses these together with your products and business
                    knowledge. Technical settings remain available in Advanced Mode.
                </p>
            </Panel>

            <Panel
                title="What can the assistant do?"
                description="Turn on the tasks your assistant should handle. Unsupported actions are never shown as available."
            >
                <div className="cc-check-list">
                    <label className="cc-check">
                        <input type="checkbox" checked disabled />
                        <span>
                            Answer customer questions
                            <span className="cc-check-note"> — always available using your business knowledge</span>
                        </span>
                    </label>
                    {capabilityDefs.map((cap) => {
                        const checked =
                            cap.key === 'escalate'
                                ? !!a.human_handoff
                                : cap.key === 'recommend_products'
                                  ? hasAnyTools(a, ['search_offerings', 'catalog_overview'])
                                  : cap.key === 'explain_products'
                                    ? hasAnyTools(a, ['get_offering_details', 'filter_offerings', 'count_offerings'])
                                    : cap.key === 'customer_info'
                                      ? hasAnyTools(a, ['lookup_customer_status'])
                                      : hasAnyTools(a, ['prepare_business_request']);
                        return (
                            <label className="cc-check" key={cap.key}>
                                <input
                                    type="checkbox"
                                    checked={checked}
                                    onChange={(e) => toggleCapability(cap.key, e.target.checked)}
                                />
                                <span>
                                    {cap.label}
                                    <span className="cc-check-note"> — {cap.help}</span>
                                </span>
                            </label>
                        );
                    })}
                </div>
            </Panel>

            <Panel
                title="Business knowledge"
                description="Choose which documents your assistant can use. Documents can be used after they are prepared."
            >
                {documents.length === 0 ? (
                    <Empty>
                        No documents yet. Add business documents below or in Business Knowledge so your assistant can
                        answer accurately.
                    </Empty>
                ) : (
                    <div className="cc-check-list">
                        {documents.map((doc) => (
                            <label className="cc-check" key={doc.id}>
                                <input
                                    type="checkbox"
                                    checked={a.documents.includes(doc.id)}
                                    disabled={!a.documents.includes(doc.id) && a.documents.length >= 8}
                                    onChange={(e) =>
                                        onUpdate({
                                            documents: e.target.checked
                                                ? [...a.documents, doc.id]
                                                : a.documents.filter((id) => id !== doc.id),
                                        })
                                    }
                                />
                                <span>
                                    {doc.title}
                                    <span className="cc-check-note">
                                        {' '}
                                        —{' '}
                                        {ready(doc)
                                            ? 'Ready for your assistant'
                                            : embeddingReady
                                              ? 'Not ready yet — prepare it first'
                                              : 'Uploaded — preparation unavailable'}
                                    </span>
                                </span>
                            </label>
                        ))}
                    </div>
                )}
                <div className="cc-actions">
                    <Link href="/admin?section=knowledge" className="cc-btn secondary">
                        Open Business Knowledge
                    </Link>
                </div>
            </Panel>

            <KnowledgeDocs
                documents={documents}
                indexProgress={indexProgress}
                embeddingReady={embeddingReady}
                returnTo="agents"
                title="Add business documents"
                description="Upload PDF, Word, Markdown or text files. After saving the assistant, prepare the document so it can be used."
            />

            <Panel
                title="Test your assistant"
                description="Try a real conversation. Testing uses your AI service and may use some AI usage, but never sends customer messages."
            >
                <label className="cc-field">
                    Test with
                    <select value={testAgent} onChange={(e) => setTestAgent(e.target.value)}>
                        <option value="">Default assistant</option>
                        {studio.agents.map((x) => (
                            <option key={x.id} value={x.id}>
                                {x.name}
                            </option>
                        ))}
                    </select>
                </label>
                <div className="cc-chat">
                    {turns.length === 0 && !play && (
                        <div className="cc-empty">
                            Try a customer question, for example: "Do you have products under Rp100.000?"
                        </div>
                    )}
                    {turns.map((turn, index) => (
                        <div className="cc-chat-turn" key={index}>
                            <div className="cc-chat-bubble cc-customer">
                                <small>Customer</small>
                                <p>{turn.customer}</p>
                            </div>
                            <div className="cc-chat-bubble cc-assistant">
                                <small>Assistant</small>
                                <p>{turn.assistant}</p>
                            </div>
                        </div>
                    ))}
                    {play && play.status !== 'ok' && (
                        <div className="cc-notice error" role="alert">
                            {play.status === 'human_handoff'
                                ? 'The assistant asked for a team member. This is a simulation only.'
                                : 'The assistant could not reply. Check your AI service connection and try again.'}
                        </div>
                    )}
                </div>
                <label className="cc-field">
                    Customer message
                    <textarea
                        rows={3}
                        maxLength={4000}
                        value={question}
                        onChange={(e) => setQuestion(e.target.value)}
                        placeholder="Type a question a customer might ask…"
                    />
                </label>
                {testError && (
                    <ErrorNotice title="The test message could not be completed." detail={testError} next="" />
                )}
                <div className="cc-actions">
                    <button
                        type="button"
                        className="cc-btn"
                        disabled={playing || !question.trim()}
                        onClick={() => void runTest()}
                    >
                        {playing ? 'Testing…' : 'Send test message'}
                    </button>
                    <button
                        type="button"
                        className="cc-btn secondary"
                        disabled={playing}
                        onClick={() => {
                            setTurns([]);
                            setPlay(null);
                            setQuestion('');
                            setTestError('');
                        }}
                    >
                        Start over
                    </button>
                </div>
                <p className="cc-hint">Save your changes before testing so the latest configuration is used.</p>
            </Panel>
        </>
    );
}
