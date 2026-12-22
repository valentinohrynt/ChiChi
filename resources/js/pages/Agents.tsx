import { Head, router } from '@inertiajs/react';
import { useState } from 'react';
import ErrorNotice from '../components/ErrorNotice';
import { Workspace, PageHead, Panel, Empty } from '../components/Workspace';
import SimpleAssistant from '../components/SimpleAssistant';
import { useUiMode } from '../lib/uiMode';
type Agent = {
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
type Studio = {
    default: string;
    gateways: Record<string, string>;
    agents: Agent[];
    max_calls?: number;
    max_depth?: number;
    sticky?: boolean;
};
type AgentTemplate = { id: string; name: string; description: string; category: string; profile: Agent };
type Doc = { id: string; title: string; chunk_count?: number | null };
type Trace = {
    agent: string;
    provider: string;
    model: string;
    tool: string;
    duration_ms: number;
    runtime?: string;
    provider_id?: string;
    fallback?: boolean;
    attempt?: number;
    status?: string;
    error?: string;
    input_tokens?: number;
    output_tokens?: number;
    cost_microusd?: number;
};
type PlayResult = { status: string; answer: string; trace: Trace[] };
type Turn = { customer: string; assistant: string };
type Props = {
    agent_templates?: AgentTemplate[];
    business?: string;
    custom_tools?: { id: string; description: string; enabled: boolean }[];
    role: string;
    studio: Studio;
    revision: string;
    documents: Doc[];
    gateways: string[];
    result: string;
    error?: string;
    revisions?: { revision: string; created_at: string }[];
    embedding_ready?: boolean;
    index_progress?: Record<string, number>;
    features?: { unified_provider_enabled?: boolean; model_fallback_enabled?: boolean };
    provider_configs?: { id: string; display_name: string; type: string; model: string; enabled: boolean }[];
    model_routes?: { id: string; primary: string; fallbacks?: string[] }[];
};
const commerceTools = [
    'welcome_customer',
    'catalog_overview',
    'search_offerings',
    'get_knowledge',
    'get_offering_details',
    'filter_offerings',
    'count_offerings',
    'find_similar_offerings',
    'prepare_business_request',
    'lookup_customer_status',
];
export default function Agents(p: Props) {
    const [s, setS] = useState<Studio>(() => ({
        sticky: p.studio.sticky ?? false,
        max_calls: p.studio.max_calls ?? 5,
        max_depth: p.studio.max_depth ?? 2,
        default: p.studio.default ?? '',
        gateways: p.studio.gateways ?? {},
        agents: (p.studio.agents ?? []).map((a) => ({
            ...a,
            documents: a.documents ?? [],
            delegates: a.delegates ?? [],
        })),
    }));
    const [selected, setSelected] = useState(s.agents[0]?.id ?? '');
    const [templateId, setTemplateId] = useState('');
    const [title, setTitle] = useState('');
    const [body, setBody] = useState('');
    const [file, setFile] = useState<File | null>(null);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [question, setQuestion] = useState('');
    const [playAgent, setPlayAgent] = useState('');
    const [turns, setTurns] = useState<Turn[]>([]);
    const [play, setPlay] = useState<PlayResult | null>(null);
    const [playing, setPlaying] = useState(false);
    const [playSession] = useState(
        () =>
            'playground-' +
            (typeof crypto.randomUUID === 'function'
                ? crypto.randomUUID()
                : Math.random().toString(36).slice(2) + Date.now().toString(36)),
    );
    const a = s.agents.find((x) => x.id === selected),
        docs = p.documents ?? [],
        availableTemplates = (p.agent_templates ?? []).filter((t) => !s.agents.some((x) => x.id === t.id));
    function update(v: Partial<Agent>) {
        setS((old) => ({ ...old, agents: old.agents.map((x) => (x.id === selected ? { ...x, ...v } : x)) }));
    }
    function add() {
        if (s.agents.length >= 32) return;
        const id =
            'agent-' +
            (typeof crypto.randomUUID === 'function'
                ? crypto.randomUUID()
                : Array.from(crypto.getRandomValues(new Uint8Array(16)), (n) => n.toString(16).padStart(2, '0')).join(
                      '',
                  ));
        setS((old) => ({
            ...old,
            agents: [
                ...old.agents,
                {
                    id,
                    name: 'New agent',
                    description: '',
                    instructions: '',
                    model: '',
                    commerce: false,
                    documents: [],
                    delegates: [],
                },
            ],
        }));
        setSelected(id);
    }
    function addFromTemplate() {
        const t = (p.agent_templates ?? []).find((x) => x.id === templateId);
        if (!t || s.agents.length >= 32) return;
        if (s.agents.some((x) => x.id === t.id)) {
            setSelected(t.id);
            setTemplateId('');
            return;
        }
        const prof = t.profile;
        setS((old) => ({
            ...old,
            agents: [
                ...old.agents,
                {
                    ...prof,
                    documents: [...(prof.documents ?? [])],
                    delegates: [...(prof.delegates ?? [])],
                    tools: [...(prof.tools ?? [])],
                    custom_tools: [...(prof.custom_tools ?? [])],
                    key: '',
                    has_key: false,
                    clear_key: false,
                },
            ],
        }));
        setSelected(t.id);
        setTemplateId('');
    }
    function remove() {
        if (!a || !window.confirm('Remove this agent? Save to apply.')) return;
        setS((old) => ({
            ...old,
            default: old.default === a.id ? '' : old.default,
            gateways: Object.fromEntries(Object.entries(old.gateways).filter(([, v]) => v !== a.id)),
            agents: old.agents
                .filter((x) => x.id !== a.id)
                .map((x) => ({ ...x, delegates: x.delegates.filter((v) => v !== a.id) })),
        }));
        setSelected('');
    }
    function save() {
        router.post(
            '/admin/agents',
            { snapshot: JSON.stringify(s), revision: p.revision },
            { preserveState: false, onStart: () => setBusy(true), onFinish: () => setBusy(false) },
        );
    }
    async function upload() {
        setError('');
        if (!title.trim() || (!file && !body.trim())) {
            setError('Enter a title and choose a file or paste text.');
            return;
        }
        if (file && file.size > 8 * 1024 * 1024) {
            setError('File exceeds 8 MiB.');
            return;
        }
        setBusy(true);
        try {
            let data = '';
            if (file) {
                const bytes = new Uint8Array(await file.arrayBuffer());
                for (let i = 0; i < bytes.length; i += 8192)
                    data += String.fromCharCode(...bytes.subarray(i, i + 8192));
                data = btoa(data);
            }
            router.post(
                '/admin/agents/documents',
                { action: 'upload', title, text: body, filename: file?.name ?? '', data },
                { preserveState: false, onFinish: () => setBusy(false) },
            );
        } catch {
            setError('Unable to read file.');
            setBusy(false);
        }
    }
    async function runPlay() {
        if (!question.trim() || playing) return;
        setPlaying(true);
        setPlay(null);
        setError('');
        try {
            const res = await fetch('/admin/agents/playground', {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                    'X-Requested-With': 'XMLHttpRequest',
                    'X-XSRF-TOKEN': decodeURIComponent(
                        document.cookie
                            .split('; ')
                            .find((x) => x.startsWith('XSRF-TOKEN='))
                            ?.slice(11) ?? '',
                    ),
                },
                body: JSON.stringify({
                    agent_id: playAgent,
                    question,
                    history: turns.slice(-6),
                    conversation_id: playSession,
                }),
            });
            if (!res.ok) throw new Error('Playground request failed (' + res.status + ').');
            const v = (await res.json()) as PlayResult;
            setPlay(v);
            if (v.status === 'ok') {
                setTurns((old) => [...old, { customer: question, assistant: v.answer }].slice(-6));
                setQuestion('');
            }
        } catch (e) {
            setError(e instanceof Error ? e.message : 'Playground failed');
        } finally {
            setPlaying(false);
        }
    }
    const mode = useUiMode(p.role);
    const selectAgent = (v: string, change: (v: string) => void) => (
        <select value={v} onChange={(e) => change(e.target.value)}>
            <option value="">Legacy commerce assistant</option>
            {s.agents.map((x) => (
                <option key={x.id} value={x.id}>
                    {x.name}
                </option>
            ))}
        </select>
    );
    if (mode === 'simple') {
        return (
            <Workspace role={p.role} section="agents" business={p.business}>
                <Head title="ChiChi · AI Assistant" />
                <PageHead
                    title="AI Assistant"
                    description="Choose how your assistant talks to customers, what it can help with, and test it before going live."
                >
                    <button className="cc-btn" disabled={busy} onClick={save}>
                        {busy ? 'Saving…' : 'Save changes'}
                    </button>
                </PageHead>
                {p.result === 'failed' && <ErrorNotice message={p.error} title="We couldn't save the assistant." />}
                {p.result && p.result !== 'failed' && (
                    <p role="status" className="cc-notice">
                        {p.result === 'uploaded'
                            ? 'Document uploaded.'
                            : p.result === 'indexed'
                              ? 'Document prepared for your assistant.'
                              : p.result === 'deleted'
                                ? 'Document removed.'
                                : 'Assistant saved.'}
                    </p>
                )}
                <SimpleAssistant
                    studio={s}
                    selected={selected}
                    onSelect={setSelected}
                    agent={a}
                    onUpdate={update}
                    onSetDefault={(id) => setS((old) => ({ ...old, default: id }))}
                    onRouteChannel={(gateway, agentId) =>
                        setS((old) => {
                            const next = { ...old.gateways };
                            if (agentId) next[gateway] = agentId;
                            else delete next[gateway];
                            return { ...old, gateways: next };
                        })
                    }
                    onSave={save}
                    busy={busy}
                    result={p.result === 'saved' ? p.result : ''}
                    gateways={p.gateways}
                    documents={docs}
                    indexProgress={p.index_progress}
                    embeddingReady={p.embedding_ready}
                />
            </Workspace>
        );
    }
    return (
        <Workspace role={p.role} section="agents" business={p.business}>
            <Head title="ChiChi · AI Agent Studio" />
            <PageHead
                title="AI Agent Studio"
                description="Build independent agents, route channels, and attach approved documents."
            >
                <button className="cc-btn" disabled={busy} onClick={save}>
                    Save configuration
                </button>
            </PageHead>
            {p.result === 'failed' && <ErrorNotice message={p.error} title="We couldn't save the assistant." />}
            {p.result && p.result !== 'failed' && <p role="status">Studio: {p.result}</p>}
            <Panel
                title="Agents"
                description="Up to 32 agents. Built-in starter profiles are included; changes are drafts until saved."
            >
                <div className="cc-actions" style={{ marginTop: 0, marginBottom: 12 }}>
                    <button className="cc-btn" onClick={add} disabled={s.agents.length >= 32}>
                        Add blank agent
                    </button>
                </div>
                {availableTemplates.length > 0 ? (
                    <div className="cc-grid" style={{ marginBottom: 12 }}>
                        <label className="cc-field">
                            Start from a built-in template
                            <select value={templateId} onChange={(e) => setTemplateId(e.target.value)}>
                                <option value="">Choose a template</option>
                                {availableTemplates.map((t) => (
                                    <option key={t.id} value={t.id}>
                                        {t.name} · {t.category}
                                    </option>
                                ))}
                            </select>
                        </label>
                        <div style={{ display: 'flex', alignItems: 'end' }}>
                            <button
                                className="cc-btn secondary"
                                onClick={addFromTemplate}
                                disabled={!templateId || s.agents.length >= 32}
                            >
                                Add built-in agent
                            </button>
                        </div>
                    </div>
                ) : (
                    <p className="cc-hint">
                        All built-in agent templates are already added. Edit them below or remove one to re-add it
                        later.
                    </p>
                )}
                <label className="cc-field">
                    Select agent
                    <select value={selected} onChange={(e) => setSelected(e.target.value)}>
                        <option value="">Choose an agent</option>
                        {s.agents.map((x) => (
                            <option key={x.id} value={x.id}>
                                {x.name}
                            </option>
                        ))}
                    </select>
                </label>
                {!a ? (
                    <Empty>No agent selected. The legacy assistant remains available.</Empty>
                ) : (
                    <>
                        <label className="cc-field">
                            Name
                            <input value={a.name} maxLength={100} onChange={(e) => update({ name: e.target.value })} />
                        </label>
                        <p className="cc-hint">
                            Agent ID for workflows: <code>{a.id}</code>
                        </p>
                        <label className="cc-field">
                            Specialization / routing description
                            <input
                                value={a.description}
                                maxLength={500}
                                onChange={(e) => update({ description: e.target.value })}
                            />
                        </label>
                        <label className="cc-field">
                            System instructions
                            <textarea
                                rows={8}
                                maxLength={4000}
                                value={a.instructions}
                                onChange={(e) => update({ instructions: e.target.value })}
                            />
                        </label>
                        <p className="cc-hint">
                            All agents execute through Google ADK for Go. Model provider, model route and credentials
                            remain configurable below.
                        </p>
                        {p.features?.unified_provider_enabled && (
                            <div className="cc-grid">
                                <label className="cc-field">
                                    Registered provider
                                    <select
                                        value={a.provider_id ?? ''}
                                        disabled={!!a.route_id}
                                        onChange={(e) =>
                                            update({
                                                provider_id: e.target.value,
                                                route_id: '',
                                                provider: '',
                                                key: '',
                                                has_key: false,
                                                clear_key: true,
                                                model: '',
                                            })
                                        }
                                    >
                                        <option value="">Legacy/global provider configuration</option>
                                        {(p.provider_configs ?? [])
                                            .filter((x) => x.enabled)
                                            .map((x) => (
                                                <option key={x.id} value={x.id}>
                                                    {x.display_name} - {x.type}/{x.model}
                                                </option>
                                            ))}
                                    </select>
                                </label>
                                <label className="cc-field">
                                    Model route
                                    <select
                                        value={a.route_id ?? ''}
                                        disabled={!!a.provider_id}
                                        onChange={(e) =>
                                            update({
                                                route_id: e.target.value,
                                                provider_id: '',
                                                provider: '',
                                                key: '',
                                                has_key: false,
                                                clear_key: true,
                                                model: '',
                                            })
                                        }
                                    >
                                        <option value="">No route</option>
                                        {(p.model_routes ?? []).map((x) => (
                                            <option key={x.id} value={x.id}>
                                                {x.id} - {x.primary}
                                                {x.fallbacks?.length ? ' + ' + x.fallbacks.length + ' fallback(s)' : ''}
                                            </option>
                                        ))}
                                    </select>
                                </label>
                            </div>
                        )}
                        {p.features?.unified_provider_enabled && (
                            <p className="cc-hint">
                                Registered providers and routes use encrypted credentials stored in Providers. Safe
                                fallback is controlled by the model fallback flag.
                            </p>
                        )}
                        {!a.provider_id && !a.route_id && (
                            <>
                                <label className="cc-field">
                                    Provider
                                    <select
                                        value={a.provider ?? ''}
                                        onChange={(e) =>
                                            update({
                                                provider: e.target.value,
                                                key: '',
                                                has_key: false,
                                                clear_key: true,
                                                model: '',
                                            })
                                        }
                                    >
                                        <option value="">Inherit global provider</option>
                                        <option value="openai">OpenAI</option>
                                        <option value="gemini">Gemini</option>
                                        <option value="openrouter">OpenRouter</option>
                                    </select>
                                </label>
                                <label className="cc-field">
                                    Model override
                                    <input
                                        value={a.model}
                                        maxLength={191}
                                        placeholder="Use global model if same provider"
                                        onChange={(e) => update({ model: e.target.value })}
                                    />
                                </label>
                                <label className="cc-field">
                                    API key
                                    <input
                                        type="password"
                                        disabled={!a.provider}
                                        autoComplete="new-password"
                                        value={a.key ?? ''}
                                        maxLength={4096}
                                        placeholder={
                                            a.has_key
                                                ? 'Configured - leave blank to retain'
                                                : 'Inherit global key if same provider'
                                        }
                                        onChange={(e) => update({ key: e.target.value, clear_key: false })}
                                    />
                                </label>
                                <button
                                    className="cc-btn"
                                    onClick={() => update({ clear_key: true, key: '', has_key: false })}
                                >
                                    Clear agent key on save
                                </button>
                            </>
                        )}
                        {a.provider_id && (
                            <label className="cc-field">
                                Model override
                                <input
                                    value={a.model}
                                    maxLength={191}
                                    placeholder="Use the registered provider model"
                                    onChange={(e) => update({ model: e.target.value })}
                                />
                            </label>
                        )}
                        <label className="cc-check">
                            <input
                                type="checkbox"
                                checked={a.commerce}
                                onChange={(e) =>
                                    update({
                                        commerce: e.target.checked,
                                        parallel_advice: e.target.checked ? false : a.parallel_advice,
                                    })
                                }
                            />
                            <span>Enable legacy commerce, catalog and authorized transaction tools</span>
                        </label>
                        <label className="cc-check">
                            <input
                                type="checkbox"
                                checked={!!a.restrict_tools}
                                onChange={(e) => update({ restrict_tools: e.target.checked, tools: a.tools ?? [] })}
                            />
                            <span>Restrict commerce tools individually</span>
                        </label>
                        {a.commerce && a.restrict_tools && (
                            <div className="cc-check-list">
                                {commerceTools.map((t) => (
                                    <label key={t} className="cc-check">
                                        <input
                                            type="checkbox"
                                            checked={(a.tools ?? []).includes(t)}
                                            onChange={(e) =>
                                                update({
                                                    tools: e.target.checked
                                                        ? [...(a.tools ?? []), t]
                                                        : (a.tools ?? []).filter((x) => x !== t),
                                                })
                                            }
                                        />
                                        <code>{t}</code>
                                    </label>
                                ))}
                            </div>
                        )}
                        <label className="cc-check">
                            <input
                                type="checkbox"
                                checked={!!a.human_handoff}
                                onChange={(e) => update({ human_handoff: e.target.checked })}
                            />
                            <span>Allow human escalation</span>
                        </label>
                        <h3 className="cc-subhead">Custom integrations</h3>
                        {(p.custom_tools ?? []).length === 0 && (
                            <p className="cc-hint">
                                No custom tools installed yet. Add them from Custom tools or Plugin catalog.
                            </p>
                        )}
                        <div className="cc-check-list">
                            {(p.custom_tools ?? []).map((t) => (
                                <label key={t.id} className="cc-check">
                                    <input
                                        type="checkbox"
                                        checked={(a.custom_tools ?? []).includes(t.id)}
                                        disabled={
                                            !(a.custom_tools ?? []).includes(t.id) &&
                                            ((a.custom_tools ?? []).length >= 12 || !t.enabled)
                                        }
                                        onChange={(e) =>
                                            update({
                                                custom_tools: e.target.checked
                                                    ? [...(a.custom_tools ?? []), t.id]
                                                    : (a.custom_tools ?? []).filter((x) => x !== t.id),
                                            })
                                        }
                                    />
                                    <span>
                                        <code>{t.id}</code>
                                        <span className="cc-check-note">
                                            {' '}
                                            — {t.description}
                                            {!t.enabled ? ' (disabled)' : ''}
                                        </span>
                                    </span>
                                </label>
                            ))}
                        </div>
                        <h3 className="cc-subhead">Document knowledge</h3>
                        <label className="cc-field">
                            Retrieval mode
                            <select
                                value={a.retrieval ?? 'lexical'}
                                onChange={(e) => update({ retrieval: e.target.value })}
                            >
                                <option value="lexical">Lexical (local)</option>
                                <option value="semantic">Semantic (Voyage)</option>
                                <option value="hybrid">Hybrid (Voyage + lexical fallback)</option>
                            </select>
                        </label>
                        {docs.length === 0 ? (
                            <Empty>Upload a document below.</Empty>
                        ) : (
                            <div className="cc-check-list">
                                {docs.map((d) => (
                                    <label key={d.id} className="cc-check">
                                        <input
                                            type="checkbox"
                                            checked={a.documents.includes(d.id)}
                                            disabled={!a.documents.includes(d.id) && a.documents.length >= 8}
                                            onChange={(e) =>
                                                update({
                                                    documents: e.target.checked
                                                        ? [...a.documents, d.id]
                                                        : a.documents.filter((x) => x !== d.id),
                                                })
                                            }
                                        />
                                        <span>{d.title}</span>
                                    </label>
                                ))}
                            </div>
                        )}
                        <label className="cc-check">
                            <input
                                type="checkbox"
                                disabled={a.commerce}
                                checked={!!a.parallel_advice}
                                onChange={(e) => update({ parallel_advice: e.target.checked })}
                            />
                            <span>
                                Parallel advisory consultation (two non-commerce specialists, read-only; requires call
                                budget at least 6)
                            </span>
                        </label>
                        <h3 className="cc-subhead">Allowed agent handoffs</h3>
                        <div className="cc-check-list">
                            {s.agents
                                .filter((x) => x.id !== a.id)
                                .map((x) => (
                                    <label key={x.id} className="cc-check">
                                        <input
                                            type="checkbox"
                                            checked={a.delegates.includes(x.id)}
                                            disabled={!a.delegates.includes(x.id) && a.delegates.length >= 8}
                                            onChange={(e) =>
                                                update({
                                                    delegates: e.target.checked
                                                        ? [...a.delegates, x.id]
                                                        : a.delegates.filter((v) => v !== x.id),
                                                })
                                            }
                                        />
                                        <span>
                                            {x.name}
                                            <span className="cc-check-note"> — {x.description}</span>
                                        </span>
                                    </label>
                                ))}
                        </div>
                        <button className="cc-btn cc-agent-remove" onClick={remove}>
                            Remove agent
                        </button>
                    </>
                )}
            </Panel>
            <Panel
                title="Channel routing"
                description="A channel without an override uses the default. Leaving the default empty preserves existing behavior."
            >
                <label className="cc-field">
                    Max LLM calls per turn
                    <select
                        value={s.max_calls ?? 5}
                        onChange={(e) => setS((old) => ({ ...old, max_calls: Number(e.target.value) }))}
                    >
                        {[2, 3, 4, 5, 6, 7, 8].map((v) => (
                            <option key={v}>{v}</option>
                        ))}
                    </select>
                </label>
                <label className="cc-field">
                    Max handoffs
                    <select
                        value={s.max_depth ?? 2}
                        onChange={(e) => setS((old) => ({ ...old, max_depth: Number(e.target.value) }))}
                    >
                        {[1, 2, 3].map((v) => (
                            <option key={v}>{v}</option>
                        ))}
                    </select>
                </label>
                <p className="cc-hint">All agents execute through Google ADK for Go.</p>
                <label className="cc-check">
                    <input
                        type="checkbox"
                        checked={!!s.sticky}
                        onChange={(e) => setS((old) => ({ ...old, sticky: e.target.checked }))}
                    />
                    <span>
                        Retain the final specialist for 30 minutes in the same conversation (until configuration
                        changes)
                    </span>
                </label>
                <label className="cc-field">
                    Default agent{selectAgent(s.default, (v) => setS((old) => ({ ...old, default: v })))}
                </label>
                {(p.gateways ?? []).map((id) => (
                    <label key={id}>
                        {id}
                        <select
                            value={s.gateways[id] ?? ''}
                            onChange={(e) => {
                                const next = { ...s.gateways };
                                if (e.target.value) next[id] = e.target.value;
                                else delete next[id];
                                setS((old) => ({ ...old, gateways: next }));
                            }}
                        >
                            <option value="">Use default</option>
                            {s.agents.map((x) => (
                                <option key={x.id} value={x.id}>
                                    {x.name}
                                </option>
                            ))}
                        </select>
                    </label>
                ))}
            </Panel>
            <Panel
                title="Document knowledge"
                description="Local lexical retrieval or optional Voyage semantic/hybrid search. Indexing sends approved document text to Voyage. Save agent edits before changing documents."
            >
                <label className="cc-field">
                    Document title
                    <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={180} />
                </label>
                <label className="cc-field">
                    Text, Markdown, DOCX, or PDF
                    <input
                        type="file"
                        accept=".txt,.md,.docx,.pdf"
                        onChange={(e) => setFile(e.target.files?.[0] ?? null)}
                    />
                </label>
                <label className="cc-field">
                    Or paste text
                    <textarea rows={6} value={body} onChange={(e) => setBody(e.target.value)} disabled={!!file} />
                </label>
                <p>
                    8 MiB file / 512 KB extracted text. PDF requires Poppler pdftotext (included in Docker). Scanned
                    PDFs: optional local OCR (20 pages, Tesseract + Poppler).
                </p>
                {error && <p role="alert">{error}</p>}
                <button className="cc-btn" disabled={busy} onClick={() => void upload()}>
                    Upload document
                </button>
                {docs.map((d) => (
                    <div key={d.id}>
                        <span>
                            {d.title} · {p.index_progress?.[d.id] ?? 0}
                            {d.chunk_count != null ? '/' + d.chunk_count : ''} indexed chunks
                        </span>{' '}
                        <button
                            className="cc-btn"
                            disabled={
                                busy ||
                                !p.embedding_ready ||
                                (d.chunk_count != null && (p.index_progress?.[d.id] ?? 0) >= d.chunk_count)
                            }
                            onClick={() => {
                                if (window.confirm('Send approved document chunks to Voyage for semantic indexing?'))
                                    router.post(
                                        '/admin/agents/documents',
                                        { action: 'index', id: d.id },
                                        {
                                            preserveState: false,
                                            onStart: () => setBusy(true),
                                            onFinish: () => setBusy(false),
                                        },
                                    );
                            }}
                        >
                            Index next batch
                        </button>{' '}
                        <button
                            className="cc-btn"
                            disabled={busy || s.agents.some((x) => x.documents.includes(d.id))}
                            onClick={() => {
                                if (window.confirm('Delete this document?'))
                                    router.post(
                                        '/admin/agents/documents',
                                        { action: 'delete', id: d.id },
                                        { preserveState: false },
                                    );
                            }}
                        >
                            Delete
                        </button>
                    </div>
                ))}
            </Panel>
            <Panel
                title="Agent playground"
                description="Tests saved configuration with real AI calls, but never sends messages or invokes private customer or transaction tools."
            >
                <label className="cc-field">
                    Agent
                    {selectAgent(playAgent, (v) => {
                        setPlayAgent(v);
                        setTurns([]);
                        setPlay(null);
                    })}
                </label>
                <div>
                    {turns.map((t, i) => (
                        <div key={i} className="cc-card">
                            <strong>You</strong>
                            <p className="whitespace-pre-wrap">{t.customer}</p>
                            <strong>Agent</strong>
                            <p className="whitespace-pre-wrap">{t.assistant}</p>
                        </div>
                    ))}
                </div>
                <label className="cc-field">
                    Test message
                    <textarea
                        rows={3}
                        value={question}
                        maxLength={4000}
                        onChange={(e) => setQuestion(e.target.value)}
                    />
                </label>
                <button className="cc-btn" disabled={playing || !question.trim()} onClick={() => void runPlay()}>
                    {playing ? 'Running...' : 'Run test'}
                </button>
                <button
                    className="cc-btn"
                    disabled={playing}
                    onClick={() => {
                        setTurns([]);
                        setPlay(null);
                        setQuestion('');
                    }}
                >
                    Reset conversation
                </button>
                {error && <p role="alert">{error}</p>}
                {play && (
                    <>
                        <p role="status">{play.status}</p>
                        {play.status !== 'ok' && <p>{play.answer}</p>}
                        <div className="cc-table">
                            <table>
                                <thead>
                                    <tr>
                                        <th>Agent</th>
                                        <th>Runtime</th>
                                        <th>Provider / model</th>
                                        <th>Tool</th>
                                        <th>Tokens</th>
                                        <th>ms</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {play.trace.map((t, i) => (
                                        <tr key={i}>
                                            <td>{t.agent}</td>
                                            <td>{t.runtime || 'google_adk'}</td>
                                            <td>
                                                {t.provider}/{t.model}
                                                {t.provider_id ? ` / ${t.provider_id}` : ''}
                                                {t.fallback ? ' / fallback' : ''}
                                                {t.attempt && t.attempt > 1 ? ` / attempt ${t.attempt}` : ''}
                                            </td>
                                            <td>
                                                {t.tool}
                                                {t.status === 'failed' ? ' / failed' : ''}
                                            </td>
                                            <td>
                                                {t.input_tokens ?? 0} / {t.output_tokens ?? 0}
                                            </td>
                                            <td>{t.duration_ms}</td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    </>
                )}
            </Panel>
            <Panel
                title="Configuration history"
                description="Restore a previous configuration. Current provider keys are retained only for matching profiles; historical keys are not restored."
            >
                {(p.revisions ?? []).map((v) => (
                    <div key={v.revision}>
                        <span>
                            {v.created_at} · {v.revision.slice(0, 8)}
                        </span>{' '}
                        <button
                            className="cc-btn"
                            disabled={busy}
                            onClick={() => {
                                if (window.confirm('Restore this configuration?'))
                                    router.post(
                                        '/admin/agents/rollback',
                                        { revision: p.revision, target: v.revision },
                                        { preserveState: false },
                                    );
                            }}
                        >
                            Restore
                        </button>
                    </div>
                ))}
            </Panel>
        </Workspace>
    );
}
