import { Head, Link, router } from '@inertiajs/react';
import { useState } from 'react';
import { AutomationGraph, type Node } from '../components/AutomationGraph';
import CRMAdvanced from '../components/CRMAdvanced';
import ErrorNotice from '../components/ErrorNotice';
import SimpleAutomation from '../components/SimpleAutomation';
import SimpleReports from '../components/SimpleReports';
import { channelName, stageLabel } from '../lib/labels';
import { useUiMode } from '../lib/uiMode';
import { Workspace, PageHead, Panel, Empty, Metric, Status } from '../components/Workspace';
type Parameter = { name: string; type: string; description: string };
type OAuth = {
    mode: string;
    authorization_url: string;
    token_url: string;
    client_id: string;
    client_secret?: string;
    has_secret?: boolean;
    clear_secret?: boolean;
    redirect_uri: string;
    scope: string;
};
const newOAuth: OAuth = {
    mode: 'authorization_code',
    authorization_url: '',
    token_url: '',
    client_id: '',
    client_secret: '',
    redirect_uri: '',
    scope: '',
};
type Tool = {
    oauth?: OAuth;
    id: string;
    description: string;
    kind: string;
    endpoint: string;
    token?: string;
    has_token?: boolean;
    clear_token?: boolean;
    parameters: Parameter[];
    input_schema?: Record<string, unknown>;
    output: string[];
    remote_tool: string;
    protocol?: string;
    source_id: string;
    enabled: boolean;
};
type ToolEntry = { id: string; revision: string; tool: Tool; enabled: boolean };
type Action = { id: string; tool_id: string; agent_id: string; state: string; arguments?: string; created_at: string };
type Profile = {
    name: string;
    notes: string;
    labels: string[];
    agent: string;
    shared_memory?: string;
    share_with_linked?: boolean;
};
type Contact = {
    scope: string;
    gateway_id: string;
    revision: string;
    group_id: string | null;
    assignee: string | null;
    stage: string;
    profile: Profile;
};
type Summary = {
    scope: string;
    gateway_id: string;
    message_id: number;
    delivered_id?: number | null;
    total: number;
    last_at: string;
};
type Step = { action: string; value: string };
type Rule = {
    id: string;
    name: string;
    enabled: boolean;
    trigger: string;
    cron?: string;
    gateway: string;
    media: string;
    stage: string;
    label: string;
    steps: Step[];
    start?: string;
    nodes?: Node[];
};
type RuleEntry = { id: string; revision: string; rule: Rule; enabled: boolean };
type Count = { label: string; total: number };
type Usage = {
    provider: string;
    model: string;
    calls: number;
    errors: number;
    input_tokens: number;
    output_tokens: number;
    average_ms: number;
};
type Report = {
    csat?: { responses: number; satisfied: number; average: number };
    transitions?: Count[];
    converted?: Count[];
    days: number;
    messages: Count[];
    agents: Count[];
    channels: Count[];
    stages: Count[];
    requests: Count[];
    tools: Count[];
    automations: Count[];
    usage: Usage[];
    daily: { day: string; total: number; sent: number }[];
    conversations: number;
};
type Props = {
    business?: string;
    error?: string;
    scoped?: boolean;
    teams?: { id: string; name: string; revision: string; members: string[] }[];
    team_assignments?: { scope: string; team_id: string }[];
    workspaces?: { name: string; url: string }[];
    role: string;
    section: string;
    result?: string;
    tools?: ToolEntry[];
    actions?: Action[];
    contacts?: Contact[];
    summaries?: Summary[];
    agents?: { id: string; name: string }[];
    owners?: { username: string }[];
    offset?: number;
    rules?: RuleEntry[];
    runs?: { rule_id: string; state: string; created_at: string }[];
    gateways?: string[];
    report?: Report;
    advanced_crm_enabled?: boolean;
    copilot_enabled?: boolean;
};
const stages = ['new', 'lead', 'qualified', 'customer', 'closed'];
const newTool: Tool = {
    id: '',
    description: '',
    kind: 'get',
    endpoint: '',
    parameters: [],
    output: [],
    remote_tool: '',
    source_id: '',
    enabled: false,
};
const newRule: Rule = {
    id: '',
    name: '',
    enabled: false,
    trigger: 'incoming',
    gateway: '',
    media: '',
    stage: '',
    label: '',
    steps: [{ action: 'add_label', value: '' }],
};
const newProfile: Profile = { name: '', notes: '', labels: [], agent: '' };
function Tools({ tools = [], actions = [] }: Props) {
    const [schemaText, setSchemaText] = useState(''),
        [schemaError, setSchemaError] = useState('');
    const [discovered, setDiscovered] = useState<
            {
                name: string;
                description: string;
                parameters: Parameter[];
                compatible: boolean;
                input_schema?: Record<string, unknown>;
            }[]
        >([]),
        [discoveryError, setDiscoveryError] = useState(''),
        [discovering, setDiscovering] = useState(false);
    const [entry, setEntry] = useState<ToolEntry | null>(null),
        [t, setT] = useState<Tool>(newTool),
        [output, setOutput] = useState(''),
        [busy, setBusy] = useState(false);
    function select(v?: ToolEntry) {
        setSchemaText(v?.tool.input_schema ? JSON.stringify(v.tool.input_schema, null, 2) : '');
        setSchemaError('');
        setEntry(v ?? null);
        setT(
            v
                ? { ...v.tool, parameters: v.tool.parameters ?? [], output: v.tool.output ?? [], token: '' }
                : { ...newTool },
        );
        setOutput(v?.tool.output?.join(', ') ?? '');
    }
    function patch(v: Partial<Tool>) {
        setT((old) => ({ ...old, ...v }));
    }
    async function discover() {
        setDiscovering(true);
        setDiscoveryError('');
        setDiscovered([]);
        try {
            const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
            const res = await fetch('/admin/tools/discover', {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                    'X-Requested-With': 'XMLHttpRequest',
                    'X-XSRF-TOKEN': decodeURIComponent(cookie?.slice(11) ?? ''),
                },
                body: JSON.stringify({
                    endpoint: t.endpoint,
                    protocol: t.protocol ?? '2026-07-28',
                    token: t.token ?? '',
                    id: t.clear_token ? '' : (entry?.id ?? ''),
                }),
            });
            if (!res.ok) throw new Error('Discovery failed (' + res.status + ')');
            const v = await res.json();
            setDiscovered(v.tools ?? []);
            if (!(v.tools ?? []).length) setDiscoveryError('No tools returned.');
        } catch (e) {
            setDiscoveryError(e instanceof Error ? e.message : 'Discovery failed');
        } finally {
            setDiscovering(false);
        }
    }
    async function connectOAuth() {
        try {
            const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
            const res = await fetch('/admin/tools/oauth', {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                    'X-Requested-With': 'XMLHttpRequest',
                    'X-XSRF-TOKEN': decodeURIComponent(cookie?.slice(11) ?? ''),
                },
                body: JSON.stringify({ id: entry?.id }),
            });
            const v = await res.json();
            if (!res.ok || !v.url) throw Error('Save OAuth settings first');
            window.location.assign(v.url);
        } catch (e) {
            setSchemaError(e instanceof Error ? e.message : 'OAuth failed');
        }
    }
    function save() {
        let schema: Record<string, unknown> | undefined;
        try {
            schema = schemaText.trim() ? JSON.parse(schemaText) : undefined;
            if (schema && typeof schema !== 'object') throw Error();
            setSchemaError('');
        } catch {
            setSchemaError('Invalid JSON schema');
            return;
        }
        router.post(
            '/admin/tools',
            {
                revision: entry?.revision ?? '',
                snapshot: JSON.stringify({
                    ...t,
                    input_schema: schema,
                    parameters: schema ? [] : t.parameters,
                    output: output
                        .split(',')
                        .map((x) => x.trim())
                        .filter(Boolean),
                }),
            },
            { preserveState: false, onStart: () => setBusy(true), onFinish: () => setBusy(false) },
        );
    }
    return (
        <>
            <PageHead
                title="Custom tools"
                description="Define approved capabilities and assign them in Agent Studio."
            />
            <Panel title="Tool registry">
                <button className="cc-btn" onClick={() => select()}>
                    New tool
                </button>
                {tools.map((v) => (
                    <button className="cc-btn secondary" key={v.id} onClick={() => select(v)}>
                        {v.id} · {v.enabled ? 'enabled' : 'disabled'}
                    </button>
                ))}
            </Panel>
            <Panel
                title={entry ? 'Edit tool' : 'Create tool'}
                description="Only public HTTPS endpoints, explicit arguments and public output fields. External actions always require administrator approval."
            >
                <div className="cc-grid">
                    <label className="cc-field">
                        Tool ID
                        <input
                            value={t.id}
                            disabled={!!entry}
                            onChange={(e) => patch({ id: e.target.value })}
                            placeholder="check_stock"
                        />
                    </label>
                    <label className="cc-field">
                        Kind
                        <select
                            value={t.kind}
                            onChange={(e) =>
                                patch({
                                    kind: e.target.value,
                                    token: '',
                                    clear_token: true,
                                    has_token: false,
                                    endpoint: '',
                                    source_id: '',
                                    parameters:
                                        e.target.value === 'catalog_query'
                                            ? [{ name: 'sku', type: 'string', description: 'Exact SKU' }]
                                            : [],
                                    remote_tool: '',
                                })
                            }
                        >
                            {[
                                ['get', 'Read-only REST GET'],
                                ['post_approval', 'REST POST (approval)'],
                                ['mcp_approval', 'Stateless MCP action (approval)'],
                                ['catalog_query', 'Approved catalog source lookup'],
                            ].map(([v, n]) => (
                                <option key={v} value={v}>
                                    {n}
                                </option>
                            ))}
                        </select>
                    </label>
                </div>
                <label className="cc-field">
                    AI description
                    <textarea value={t.description} onChange={(e) => patch({ description: e.target.value })} />
                </label>
                {t.kind === 'catalog_query' ? (
                    <label className="cc-field">
                        Approved source ID
                        <input
                            value={t.source_id}
                            onChange={(e) =>
                                patch({
                                    source_id: e.target.value,
                                    endpoint: '',
                                    token: '',
                                    parameters: [{ name: 'sku', type: 'string', description: 'Exact SKU' }],
                                })
                            }
                        />
                    </label>
                ) : (
                    <>
                        <label className="cc-field">
                            HTTPS endpoint or approved stdio:alias
                            <input
                                value={t.endpoint}
                                onChange={(e) =>
                                    patch({
                                        endpoint: e.target.value,
                                        ...(e.target.value.startsWith('stdio:')
                                            ? { protocol: '2025-11-25', token: '', clear_token: true, oauth: undefined }
                                            : {}),
                                    })
                                }
                            />
                        </label>
                        <label className="cc-field">
                            Bearer token
                            <input
                                disabled={!!t.oauth || t.endpoint.startsWith('stdio:')}
                                type="password"
                                value={t.token ?? ''}
                                placeholder={t.has_token ? 'Configured — leave blank to retain' : 'Optional'}
                                onChange={(e) => patch({ token: e.target.value, clear_token: false })}
                            />
                        </label>
                        <button
                            className="cc-btn secondary"
                            onClick={() => patch({ token: '', clear_token: true, has_token: false })}
                        >
                            Clear token on save
                        </button>
                        <label className="cc-field">
                            OAuth 2.0
                            <select
                                disabled={t.endpoint.startsWith('stdio:')}
                                value={t.oauth?.mode ?? ''}
                                onChange={(e) =>
                                    patch({
                                        oauth: e.target.value
                                            ? {
                                                  ...newOAuth,
                                                  ...t.oauth,
                                                  mode: e.target.value,
                                                  redirect_uri:
                                                      t.oauth?.redirect_uri ||
                                                      window.location.origin + '/admin/tools/oauth/callback',
                                              }
                                            : undefined,
                                        token: '',
                                        clear_token: true,
                                    })
                                }
                            >
                                <option value="">Static bearer / none</option>
                                <option value="authorization_code">Authorization code + PKCE</option>
                                <option value="client_credentials">Client credentials</option>
                            </select>
                        </label>
                        {t.oauth && (
                            <div className="cc-card">
                                {(['authorization_url', 'token_url', 'client_id', 'redirect_uri', 'scope'] as const)
                                    .filter(
                                        (k) =>
                                            t.oauth?.mode === 'authorization_code' ||
                                            (k !== 'authorization_url' && k !== 'redirect_uri'),
                                    )
                                    .map((k) => (
                                        <label className="cc-field" key={k}>
                                            {k}
                                            <input
                                                value={t.oauth?.[k] ?? ''}
                                                onChange={(e) => patch({ oauth: { ...t.oauth!, [k]: e.target.value } })}
                                            />
                                        </label>
                                    ))}
                                <label className="cc-field">
                                    Client secret
                                    <input
                                        type="password"
                                        placeholder={
                                            t.oauth.has_secret
                                                ? 'Configured — leave blank to retain'
                                                : 'Optional for public PKCE client'
                                        }
                                        value={t.oauth.client_secret ?? ''}
                                        onChange={(e) =>
                                            patch({
                                                oauth: {
                                                    ...t.oauth!,
                                                    client_secret: e.target.value,
                                                    clear_secret: false,
                                                },
                                            })
                                        }
                                    />
                                </label>
                                <button
                                    className="cc-btn secondary"
                                    onClick={() =>
                                        patch({
                                            oauth: {
                                                ...t.oauth!,
                                                client_secret: '',
                                                clear_secret: true,
                                                has_secret: false,
                                            },
                                        })
                                    }
                                >
                                    Clear secret on save
                                </button>
                                {t.oauth.mode === 'authorization_code' && (
                                    <button
                                        className="cc-btn secondary"
                                        disabled={!entry}
                                        onClick={() => void connectOAuth()}
                                    >
                                        Authorize saved settings
                                    </button>
                                )}
                                <p>
                                    Save first. Editing the tool invalidates existing authorization; reconnect if
                                    needed.
                                </p>
                            </div>
                        )}
                    </>
                )}
                {t.kind === 'mcp_approval' && (
                    <>
                        <label className="cc-field">
                            MCP protocol
                            <select
                                value={t.protocol ?? '2026-07-28'}
                                onChange={(e) => {
                                    patch({ protocol: e.target.value });
                                    setDiscovered([]);
                                }}
                            >
                                <option value="2026-07-28">2026-07-28 (stateless)</option>
                                <option value="2025-11-25">2025-11-25 (handshake)</option>
                            </select>
                        </label>
                        <button
                            className="cc-btn secondary"
                            disabled={discovering || !t.endpoint}
                            onClick={() => void discover()}
                        >
                            {discovering ? 'Discovering…' : 'Discover MCP tools'}
                        </button>
                        {discoveryError && <p role="alert">{discoveryError}</p>}
                        {discovered.map((v) => (
                            <div key={v.name}>
                                <strong>{v.name}</strong> · {v.description}{' '}
                                <button
                                    className="cc-btn secondary"
                                    disabled={!v.compatible}
                                    onClick={() => {
                                        setSchemaText(v.input_schema ? JSON.stringify(v.input_schema, null, 2) : '');
                                        patch({
                                            remote_tool: v.name,
                                            description: v.description,
                                            parameters: v.parameters,
                                            enabled: false,
                                        });
                                    }}
                                >
                                    {v.compatible ? 'Use as disabled draft' : 'Unsupported schema'}
                                </button>
                            </div>
                        ))}
                        <label className="cc-field">
                            Remote tool name
                            <input value={t.remote_tool} onChange={(e) => patch({ remote_tool: e.target.value })} />
                        </label>
                    </>
                )}
                {(t.kind === 'post_approval' || t.kind === 'mcp_approval') && (
                    <label className="cc-field">
                        Advanced JSON schema (optional; replaces scalar parameters)
                        <textarea rows={8} value={schemaText} onChange={(e) => setSchemaText(e.target.value)} />
                    </label>
                )}
                {schemaError && <p role="alert">{schemaError}</p>}
                <h3>Parameters</h3>
                {t.parameters.map((p, i) => (
                    <div className="cc-grid" key={i}>
                        <input
                            aria-label="Parameter name"
                            value={p.name}
                            onChange={(e) =>
                                patch({
                                    parameters: t.parameters.map((v, j) =>
                                        j === i ? { ...v, name: e.target.value } : v,
                                    ),
                                })
                            }
                        />
                        <select
                            aria-label="Parameter type"
                            value={p.type}
                            onChange={(e) =>
                                patch({
                                    parameters: t.parameters.map((v, j) =>
                                        j === i ? { ...v, type: e.target.value } : v,
                                    ),
                                })
                            }
                        >
                            {['string', 'integer', 'boolean'].map((v) => (
                                <option key={v}>{v}</option>
                            ))}
                        </select>
                        <input
                            aria-label="Description"
                            value={p.description}
                            onChange={(e) =>
                                patch({
                                    parameters: t.parameters.map((v, j) =>
                                        j === i ? { ...v, description: e.target.value } : v,
                                    ),
                                })
                            }
                        />
                        <button
                            className="cc-btn secondary"
                            onClick={() => patch({ parameters: t.parameters.filter((_, j) => j !== i) })}
                        >
                            Remove
                        </button>
                    </div>
                ))}
                <button
                    className="cc-btn secondary"
                    disabled={t.parameters.length >= 10}
                    onClick={() =>
                        patch({ parameters: [...t.parameters, { name: '', type: 'string', description: '' }] })
                    }
                >
                    Add parameter
                </button>
                {t.kind === 'get' && (
                    <label className="cc-field">
                        Allowed response fields (comma separated)
                        <input value={output} onChange={(e) => setOutput(e.target.value)} />
                    </label>
                )}
                <label className="cc-field">
                    <input type="checkbox" checked={t.enabled} onChange={(e) => patch({ enabled: e.target.checked })} />{' '}
                    Enabled and approved for customer-facing use
                </label>
                <button className="cc-btn" disabled={busy} onClick={save}>
                    Save tool
                </button>
            </Panel>
            <Panel
                title="External action approvals"
                description="An executed HTTP action is not a verified business outcome. Unknown actions must be reconciled manually and never retried blindly."
            >
                {actions.length === 0 ? (
                    <Empty>No actions.</Empty>
                ) : (
                    actions.map((a) => (
                        <div className="cc-card" key={a.id}>
                            <strong>{a.tool_id}</strong> · {a.agent_id} · <Status value={a.state} />
                            <p>
                                {a.created_at} · {a.id.slice(0, 12)}
                            </p>
                            {a.arguments && <pre className="whitespace-pre-wrap break-all">{a.arguments}</pre>}
                            {a.state === 'pending' && (
                                <>
                                    <button
                                        className="cc-btn"
                                        onClick={() => {
                                            const c = window.prompt(
                                                'Inspect the action arguments. Type APPROVE to execute once.',
                                            );
                                            if (c === 'APPROVE')
                                                router.post('/admin/tools/review', {
                                                    id: a.id,
                                                    decision: 'approve',
                                                    confirmation: c,
                                                });
                                        }}
                                    >
                                        Approve
                                    </button>{' '}
                                    <button
                                        className="cc-btn secondary"
                                        onClick={() =>
                                            router.post('/admin/tools/review', { id: a.id, decision: 'reject' })
                                        }
                                    >
                                        Reject
                                    </button>
                                </>
                            )}
                            {a.state === 'unknown' && (
                                <button
                                    className="cc-btn secondary"
                                    onClick={() => {
                                        const c = window.prompt('Check external system. Type REVIEWED.');
                                        if (c === 'REVIEWED')
                                            router.post('/admin/tools/review', {
                                                id: a.id,
                                                decision: 'reconcile',
                                                confirmation: c,
                                            });
                                    }}
                                >
                                    Reconcile
                                </button>
                            )}
                        </div>
                    ))
                )}
            </Panel>
        </>
    );
}
function CRM(p: Props) {
    const simple = useUiMode(p.role) === 'simple';
    const [team, setTeam] = useState({ id: '', name: '', revision: '', members: '' });
    const [feedback, setFeedback] = useState(''),
        [feedbackError, setFeedbackError] = useState('');
    async function issue(message_id: number) {
        setFeedback('');
        setFeedbackError('');
        try {
            const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
            const res = await fetch('/admin/crm/feedback', {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                    'X-Requested-With': 'XMLHttpRequest',
                    'X-XSRF-TOKEN': decodeURIComponent(cookie?.slice(11) ?? ''),
                },
                body: JSON.stringify({ message_id }),
            });
            const v = await res.json();
            if (!res.ok || !v.path) throw new Error(v.error ?? 'Feedback unavailable');
            setFeedback(window.location.origin + v.path);
        } catch (e) {
            setFeedbackError(e instanceof Error ? e.message : 'Feedback unavailable');
        }
    }
    const contacts = p.contacts ?? [],
        summaries = p.summaries ?? [];
    const [id, setID] = useState(''),
        [profile, setProfile] = useState<Profile>(newProfile),
        [stage, setStage] = useState('new'),
        [owner, setOwner] = useState(''),
        [labels, setLabels] = useState(''),
        [other, setOther] = useState(''),
        [search, setSearch] = useState('');
    const c = contacts.find((x) => x.scope === id);
    const view = p.role === 'viewer';
    const filteredContacts = contacts.filter((v) =>
        (
            (v.profile?.name ?? '') +
            ' ' +
            v.gateway_id +
            ' ' +
            channelName(v.gateway_id) +
            ' ' +
            v.scope +
            ' ' +
            (v.profile?.labels ?? []).join(' ')
        )
            .toLowerCase()
            .includes(search.toLowerCase()),
    );
    function choose(v: Contact) {
        setFeedback('');
        setFeedbackError('');
        setID(v.scope);
        setProfile({ ...newProfile, ...v.profile });
        setLabels((v.profile?.labels ?? []).join(', '));
        setStage(v.stage);
        setOwner(v.assignee ?? '');
    }
    return (
        <>
            <PageHead
                title={simple ? 'Customers' : 'Contacts & CRM'}
                description={
                    simple
                        ? 'View and update customer details, notes, labels and conversation history.'
                        : 'Channel-scoped contacts, verified links, labels, pipeline and operator assignment.'
                }
            />
            {simple && p.result === 'saved' && (
                <div role="status" className="cc-notice">
                    Customer saved.
                </div>
            )}
            {simple && p.result === 'failed' && (
                <ErrorNotice message={p.error} title="We couldn't save this customer." />
            )}
            <Panel title={simple ? 'Your customers' : 'Contacts'}>
                <label className="cc-field">
                    {simple ? 'Search customers' : 'Filter this page'}
                    <input
                        value={search}
                        onChange={(e) => setSearch(e.target.value)}
                        placeholder={simple ? 'Name, channel, label or reference' : undefined}
                    />
                </label>
                <div className="cc-table">
                    <table>
                        <thead>
                            <tr>
                                <th>{simple ? 'Customer' : 'Contact'}</th>
                                <th>Channel</th>
                                <th>Stage</th>
                                <th>Messages</th>
                                <th>{simple ? 'Assigned to' : 'Assignment'}</th>
                            </tr>
                        </thead>
                        <tbody>
                            {filteredContacts.map((v) => {
                                const s = summaries.find((x) => x.scope === v.scope);
                                const name = v.profile?.name || channelName(v.gateway_id) + ' Customer';
                                return (
                                    <tr key={v.scope}>
                                        <td>
                                            <button
                                                className="cc-btn secondary"
                                                onClick={() => choose(v)}
                                                aria-label={'Open customer ' + name}
                                            >
                                                {name}
                                            </button>
                                        </td>
                                        <td>{simple ? channelName(v.gateway_id) : v.gateway_id}</td>
                                        <td>{simple ? stageLabel(v.stage) : v.stage}</td>
                                        <td>
                                            {s?.message_id ? (
                                                <Link href={'/admin/messages/' + s.message_id}>
                                                    {s.total ?? 0} · Open conversation
                                                </Link>
                                            ) : (
                                                <span className="cc-hint">No messages yet</span>
                                            )}
                                        </td>
                                        <td>{v.assignee || 'Unassigned'}</td>
                                    </tr>
                                );
                            })}
                        </tbody>
                    </table>
                    {filteredContacts.length === 0 && (
                        <div className="cc-empty">
                            {contacts.length === 0 ? (
                                <>
                                    <strong>No customers yet.</strong>
                                    <p>Customers appear here when they message your connected channels.</p>
                                </>
                            ) : (
                                <>
                                    <strong>No customers match your search.</strong>
                                    <p>Try a different name, channel or label.</p>
                                </>
                            )}
                        </div>
                    )}
                </div>
                <div className="cc-actions">
                    {(p.offset ?? 0) > 0 && (
                        <Link
                            href={'/admin/crm?offset=' + Math.max(0, (p.offset ?? 0) - 50)}
                            className="cc-btn secondary"
                        >
                            Previous
                        </Link>
                    )}
                    {contacts.length === 50 && (
                        <Link href={'/admin/crm?offset=' + ((p.offset ?? 0) + 50)} className="cc-btn secondary">
                            Next
                        </Link>
                    )}
                </div>
            </Panel>
            {c && (
                <Panel title={simple ? 'Customer profile' : 'Contact profile'}>
                    {simple ? (
                        <p className="cc-hint">Channel: {channelName(c.gateway_id)}</p>
                    ) : (
                        <p>
                            {c.scope} · {c.gateway_id}
                            {c.group_id ? ' · Linked group ' + c.group_id.slice(0, 10) : ''}
                        </p>
                    )}
                    <label className="cc-field">
                        {simple ? 'Customer name' : 'Display name'}
                        <input
                            disabled={view}
                            value={profile.name}
                            onChange={(e) => setProfile({ ...profile, name: e.target.value })}
                        />
                    </label>
                    <label className="cc-field">
                        {simple ? 'Notes' : 'Internal notes'}
                        <textarea
                            disabled={view}
                            value={profile.notes}
                            onChange={(e) => setProfile({ ...profile, notes: e.target.value })}
                        />
                    </label>
                    <label className="cc-field">
                        Labels
                        <input
                            disabled={view}
                            value={labels}
                            onChange={(e) => setLabels(e.target.value)}
                            placeholder={simple ? 'e.g. vip, wholesale' : undefined}
                        />
                    </label>
                    <label className="cc-field">
                        {simple ? 'Customer stage' : 'Pipeline stage'}
                        <select disabled={view} value={stage} onChange={(e) => setStage(e.target.value)}>
                            {stages.map((v) => (
                                <option key={v} value={v}>
                                    {simple ? stageLabel(v) : v}
                                </option>
                            ))}
                        </select>
                    </label>
                    <label className="cc-field">
                        {simple ? 'Assigned employee' : 'Operator'}
                        <select disabled={view || !!p.scoped} value={owner} onChange={(e) => setOwner(e.target.value)}>
                            <option value="">Unassigned</option>
                            {(p.owners ?? []).map((v) => (
                                <option key={v.username}>{v.username}</option>
                            ))}
                        </select>
                    </label>
                    <label className="cc-field">
                        {simple ? 'Assistant for this customer' : 'Agent override'}
                        <select
                            disabled={p.role !== 'admin'}
                            value={profile.agent}
                            onChange={(e) => setProfile({ ...profile, agent: e.target.value })}
                        >
                            <option value="">{simple ? 'Use main assistant' : 'Channel default'}</option>
                            {(p.agents ?? []).map((v) => (
                                <option key={v.id} value={v.id}>
                                    {v.name}
                                </option>
                            ))}
                        </select>
                    </label>
                    {!simple && p.role === 'admin' && (
                        <>
                            <label className="cc-field">
                                Customer-approved facts for linked channels
                                <textarea
                                    value={profile.shared_memory ?? ''}
                                    maxLength={2000}
                                    onChange={(e) => setProfile({ ...profile, shared_memory: e.target.value })}
                                />
                            </label>
                            <label>
                                <input
                                    type="checkbox"
                                    checked={!!profile.share_with_linked}
                                    onChange={(e) => setProfile({ ...profile, share_with_linked: e.target.checked })}
                                />{' '}
                                Verified customer consent to share these facts across linked identities
                            </label>
                            <label className="cc-field">
                                Contact team
                                <select
                                    value={p.team_assignments?.find((v) => v.scope === c.scope)?.team_id ?? ''}
                                    onChange={(e) =>
                                        router.post('/admin/crm/team-assignment', {
                                            scope: c.scope,
                                            team_id: e.target.value,
                                        })
                                    }
                                >
                                    <option value="">No team</option>
                                    {(p.teams ?? []).map((v) => (
                                        <option key={v.id} value={v.id}>
                                            {v.name}
                                        </option>
                                    ))}
                                </select>
                            </label>
                        </>
                    )}
                    {!view && (
                        <button
                            className="cc-btn"
                            onClick={() =>
                                router.post(
                                    '/admin/crm',
                                    {
                                        scope: c.scope,
                                        revision: c.revision,
                                        stage,
                                        assignee: owner,
                                        profile: {
                                            ...profile,
                                            labels: labels
                                                .split(',')
                                                .map((x) => x.trim())
                                                .filter(Boolean),
                                        },
                                    },
                                    { preserveState: false },
                                )
                            }
                        >
                            {simple ? 'Save customer' : 'Save contact'}
                        </button>
                    )}
                    {!view && (
                        <>
                            <h3>Customer satisfaction</h3>
                            <p>
                                {simple
                                    ? 'Create a one-time seven-day link to ask this customer how satisfied they were. Share it only with the customer; creating a new link cancels the previous unused link.'
                                    : 'Generate a one-time seven-day link for the latest delivered reply. Share it only with the intended customer; reissuing invalidates the previous unused link.'}
                            </p>
                            <button
                                className="cc-btn secondary"
                                onClick={() => {
                                    const s = summaries.find((v) => v.scope === c.scope);
                                    if (s?.delivered_id) void issue(s.delivered_id);
                                    else setFeedbackError('This customer has not received a reply yet.');
                                }}
                            >
                                {simple ? 'Create feedback link' : 'Generate feedback link'}
                            </button>
                            {feedback && (
                                <input
                                    readOnly
                                    aria-label="Feedback link"
                                    value={feedback}
                                    onFocus={(e) => e.target.select()}
                                />
                            )}
                            {feedbackError && (
                                <p role="alert" className="cc-notice error">
                                    {feedbackError}
                                </p>
                            )}
                        </>
                    )}
                    {!simple && p.advanced_crm_enabled && (
                        <CRMAdvanced
                            scope={c.scope}
                            role={p.role}
                            advancedEnabled={!!p.advanced_crm_enabled}
                            copilotEnabled={!!p.copilot_enabled}
                            onChanged={() => router.reload({ only: ['contacts', 'summaries'] })}
                        />
                    )}
                    {!simple && p.role === 'admin' && (
                        <>
                            <h3>Verified identity links</h3>
                            <p>
                                Link only after confirming the same person's identity. History and private lookup remain
                                channel-scoped.
                            </p>
                            <label className="cc-field">
                                Other saved contact scope
                                <input value={other} onChange={(e) => setOther(e.target.value)} />
                            </label>
                            <button
                                className="cc-btn secondary"
                                onClick={() => {
                                    const v = window.prompt('Type VERIFIED after verifying both identities.');
                                    if (v === 'VERIFIED')
                                        router.post('/admin/crm/link', {
                                            scope: c.scope,
                                            other,
                                            action: 'link',
                                            confirmation: v,
                                        });
                                }}
                            >
                                Link
                            </button>
                            <button
                                className="cc-btn secondary"
                                onClick={() => router.post('/admin/crm/link', { scope: c.scope, action: 'unlink' })}
                            >
                                Unlink
                            </button>
                        </>
                    )}
                </Panel>
            )}
            {!simple && p.role === 'admin' && (
                <Panel
                    title="Teams and contact access"
                    description="When CHICHI_CONTACT_ACL=true, support/viewer see only assigned contacts and contacts assigned to their teams."
                >
                    <button
                        className="cc-btn secondary"
                        onClick={() => setTeam({ id: '', name: '', revision: '', members: '' })}
                    >
                        New team
                    </button>
                    {(p.teams ?? []).map((v) => (
                        <button
                            key={v.id}
                            className="cc-btn secondary"
                            onClick={() => setTeam({ ...v, members: (v.members ?? []).join(', ') })}
                        >
                            {v.name}
                        </button>
                    ))}
                    <label className="cc-field">
                        Team ID
                        <input
                            disabled={!!team.revision}
                            value={team.id}
                            onChange={(e) => setTeam({ ...team, id: e.target.value })}
                        />
                    </label>
                    <label className="cc-field">
                        Team name
                        <input value={team.name} onChange={(e) => setTeam({ ...team, name: e.target.value })} />
                    </label>
                    <label className="cc-field">
                        Operator usernames (comma separated)
                        <input value={team.members} onChange={(e) => setTeam({ ...team, members: e.target.value })} />
                    </label>
                    <button
                        className="cc-btn"
                        onClick={() =>
                            router.post(
                                '/admin/crm/teams',
                                {
                                    ...team,
                                    members: team.members
                                        .split(',')
                                        .map((x) => x.trim())
                                        .filter(Boolean),
                                },
                                { preserveState: false },
                            )
                        }
                    >
                        Save team
                    </button>
                </Panel>
            )}
        </>
    );
}
function Automation(p: Props) {
    const simple = useUiMode(p.role) === 'simple';
    const [graphMode, setGraphMode] = useState(false);
    const [entry, setEntry] = useState<RuleEntry | null>(null),
        [r, setR] = useState<Rule>(newRule);
    function choose(v?: RuleEntry) {
        setGraphMode(!!v?.rule.nodes?.length);
        setEntry(v ?? null);
        setR(v ? { ...v.rule, steps: v.rule.steps ?? [] } : { ...newRule });
    }
    function patch(v: Partial<Rule>) {
        setR((old) => ({ ...old, ...v }));
    }
    function step(i: number, v: Partial<Step>) {
        patch({ steps: r.steps.map((x, j) => (i === j ? { ...x, ...v } : x)) });
    }
    function move(i: number, by: number) {
        const a = [...r.steps];
        if (i + by < 0 || i + by >= a.length) return;
        [a[i], a[i + by]] = [a[i + by], a[i]];
        patch({ steps: a });
    }
    if (simple)
        return (
            <SimpleAutomation
                rules={p.rules ?? []}
                gateways={p.gateways ?? []}
                agents={p.agents ?? []}
                owners={p.owners ?? []}
                result={p.result}
                error={p.error}
            />
        );
    return (
        <>
            <PageHead
                title="Automation builder"
                description="Local deterministic actions, executed once per event. AI remains the conversation decision maker."
            />
            <Panel title="Rules">
                <button className="cc-btn" onClick={() => choose()}>
                    New automation
                </button>
                {(p.rules ?? []).map((v) => (
                    <button key={v.id} className="cc-btn secondary" onClick={() => choose(v)}>
                        {v.rule.name} · {v.enabled ? 'enabled' : 'disabled'}
                    </button>
                ))}
            </Panel>
            <Panel title="Workflow editor">
                <div className="cc-grid">
                    <label className="cc-field">
                        Rule ID
                        <input disabled={!!entry} value={r.id} onChange={(e) => patch({ id: e.target.value })} />
                    </label>
                    <label className="cc-field">
                        Name
                        <input value={r.name} onChange={(e) => patch({ name: e.target.value })} />
                    </label>
                </div>
                <div className="cc-card">
                    <h3>1 · Trigger</h3>
                    <select
                        value={r.trigger}
                        onChange={(e) =>
                            patch({
                                trigger: e.target.value,
                                cron: e.target.value === 'cron' ? '0 9 * * *' : '',
                                media: '',
                                steps: r.steps.filter((x) => e.target.value === 'incoming' || x.action !== 'hold'),
                            })
                        }
                    >
                        {[
                            ['incoming', 'Incoming message'],
                            ['delivered', 'Confirmed delivery (scheduler)'],
                            ['daily', 'Daily contact sweep (UTC)'],
                            ['cron', 'Custom cron (UTC)'],
                        ].map(([v, n]) => (
                            <option key={v} value={v}>
                                {n}
                            </option>
                        ))}
                    </select>
                    {r.trigger === 'cron' && (
                        <label className="cc-field">
                            Cron (UTC: minute hour day month weekday 0–6)
                            <input
                                value={r.cron ?? ''}
                                onChange={(e) => patch({ cron: e.target.value })}
                                placeholder="0 9 * * 1-5"
                            />
                        </label>
                    )}
                </div>
                <p className="text-center">↓</p>
                <div className="cc-card">
                    <h3>2 · Conditions (all must match)</h3>
                    <label className="cc-field">
                        Gateway
                        <select value={r.gateway} onChange={(e) => patch({ gateway: e.target.value })}>
                            <option value="">Any</option>
                            {(p.gateways ?? []).map((v) => (
                                <option key={v}>{v}</option>
                            ))}
                        </select>
                    </label>
                    {r.trigger === 'incoming' && (
                        <label className="cc-field">
                            Media
                            <select value={r.media} onChange={(e) => patch({ media: e.target.value })}>
                                {['', 'text', 'image', 'audio', 'document', 'video'].map((v) => (
                                    <option key={v} value={v}>
                                        {v || 'Any'}
                                    </option>
                                ))}
                            </select>
                        </label>
                    )}
                    <label className="cc-field">
                        Stage
                        <select value={r.stage} onChange={(e) => patch({ stage: e.target.value })}>
                            {['', ...stages].map((v) => (
                                <option key={v} value={v}>
                                    {v || 'Any'}
                                </option>
                            ))}
                        </select>
                    </label>
                    <label className="cc-field">
                        Required label
                        <input value={r.label} onChange={(e) => patch({ label: e.target.value })} />
                    </label>
                </div>
                <label className="cc-field">
                    Editor mode
                    <select
                        value={graphMode ? 'graph' : 'linear'}
                        onChange={(e) => {
                            const g = e.target.value === 'graph';
                            if (
                                g !== graphMode &&
                                window.confirm('Switching editor mode clears the existing action layout. Continue?')
                            ) {
                                setGraphMode(g);
                                patch({ steps: g ? [] : [{ action: 'add_label', value: '' }], nodes: [], start: '' });
                            }
                        }}
                    >
                        <option value="linear">Sequential</option>
                        <option value="graph">Branching canvas</option>
                    </select>
                </label>
                {graphMode ? (
                    <AutomationGraph
                        nodes={r.nodes ?? []}
                        start={r.start ?? ''}
                        trigger={r.trigger}
                        onChange={(nodes, start) => patch({ nodes, start, steps: [] })}
                    />
                ) : (
                    <>
                        {r.steps.map((s, i) => (
                            <div key={i}>
                                <p className="text-center">↓</p>
                                <div className="cc-card">
                                    <h3>{i + 3} · Action</h3>
                                    <select
                                        value={s.action}
                                        onChange={(e) => step(i, { action: e.target.value, value: '' })}
                                    >
                                        {[
                                            'add_label',
                                            'remove_label',
                                            'set_stage',
                                            'assign_operator',
                                            'assign_agent',
                                            ...(['incoming', 'delivered'].includes(r.trigger)
                                                ? ['external_approval']
                                                : []),
                                            ...(r.trigger === 'incoming' ? ['hold'] : []),
                                        ].map((v) => (
                                            <option key={v}>{v}</option>
                                        ))}
                                    </select>
                                    {s.action === 'set_stage' ? (
                                        <select value={s.value} onChange={(e) => step(i, { value: e.target.value })}>
                                            <option value="">Select stage</option>
                                            {stages.map((v) => (
                                                <option key={v}>{v}</option>
                                            ))}
                                        </select>
                                    ) : s.action === 'assign_agent' ? (
                                        <select value={s.value} onChange={(e) => step(i, { value: e.target.value })}>
                                            <option value="">Channel default</option>
                                            {(p.agents ?? []).map((v) => (
                                                <option value={v.id} key={v.id}>
                                                    {v.name}
                                                </option>
                                            ))}
                                        </select>
                                    ) : s.action === 'external_approval' ? (
                                        <textarea
                                            aria-label="External action configuration"
                                            placeholder={'{"tool":"example","arguments":{"sku":"A"}}'}
                                            value={s.value}
                                            onChange={(e) => step(i, { value: e.target.value })}
                                        />
                                    ) : (
                                        s.action !== 'hold' && (
                                            <input
                                                aria-label="Action value"
                                                value={s.value}
                                                onChange={(e) => step(i, { value: e.target.value })}
                                            />
                                        )
                                    )}
                                    <button className="cc-btn secondary" onClick={() => move(i, -1)}>
                                        Up
                                    </button>
                                    <button className="cc-btn secondary" onClick={() => move(i, 1)}>
                                        Down
                                    </button>
                                    <button
                                        className="cc-btn secondary"
                                        onClick={() => patch({ steps: r.steps.filter((_, j) => j !== i) })}
                                    >
                                        Remove
                                    </button>
                                </div>
                            </div>
                        ))}
                        <button
                            className="cc-btn secondary"
                            disabled={r.steps.length >= 6}
                            onClick={() => patch({ steps: [...r.steps, { action: 'add_label', value: '' }] })}
                        >
                            Add action
                        </button>
                    </>
                )}
                <label className="cc-field">
                    <input type="checkbox" checked={r.enabled} onChange={(e) => patch({ enabled: e.target.checked })} />{' '}
                    Enable rule
                </label>
                <button
                    className="cc-btn"
                    onClick={() =>
                        router.post(
                            '/admin/automation',
                            { revision: entry?.revision ?? '', snapshot: JSON.stringify(r) },
                            { preserveState: false },
                        )
                    }
                >
                    Save automation
                </button>
            </Panel>
            <Panel title="Recent runs">
                {(p.runs ?? []).map((v, i) => (
                    <p key={i}>
                        {v.created_at} · {v.rule_id} · <Status value={v.state} />
                    </p>
                ))}
            </Panel>
        </>
    );
}
function Analytics(p: Props) {
    const r = p.report;
    const simple = useUiMode(p.role) === 'simple';
    const [rates, setRates] = useState<Record<string, { input: string; output: string }>>({});
    if (simple) return <SimpleReports report={r} />;
    if (!r) return <Empty>No report.</Empty>;
    const sent = (r.messages ?? []).find((v) => v.label === 'sent')?.total ?? 0,
        total = (r.messages ?? []).reduce((n, v) => n + v.total, 0),
        max = Math.max(1, ...(r.daily ?? []).map((v) => v.total));
    return (
        <>
            <PageHead
                title="Analytics"
                description="Local operational metrics; token-based estimates are not invoices."
            >
                <select value={r.days} onChange={(e) => router.get('/admin/analytics', { days: e.target.value })}>
                    {[7, 30, 90].map((v) => (
                        <option key={v} value={v}>
                            {v} days
                        </option>
                    ))}
                </select>
            </PageHead>
            <div className="cc-grid">
                <Metric label="Incoming turns" value={total} note="Selected period" />
                <Metric label="Confirmed replies" value={sent} note="Verified delivery" />
                <Metric label="Conversations" value={r.conversations} note="Distinct scopes" />
                <Metric
                    label="LLM calls"
                    value={(r.usage ?? []).reduce((n, v) => n + v.calls, 0)}
                    note="Provider requests"
                />
            </div>
            <div className="cc-grid">
                <Metric
                    label="CSAT"
                    value={r.csat?.responses ? Math.round((100 * r.csat.satisfied) / r.csat.responses) + '%' : '—'}
                    note={(r.csat?.responses ?? 0) + ' submitted ratings (4–5 satisfied)'}
                />
                <Metric
                    label="Average rating"
                    value={r.csat?.responses ? (r.csat.average ?? 0).toFixed(2) + '/5' : '—'}
                    note="Customer-submitted feedback"
                />
            </div>
            <Panel title="Daily message activity">
                {(r.daily ?? []).map((d) => (
                    <div className="flex items-center gap-2" key={d.day}>
                        <span className="w-24 text-xs">{d.day.slice(5)}</span>
                        <div className="flex-1 h-3 rounded bg-neutral-100">
                            <div
                                className="h-3 rounded bg-neutral-700"
                                style={{ width: (100 * d.total) / max + '%' }}
                            />
                        </div>
                        <span className="text-xs">
                            {d.sent}/{d.total}
                        </span>
                    </div>
                ))}
            </Panel>
            <div className="cc-grid">
                {[
                    ['Delivery states', r.messages],
                    ['Replies by agent', r.agents],
                    ['Channels', r.channels],
                    ['Current CRM pipeline', r.stages],
                    ['Business request states', r.requests],
                    ['Tool execution', r.tools],
                    ['Automation runs', r.automations],
                    ['Pipeline transitions', r.transitions ?? []],
                    ['Distinct contacts reaching Customer by gateway', r.converted ?? []],
                ].map(([title, rows]) => (
                    <Panel key={title as string} title={title as string}>
                        {((rows as Count[]) ?? []).map((v) => (
                            <div className="flex justify-between" key={v.label}>
                                <span>{v.label}</span>
                                <strong>{v.total}</strong>
                            </div>
                        ))}
                    </Panel>
                ))}
            </div>
            <Panel
                title="AI usage and estimated cost"
                description="Enter USD rates per million input/output tokens for each provider/model; estimates exclude unreported tokens and embedding charges."
            >
                <div className="cc-table">
                    <table>
                        <thead>
                            <tr>
                                <th>Provider / model</th>
                                <th>Calls / HTTP errors</th>
                                <th>Tokens in / out</th>
                                <th>Avg ms</th>
                                <th>Input rate</th>
                                <th>Output rate</th>
                                <th>Estimated USD</th>
                            </tr>
                        </thead>
                        <tbody>
                            {(r.usage ?? []).map((v) => {
                                const k = v.provider + '/' + v.model,
                                    rate = rates[k] ?? { input: '', output: '' };
                                return (
                                    <tr key={k}>
                                        <td>{k}</td>
                                        <td>
                                            {v.calls} / {v.errors}
                                        </td>
                                        <td>
                                            {v.input_tokens} / {v.output_tokens}
                                        </td>
                                        <td>{Math.round(v.average_ms)}</td>
                                        <td>
                                            <input
                                                aria-label="Input rate"
                                                type="number"
                                                min="0"
                                                value={rate.input}
                                                onChange={(e) =>
                                                    setRates((old) => ({
                                                        ...old,
                                                        [k]: { ...rate, input: e.target.value },
                                                    }))
                                                }
                                            />
                                        </td>
                                        <td>
                                            <input
                                                aria-label="Output rate"
                                                type="number"
                                                min="0"
                                                value={rate.output}
                                                onChange={(e) =>
                                                    setRates((old) => ({
                                                        ...old,
                                                        [k]: { ...rate, output: e.target.value },
                                                    }))
                                                }
                                            />
                                        </td>
                                        <td>
                                            {rate.input !== '' && rate.output !== ''
                                                ? (
                                                      (v.input_tokens * Math.max(0, Number(rate.input)) +
                                                          v.output_tokens * Math.max(0, Number(rate.output))) /
                                                      1e6
                                                  ).toFixed(4)
                                                : '—'}
                                        </td>
                                    </tr>
                                );
                            })}
                        </tbody>
                    </table>
                </div>
            </Panel>
        </>
    );
}
function Workspaces(p: Props) {
    return (
        <>
            <PageHead
                title="Workspaces"
                description="Switch between isolated installations. Each requires its own login."
            />
            <Panel title="Configured workspace directory">
                {(p.workspaces ?? []).length === 0 ? (
                    <Empty>Configure CHICHI_WORKSPACE_DIRECTORY on this installation.</Empty>
                ) : (
                    (p.workspaces ?? []).map((v) => (
                        <div className="cc-card" key={v.name}>
                            <h3>{v.name}</h3>
                            <a href={v.url} rel="noopener noreferrer">
                                {v.url}
                            </a>
                        </div>
                    ))
                )}
            </Panel>
        </>
    );
}
export default function Platform(p: Props) {
    const simple = useUiMode(p.role) === 'simple';
    const simpleResult: Record<string, string> = {
        saved: 'Your changes were saved.',
        updated: 'Your changes were saved.',
        consent_updated: 'Consent updated.',
        team_saved: 'Team saved.',
        team_assigned: 'Assignment saved.',
    };
    const resultText = simple ? simpleResult[p.result ?? ''] : p.result;
    const pageTitle: Record<string, string> = {
        crm: 'Customers',
        automation: 'Automation',
        analytics: 'Reports',
        tools: 'Custom tools',
        workspaces: 'Workspaces',
    };
    return (
        <Workspace role={p.role} section={p.section} business={p.business}>
            <Head title={'ChiChi — ' + (pageTitle[p.section] ?? p.section)} />
            {resultText && !simple && (
                <p role="status" className="cc-notice">
                    {resultText}
                </p>
            )}
            {p.section === 'tools' ? (
                <Tools {...p} />
            ) : p.section === 'crm' ? (
                <CRM {...p} />
            ) : p.section === 'automation' ? (
                <Automation {...p} />
            ) : p.section === 'workspaces' ? (
                <Workspaces {...p} />
            ) : (
                <Analytics {...p} />
            )}
        </Workspace>
    );
}
