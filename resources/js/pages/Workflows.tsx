import { Head, router } from '@inertiajs/react';
import { useEffect, useState } from 'react';
import { Workspace, PageHead, Panel, Empty, Status } from '../components/Workspace';

type WorkflowSummary = {
    id: string;
    workspace: string;
    name: string;
    latest_version: number;
    active_version: number;
    updated_at: string;
};
type Template = {
    id: string;
    name: string;
    description: string;
    category: string;
    definition: Record<string, unknown>;
};
type Approval = {
    id: string;
    run_id: string;
    node_id: string;
    status: string;
    request?: Record<string, unknown>;
    expires_at: string;
    created_at: string;
};
type RunSummary = {
    id: string;
    workflow_id: string;
    workflow_version: number;
    status: string;
    waiting_node?: string;
    approval_id?: string;
    updated_at: string;
};
type NodeType = {
    type: string;
    category: string;
    title: string;
    description: string;
    inputs: string[];
    outputs: string[];
    required_config?: string[];
    side_effect?: boolean;
};
type History = { version: number; author?: string; changelog?: string; checksum: string; created_at: string };
type Props = {
    role: string;
    enabled?: boolean;
    durable_enabled?: boolean;
    workflows?: WorkflowSummary[];
    templates?: Template[];
    agents?: { id: string; name: string; description?: string }[];
    approvals?: Approval[];
    runs?: RunSummary[];
    node_types?: NodeType[];
    node_status?: Record<string, string>;
    result?: string;
};

const newWorkflow = JSON.stringify(
    {
        schema_version: 'chichi.workflow/v1',
        id: 'new-workflow',
        workspace: 'default',
        name: 'New Workflow',
        description: '',
        trigger: { type: 'incoming_message' },
        nodes: [
            { id: 'start', type: 'incoming_message', name: 'Incoming message', position: { x: 40, y: 120 } },
            {
                id: 'agent',
                type: 'agent',
                name: 'AI assistant',
                config: { agent_id: 'template-customer-support-assistant', read_only: true },
                position: { x: 300, y: 120 },
            },
            { id: 'end', type: 'end', name: 'End', position: { x: 560, y: 120 } },
        ],
        edges: [
            { from: 'start', from_port: 'out', to: 'agent', to_port: 'in' },
            { from: 'agent', from_port: 'out', to: 'end', to_port: 'in' },
        ],
        limits: { max_steps: 20, max_parallel: 2, max_duration_ms: 45000 },
        permissions: {},
    },
    null,
    2,
);

function csrfHeaders() {
    const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
    return {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
        'X-XSRF-TOKEN': decodeURIComponent(cookie?.slice(11) ?? ''),
    };
}

export default function Workflows(p: Props) {
    const enabled = p.enabled !== false;
    const durable = enabled && p.durable_enabled !== false;
    const [selected, setSelected] = useState(''),
        [definition, setDefinition] = useState(newWorkflow),
        [expected, setExpected] = useState(0),
        [history, setHistory] = useState<History[]>([]),
        [changelog, setChangelog] = useState('');
    const [templateId, setTemplateId] = useState(''),
        [importText, setImportText] = useState(''),
        [error, setError] = useState(''),
        [result, setResult] = useState(p.result ?? '');
    const [runInput, setRunInput] = useState('{"message":"Hello"}'),
        [runResult, setRunResult] = useState(''),
        [debug, setDebug] = useState(''),
        [busy, setBusy] = useState(false);

    async function loadDetail(id: string) {
        setError('');
        if (!id) {
            setSelected('');
            setExpected(0);
            setHistory([]);
            return;
        }
        try {
            const res = await fetch('/admin/workflows/detail?id=' + encodeURIComponent(id), {
                credentials: 'same-origin',
                headers: { Accept: 'application/json' },
            });
            const v = await res.json();
            if (!res.ok) throw Error(v.error ?? 'Unable to load workflow');
            setSelected(id);
            setExpected(v.active_version ?? 0);
            setHistory(v.history ?? []);
            setDefinition(JSON.stringify(v.definition, null, 2));
            setChangelog('');
            setRunResult('');
            setDebug('');
        } catch (e) {
            setError(e instanceof Error ? e.message : 'Unable to load workflow');
        }
    }
    function pickTemplate(id: string) {
        setTemplateId(id);
        const t = (p.templates ?? []).find((x) => x.id === id);
        if (!t) return;
        const d = JSON.parse(JSON.stringify(t.definition)) as Record<string, unknown>;
        d.version = 0;
        setSelected('');
        setExpected(0);
        setHistory([]);
        setDefinition(JSON.stringify(d, null, 2));
        setChangelog('Created from template ' + t.name);
    }
    function parseDefinition() {
        try {
            const obj = JSON.parse(definition) as Record<string, unknown>;
            if (!obj || typeof obj !== 'object' || Array.isArray(obj)) throw Error();
            setError('');
            return obj;
        } catch {
            setError('Definition must be a valid JSON object.');
            return null;
        }
    }
    function publish() {
        const obj = parseDefinition();
        if (!obj) return;
        if (!window.confirm('Publish this workflow as a new immutable version?')) return;
        router.post(
            '/admin/workflows',
            { action: 'publish', id: String(obj.id ?? ''), snapshot: JSON.stringify(obj), changelog, expected },
            { preserveState: false, onStart: () => setBusy(true), onFinish: () => setBusy(false) },
        );
    }
    function rollback(version: number) {
        if (
            !selected ||
            !window.confirm(
                'Make version ' + version + ' the active version? Existing immutable versions are retained.',
            )
        )
            return;
        router.post(
            '/admin/workflows',
            { action: 'rollback', id: selected, target: version },
            { preserveState: false },
        );
    }
    function importBundle() {
        if (!importText.trim()) return;
        if (
            !window.confirm(
                'Import and publish validated workflow definitions from this bundle? No secrets are accepted.',
            )
        )
            return;
        router.post('/admin/workflows', { action: 'import', snapshot: importText }, { preserveState: false });
    }
    async function runTest() {
        const obj = parseDefinition();
        if (!obj || !selected) return;
        setBusy(true);
        setError('');
        setRunResult('');
        try {
            const res = await fetch('/admin/workflows/run', {
                method: 'POST',
                credentials: 'same-origin',
                headers: csrfHeaders(),
                body: JSON.stringify({
                    id: selected,
                    version: expected,
                    context: '',
                    input: runInput,
                    idempotency_key: '',
                    dry_run: true,
                }),
            });
            const v = await res.json();
            if (!res.ok) throw Error(v.error ?? 'Run failed');
            setRunResult(JSON.stringify(v.run, null, 2));
            if (v.run?.run_id) void loadDebug(v.run.run_id);
        } catch (e) {
            setError(e instanceof Error ? e.message : 'Run failed');
        } finally {
            setBusy(false);
        }
    }
    async function loadDebug(id: string) {
        setDebug('');
        try {
            const res = await fetch('/admin/workflows/run?id=' + encodeURIComponent(id), {
                credentials: 'same-origin',
                headers: { Accept: 'application/json' },
            });
            const v = await res.json();
            if (!res.ok) throw Error(v.error ?? 'Run not found');
            setDebug(JSON.stringify(v, null, 2));
        } catch (e) {
            setError(e instanceof Error ? e.message : 'Debug fetch failed');
        }
    }
    function approval(a: Approval, action: 'approve' | 'reject') {
        const word = action === 'approve' ? 'APPROVE' : 'REJECT';
        if (window.prompt('Review request and run state. Type ' + word + ' to confirm.') !== word) return;
        router.post(
            '/admin/workflows/approvals',
            { action, approval_id: a.id, run_id: a.run_id, confirmation: word },
            { preserveState: false },
        );
    }
    useEffect(() => {
        if (!enabled) return;
        const params = new URLSearchParams(window.location.search);
        const id = params.get('id');
        if (id) void loadDetail(id);
    }, [enabled]);

    if (!enabled)
        return (
            <Workspace role={p.role} section="workflows">
                <Head title="ChiChi · Workflow Studio" />
                <PageHead
                    title="Workflow Studio"
                    description="Versioned visual AI workflow orchestration. Feature-flagged for staged rollout."
                />
                <Panel title="Workflow Studio is disabled">
                    <p>
                        Set <code>CHICHI_WORKFLOW_STUDIO_ENABLED=true</code> after sandbox acceptance to enable
                        definitions, validation, durable runs and approval handling. Existing CRM automation remains
                        unchanged.
                    </p>
                </Panel>
            </Workspace>
        );

    return (
        <Workspace role={p.role} section="workflows">
            <Head title="ChiChi · Workflow Studio" />
            <PageHead
                title="Workflow Studio"
                description="Versioned, bounded AI workflows with validation, debugging, human approval and durable checkpoints."
            />
            {result && <p role="status">Workflow: {result}</p>}
            {error && (
                <p role="alert" className="cc-notice error">
                    {error}
                </p>
            )}
            {!durable && (
                <div role="alert" className="cc-notice">
                    Workflow durable execution is disabled. Set <code>CHICHI_WORKFLOW_DURABLE_ENABLED=true</code> to
                    run, debug or approve workflows. Publishing, rollback, export and import remain available.
                </div>
            )}
            <Panel
                title="Workflows"
                description="Published versions are immutable. Rollback switches the active version without deleting history."
            >
                {!(p.workflows ?? []).length ? (
                    <Empty>No workflows published yet. Create from a template or JSON definition below.</Empty>
                ) : (
                    <div className="cc-table">
                        <table>
                            <thead>
                                <tr>
                                    <th>Name / ID</th>
                                    <th>Active</th>
                                    <th>Latest</th>
                                    <th>Updated</th>
                                    <th />
                                </tr>
                            </thead>
                            <tbody>
                                {(p.workflows ?? []).map((w) => (
                                    <tr key={w.id}>
                                        <td>
                                            <strong>{w.name}</strong>
                                            <p className="cc-hint">{w.id}</p>
                                        </td>
                                        <td>v{w.active_version}</td>
                                        <td>v{w.latest_version}</td>
                                        <td>{new Date(w.updated_at).toLocaleString()}</td>
                                        <td>
                                            <button className="cc-btn secondary" onClick={() => void loadDetail(w.id)}>
                                                Edit / versions
                                            </button>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
            </Panel>
            <Panel
                title={selected ? 'Edit ' + selected : 'Create workflow'}
                description="Definitions use chichi.workflow/v1. Side effects require allow_external_mutations and a human_approval node; literal secrets are rejected."
            >
                <div className="cc-grid">
                    <label className="cc-field">
                        Start from template
                        <select value={templateId} onChange={(e) => pickTemplate(e.target.value)}>
                            <option value="">Choose a template</option>
                            {(p.templates ?? []).map((t) => (
                                <option key={t.id} value={t.id}>
                                    {t.name} · {t.category}
                                </option>
                            ))}
                        </select>
                    </label>
                    <label className="cc-field">
                        Changelog
                        <input
                            value={changelog}
                            maxLength={500}
                            onChange={(e) => setChangelog(e.target.value)}
                            placeholder="What changed in this version?"
                        />
                    </label>
                </div>
                {!!p.agents?.length && (
                    <details className="cc-hint" style={{ marginBottom: 12 }}>
                        <summary>
                            Configured agents ({p.agents.length}) — use these IDs for <code>agent_id</code>
                        </summary>
                        <ul className="cc-agent-list">
                            {p.agents.map((a) => (
                                <li key={a.id}>
                                    <code>{a.id}</code> — {a.name}
                                    {a.description ? ' · ' + a.description : ''}
                                </li>
                            ))}
                        </ul>
                    </details>
                )}
                <label className="cc-field">
                    Versioned JSON definition
                    <textarea
                        rows={18}
                        className="font-mono text-xs"
                        spellCheck={false}
                        value={definition}
                        onChange={(e) => setDefinition(e.target.value)}
                    />
                </label>
                <div className="cc-actions">
                    <button className="cc-btn" disabled={busy} onClick={publish}>
                        {selected ? 'Publish new version' : 'Publish workflow'}
                    </button>
                    {selected && (
                        <button
                            className="cc-btn secondary"
                            onClick={() =>
                                window.open('/admin/workflows/export?id=' + encodeURIComponent(selected), '_blank')
                            }
                        >
                            Export JSON
                        </button>
                    )}
                    {!selected && (
                        <button
                            className="cc-btn secondary"
                            onClick={() => window.open('/admin/workflows/export', '_blank')}
                        >
                            Export active workflows
                        </button>
                    )}
                    {selected && durable && (
                        <button className="cc-btn secondary" disabled={busy} onClick={() => void runTest()}>
                            {busy ? 'Running…' : 'Run test'}
                        </button>
                    )}
                </div>
                {selected && (
                    <div className="mt-4">
                        <h3>Immutable version history</h3>
                        {history.length === 0 ? (
                            <Empty>No history available.</Empty>
                        ) : (
                            history.map((h) => (
                                <div key={h.version} className="cc-card">
                                    <strong>v{h.version}</strong> · {h.author || 'unknown author'} ·{' '}
                                    {new Date(h.created_at).toLocaleString()}
                                    <p>{h.changelog || 'No changelog.'}</p>
                                    <p className="cc-hint font-mono">{h.checksum.slice(0, 16)}…</p>
                                    {h.version !== expected && (
                                        <button className="cc-btn secondary" onClick={() => rollback(h.version)}>
                                            Activate v{h.version}
                                        </button>
                                    )}
                                    {h.version === expected && <Status value="active" />}
                                </div>
                            ))
                        )}
                    </div>
                )}
                {selected && durable && (
                    <div className="mt-4">
                        <h3>Test run input (JSON object)</h3>
                        <label className="cc-field">
                            Input
                            <textarea rows={4} value={runInput} onChange={(e) => setRunInput(e.target.value)} />
                        </label>
                        <p className="cc-hint">
                            Playground-style manual run uses the saved active version when version matches; no outbound
                            messaging is sent. External side-effect nodes fail unless an approved handler is configured.
                        </p>
                        {runResult && <pre className="whitespace-pre-wrap text-xs">{runResult}</pre>}
                    </div>
                )}
            </Panel>
            {durable && (
                <Panel
                    title="Pending approvals"
                    description="Human approval pauses durably. Review request and run state before confirming."
                >
                    {!(p.approvals ?? []).length ? (
                        <Empty>No pending approvals.</Empty>
                    ) : (
                        (p.approvals ?? []).map((a) => (
                            <div className="cc-card" key={a.id}>
                                <strong>{a.node_id}</strong> · run <code>{a.run_id}</code> · expires{' '}
                                {new Date(a.expires_at).toLocaleString()}
                                <pre className="whitespace-pre-wrap text-xs">
                                    {JSON.stringify(a.request ?? {}, null, 2)}
                                </pre>
                                <div className="cc-actions">
                                    <button className="cc-btn" onClick={() => approval(a, 'approve')}>
                                        Approve
                                    </button>
                                    <button className="cc-btn secondary" onClick={() => approval(a, 'reject')}>
                                        Reject
                                    </button>
                                    <button className="cc-btn secondary" onClick={() => void loadDebug(a.run_id)}>
                                        Inspect run
                                    </button>
                                </div>
                            </div>
                        ))
                    )}
                </Panel>
            )}
            {durable && (
                <Panel
                    title="Recent runs"
                    description="Open a run to inspect status, checkpoints and redacted execution events."
                >
                    {!(p.runs ?? []).length ? (
                        <Empty>No workflow runs recorded.</Empty>
                    ) : (
                        <div className="cc-table">
                            <table>
                                <thead>
                                    <tr>
                                        <th>Run</th>
                                        <th>Workflow</th>
                                        <th>Status</th>
                                        <th>Updated</th>
                                        <th />
                                    </tr>
                                </thead>
                                <tbody>
                                    {(p.runs ?? []).map((r) => (
                                        <tr key={r.id}>
                                            <td className="font-mono text-xs">{r.id.slice(0, 12)}…</td>
                                            <td>
                                                {r.workflow_id} · v{r.workflow_version}
                                            </td>
                                            <td>
                                                <Status value={r.status} />
                                            </td>
                                            <td>{new Date(r.updated_at).toLocaleString()}</td>
                                            <td>
                                                <button
                                                    className="cc-btn secondary"
                                                    onClick={() => void loadDebug(r.id)}
                                                >
                                                    Debug
                                                </button>
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    )}
                    {debug && <pre className="whitespace-pre-wrap text-xs mt-3">{debug}</pre>}
                </Panel>
            )}
            <Panel
                title="Import reviewed bundle"
                description="Only versioned chichi.workflow.bundle/v1 JSON without literal secrets is accepted."
            >
                <textarea
                    rows={7}
                    className="font-mono text-xs"
                    value={importText}
                    onChange={(e) => setImportText(e.target.value)}
                    placeholder='{"bundle_version":"chichi.workflow.bundle/v1","workflows":[]}'
                />
                <div className="cc-actions">
                    <button className="cc-btn secondary" disabled={busy || !importText.trim()} onClick={importBundle}>
                        Validate & import
                    </button>
                </div>
            </Panel>
            <Panel
                title="Node registry"
                description="Typed workflow nodes. Nodes without a configured application handler fail explicitly rather than faking success."
            >
                <div className="cc-table">
                    <table>
                        <thead>
                            <tr>
                                <th>Type</th>
                                <th>Category</th>
                                <th>Execution status</th>
                                <th>Inputs → outputs</th>
                                <th>Required config</th>
                                <th>Side effect</th>
                            </tr>
                        </thead>
                        <tbody>
                            {(p.node_types ?? []).map((n) => (
                                <tr key={n.type}>
                                    <td>
                                        <strong>{n.title}</strong>
                                        <p className="cc-hint">{n.type}</p>
                                    </td>
                                    <td>{n.category}</td>
                                    <td>
                                        <Status
                                            value={
                                                p.node_status?.[n.type] === 'executable'
                                                    ? 'completed'
                                                    : p.node_status?.[n.type] === 'requires_integration'
                                                      ? 'paused'
                                                      : 'failed'
                                            }
                                        />{' '}
                                        <span className="cc-hint">{p.node_status?.[n.type] ?? 'unsupported'}</span>
                                    </td>
                                    <td>
                                        {n.inputs.join(', ')} → {n.outputs.join(', ')}
                                    </td>
                                    <td>{(n.required_config ?? []).join(', ') || '—'}</td>
                                    <td>{n.side_effect ? 'Approval/permission required' : 'No'}</td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>
            </Panel>
        </Workspace>
    );
}
