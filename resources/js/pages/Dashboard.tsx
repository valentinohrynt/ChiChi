import { Head, Link, useForm, router } from '@inertiajs/react';
import { useState, useEffect } from 'react';
import Overview from '../components/Overview';
import GatewayEditor from '../components/GatewayEditor';
import FeatureFlags, { type FeatureFlag } from '../components/FeatureFlags';
import type { ComponentProps } from 'react';
import {
    Workspace,
    PageHead,
    Panel,
    Metric,
    Status,
    Empty,
    allowsSection,
    titles,
    hrefFor,
} from '../components/Workspace';
type State = { status: string; total: number };
type Gateway = {
    id: string;
    type: string;
    enabled: boolean;
    auto_read: boolean;
    auto_typing: boolean;
    presence: boolean;
    media: boolean;
    allowed: number;
};
type Row = { id: number; gateway: string; scope: string; status: string; created_at: string };
type Offering = {
    sku: string;
    name: string;
    kind: string;
    category: string;
    description: string;
    price_minor: number | null;
    currency: string;
    stock: number | null;
    published: boolean;
    image_hash: string | null;
};
type Knowledge = { slug: string; title: string; body: string; published: boolean };
type Settings = { provider: string; model: string; business: string; has_key: boolean; revision: string };
type Usage = {
    provider: string;
    model: string;
    calls: number;
    inputs: number | null;
    outputs: number | null;
    latency: number;
};
interface Props {
    index_runs: { id: string; status: string; items: number; updated_at: string }[];
    operators: { username: string; role: string; enabled: boolean }[];
    operation: string;
    gateway_settings: ComponentProps<typeof GatewayEditor>['connections'];
    gateway_revision: string;
    gateway_save: string;
    probe_status: string;
    role: string;
    section: string;
    usage: Usage[] | null;
    live: boolean;
    config_invalid: boolean;
    counts: State[] | null;
    gateways: Gateway[] | null;
    rows: Row[] | null;
    offerings: Offering[] | null;
    knowledge: Knowledge[] | null;
    settings: Settings;
    catalog_total: number;
    published_total: number;
    indexed_total: number;
    knowledge_total: number;
    vector_enabled: boolean;
    memory_enabled: boolean;
    retention_days: number;
    requests_enabled: boolean;
    feature_flags?: FeatureFlag[];
    feature_flags_revision?: string;
    feature_flags_locked?: boolean;
    features_saved?: string;
    features_error?: string;
}
const fmt = (n: number) => new Intl.NumberFormat().format(n);
const yes = (v: boolean) => (v ? 'Enabled' : 'Disabled');
export default function Dashboard(p: Props) {
    const section = Object.hasOwn(titles, p.section) && allowsSection(p.role, p.section) ? p.section : 'overview';
    const rows = p.rows ?? [],
        counts = p.counts ?? [],
        gateways = p.gateways ?? [],
        offerings = p.offerings ?? [],
        knowledge = p.knowledge ?? [],
        usage = p.usage ?? [];
    const total = counts.reduce((a, c) => a + c.total, 0),
        sent = counts.find((c) => c.status === 'sent')?.total ?? 0,
        pending = counts
            .filter((c) => ['pending', 'ready', 'manual_ready', 'sending'].includes(c.status))
            .reduce((a, c) => a + c.total, 0);
    const [search, setSearch] = useState(''),
        [state, setState] = useState('all');
    const form = useForm({
        provider: p.settings.provider,
        model: p.settings.model,
        key: '',
        business: p.settings.business,
        revision: p.settings.revision,
    });
    useEffect(() => {
        form.setData('revision', p.settings.revision);
    }, [p.settings.revision]);
    const index = useForm({ limit: 100, force: false });
    const image = useForm<{ sku: string; file: File | null }>({ sku: '', file: null });
    const operator = useForm({ username: '', role: 'support', password: '', action: 'save' });
    const importForm = useForm({ snapshot: '' });
    const k = useForm({ slug: '', title: '', body: '', published: true });
    const o = useForm({
        sku: '',
        name: '',
        category: '',
        kind: 'product',
        description: '',
        price: '',
        currency: 'IDR',
        stock: '',
        published: true,
    });
    const [editing, setEditing] = useState(false);
    const filter = (v: string) => v.toLowerCase().includes(search.toLowerCase());
    function editOffering(x: Offering) {
        o.setData({
            sku: x.sku,
            name: x.name,
            category: x.category,
            kind: x.kind,
            description: x.description,
            price: x.price_minor === null ? '' : (x.price_minor / 100).toFixed(2),
            currency: x.currency,
            stock: x.stock === null ? '' : String(x.stock),
            published: x.published,
        });
        setEditing(true);
    }
    function saveOffering() {
        const price = o.data.price.trim(),
            stock = o.data.stock.trim();
        importForm.transform(() => ({
            snapshot: JSON.stringify({
                offerings: [
                    { ...o.data, price: price === '' ? null : price, stock: stock === '' ? null : Number(stock) },
                ],
                knowledge: [],
            }),
        }));
        importForm.post('/admin/catalog?section=catalog', {
            onSuccess: () => {
                o.reset();
                setEditing(false);
            },
        });
    }
    function saveKnowledge() {
        importForm.transform(() => ({ snapshot: JSON.stringify({ offerings: [], knowledge: [k.data] }) }));
        importForm.post('/admin/catalog?section=knowledge', { onSuccess: () => k.reset() });
    }
    const importPanel = (
        <Panel title="Import snapshot" description="Approved JSON only. Upsert by exact SKU or knowledge slug.">
            <form
                onSubmit={(e) => {
                    e.preventDefault();
                    importForm.transform((data) => data);
                    importForm.post('/admin/catalog?section=' + section, { onSuccess: () => importForm.reset() });
                }}
            >
                <textarea
                    className="cc-input min-h-28 font-mono"
                    value={importForm.data.snapshot}
                    onChange={(e) => importForm.setData('snapshot', e.target.value)}
                    required
                    placeholder='{"offerings":[],"knowledge":[]}'
                />
                <div className="cc-actions">
                    <button className="cc-btn" disabled={importForm.processing}>
                        Import / update
                    </button>
                </div>
            </form>
        </Panel>
    );
    const settingsPanel = (
        <Panel
            title="Provider configuration"
            description="Encrypted runtime settings override ENV on the next turn. Existing API keys are not rendered."
        >
            <form
                onSubmit={(e) => {
                    e.preventDefault();
                    form.post('/admin/settings', { onSuccess: () => form.reset('key') });
                }}
            >
                <div className="cc-grid">
                    <label className="cc-field">
                        Business name
                        <input
                            value={form.data.business}
                            onChange={(e) => form.setData('business', e.target.value)}
                            required
                        />
                    </label>
                    <label className="cc-field">
                        Provider
                        <select
                            value={form.data.provider}
                            onChange={(e) =>
                                form.setData({ ...form.data, provider: e.target.value, model: '', key: '' })
                            }
                        >
                            {['openrouter', 'openai', 'gemini'].map((v) => (
                                <option key={v}>{v}</option>
                            ))}
                        </select>
                    </label>
                    <label className="cc-field">
                        Model ID
                        <input
                            value={form.data.model}
                            onChange={(e) => form.setData('model', e.target.value)}
                            required
                            placeholder="vendor/model-id"
                        />
                    </label>
                    <label className="cc-field">
                        API key
                        <input
                            type="password"
                            autoComplete="new-password"
                            value={form.data.key}
                            placeholder={
                                p.settings.has_key && p.settings.provider === form.data.provider
                                    ? 'Stored — leave blank to retain'
                                    : 'Enter API key'
                            }
                            onChange={(e) => form.setData('key', e.target.value)}
                        />
                    </label>
                </div>
                <div className="cc-actions">
                    <button
                        type="button"
                        className="cc-btn secondary"
                        disabled={form.processing || !form.data.model}
                        onClick={() => form.post('/admin/settings/probe', { preserveState: true })}
                    >
                        Test connection
                    </button>
                    <button className="cc-btn" disabled={form.processing}>
                        {form.processing ? 'Processing…' : 'Save settings'}
                    </button>
                </div>
            </form>
            <p className="cc-hint mt-3">
                OpenRouter requires tool calling and zero data retention. Saving settings sends no customer content.
                Test connection makes one synthetic provider request; charges or quota may apply.
            </p>
            {['ok', 'failed', 'stale'].includes(p.probe_status) && (
                <div role="status" className={'cc-notice ' + (p.probe_status === 'ok' ? '' : 'error')}>
                    {p.probe_status === 'ok'
                        ? 'Tool calling verified. Settings not saved.'
                        : p.probe_status === 'stale'
                          ? 'Settings changed. Reload before testing.'
                          : 'Provider test failed. Check model, key, quota and privacy-compatible routing.'}
                </div>
            )}
        </Panel>
    );
    const messages = (list: Row[]) => (
        <div className="cc-table">
            <table>
                <thead>
                    <tr>
                        <th>Conversation</th>
                        <th>Gateway</th>
                        <th>Delivery state</th>
                        <th>Received</th>
                        <th />
                    </tr>
                </thead>
                <tbody>
                    {list.map((m) => (
                        <tr key={m.id}>
                            <td className="font-mono">•••• {m.scope}</td>
                            <td>{m.gateway}</td>
                            <td>
                                <Status value={m.status} />
                            </td>
                            <td>{new Date(m.created_at).toLocaleString()}</td>
                            <td>
                                <Link href={'/admin/messages/' + m.id}>Open history</Link>
                            </td>
                        </tr>
                    ))}
                </tbody>
            </table>
            {!list.length && <Empty>No messages found.</Empty>}
        </div>
    );
    return (
        <Workspace role={p.role} section={section} business={p.settings.business} gateways={gateways.map((g) => g.id)}>
            <Head title={'ChiChi — ' + titles[section]} />
            {['saved', 'queued', 'failed'].includes(p.operation) && (
                <div role="status" className={'cc-notice ' + (p.operation === 'failed' ? 'error' : '')}>
                    {p.operation === 'saved'
                        ? 'Saved successfully.'
                        : p.operation === 'queued'
                          ? 'Indexing job queued.'
                          : 'Operation rejected or unavailable.'}
                </div>
            )}
            {section === 'overview' && (
                <>
                    {p.role === 'admin' && (p.config_invalid || !p.live) && (
                        <div className={'cc-notice' + (p.config_invalid ? ' error' : '')}>
                            {p.config_invalid
                                ? 'Gateway configuration is invalid.'
                                : 'Messaging disabled — configure a test gateway before enabling live processing.'}
                        </div>
                    )}
                    <Overview
                        role={p.role}
                        rows={rows}
                        gateways={gateways}
                        published={p.published_total}
                        catalog={p.catalog_total}
                        indexed={p.indexed_total}
                        knowledge={p.knowledge_total}
                    />
                </>
            )}
            {section === 'conversations' && (
                <>
                    <PageHead
                        title="Conversations"
                        description="Inspect the latest 30 messages, delivery states and conversation history."
                    />
                    <Panel title="Unified inbox">
                        <div className="cc-grid">
                            <input
                                className="cc-input"
                                placeholder="Search gateway or scope…"
                                value={search}
                                onChange={(e) => setSearch(e.target.value)}
                            />
                            <select className="cc-input" value={state} onChange={(e) => setState(e.target.value)}>
                                <option value="all">All states</option>
                                {counts.map((c) => (
                                    <option key={c.status}>{c.status}</option>
                                ))}
                            </select>
                        </div>
                        {messages(
                            rows.filter(
                                (m) =>
                                    filter(m.gateway + ' ' + m.scope + ' ' + m.id) &&
                                    (state === 'all' || m.status === state),
                            ),
                        )}
                    </Panel>
                    <Panel title="History & retention">
                        <dl className="cc-detail">
                            <dt>Older context</dt>
                            <dd>{yes(p.memory_enabled)}</dd>
                            <dt>Retention</dt>
                            <dd>{p.retention_days ? p.retention_days + ' days' : 'Disabled'}</dd>
                        </dl>
                        <p className="cc-hint mt-3">
                            Individual conversations can be erased by an administrator after resolving outstanding
                            deliveries. Retention is currently configured through ENV.
                        </p>
                    </Panel>
                </>
            )}
            {section === 'catalog' && (
                <>
                    <PageHead
                        title="Products & services"
                        description="Maintain your business offerings and publication status."
                    />
                    <Panel title={editing ? 'Edit offering' : 'Add offering'}>
                        <form
                            onSubmit={(e) => {
                                e.preventDefault();
                                saveOffering();
                            }}
                        >
                            <div className="cc-grid">
                                {(['sku', 'name', 'category', 'currency', 'price', 'stock'] as const).map((v) => (
                                    <label key={v} className="cc-field">
                                        {v === 'price' ? 'Price (optional)' : v === 'stock' ? 'Stock (optional)' : v}
                                        <input
                                            required={['sku', 'name', 'category', 'currency'].includes(v)}
                                            readOnly={v === 'sku' && editing}
                                            value={o.data[v]}
                                            onChange={(e) => o.setData(v, e.target.value)}
                                        />
                                    </label>
                                ))}
                                <label className="cc-field">
                                    Kind
                                    <select value={o.data.kind} onChange={(e) => o.setData('kind', e.target.value)}>
                                        <option>product</option>
                                        <option>service</option>
                                    </select>
                                </label>
                                <label className="cc-field">
                                    Description
                                    <textarea
                                        value={o.data.description}
                                        onChange={(e) => o.setData('description', e.target.value)}
                                    />
                                </label>
                            </div>
                            <label className="flex gap-2 items-center">
                                <input
                                    type="checkbox"
                                    checked={o.data.published}
                                    onChange={(e) => o.setData('published', e.target.checked)}
                                />{' '}
                                Published
                            </label>
                            <div className="cc-actions">
                                <button className="cc-btn" disabled={importForm.processing}>
                                    Save offering
                                </button>
                                {editing && (
                                    <button
                                        type="button"
                                        className="cc-btn secondary"
                                        onClick={() => {
                                            o.reset();
                                            setEditing(false);
                                        }}
                                    >
                                        Cancel
                                    </button>
                                )}
                            </div>
                        </form>
                    </Panel>
                    <Panel
                        title={'Catalog · ' + fmt(p.catalog_total)}
                        description="Showing up to 100 records. Unpublished entries are not used by the AI."
                    >
                        <input
                            className="cc-input mb-3"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            placeholder="Filter displayed products…"
                        />
                        <div className="cc-table">
                            <table>
                                <thead>
                                    <tr>
                                        <th>SKU / offering</th>
                                        <th>Category</th>
                                        <th>Price</th>
                                        <th>Stock</th>
                                        <th>Status</th>
                                        <th />
                                    </tr>
                                </thead>
                                <tbody>
                                    {offerings
                                        .filter((x) => filter(x.sku + ' ' + x.name + ' ' + x.category))
                                        .map((x) => (
                                            <tr key={x.sku}>
                                                <td>
                                                    <strong>{x.name}</strong>
                                                    <p className="cc-hint">
                                                        {x.sku} · {x.kind}
                                                    </p>
                                                </td>
                                                <td>{x.category}</td>
                                                <td>
                                                    {x.price_minor === null
                                                        ? 'Quote'
                                                        : x.currency + ' ' + (x.price_minor / 100).toFixed(2)}
                                                </td>
                                                <td>{x.stock ?? '—'}</td>
                                                <td>
                                                    <Status value={x.published ? 'published' : 'unpublished'} />
                                                </td>
                                                <td>
                                                    <button
                                                        className="cc-btn secondary"
                                                        disabled={
                                                            x.price_minor !== null &&
                                                            !Number.isSafeInteger(x.price_minor)
                                                        }
                                                        onClick={() => editOffering(x)}
                                                    >
                                                        Edit
                                                    </button>
                                                </td>
                                            </tr>
                                        ))}
                                </tbody>
                            </table>
                            {!offerings.length && <Empty>No offerings yet.</Empty>}
                        </div>
                    </Panel>
                    <Panel
                        title="Product image"
                        description="Upload a validated local image (JPEG, PNG, WebP; max 5 MiB)."
                    >
                        <form
                            onSubmit={(e) => {
                                e.preventDefault();
                                image.post('/admin/catalog/image', {
                                    forceFormData: true,
                                    onSuccess: () => image.reset(),
                                });
                            }}
                        >
                            <div className="cc-grid">
                                <label className="cc-field">
                                    Exact SKU
                                    <input
                                        value={image.data.sku}
                                        onChange={(e) => image.setData('sku', e.target.value)}
                                        required
                                    />
                                </label>
                                <label className="cc-field">
                                    Image
                                    <input
                                        type="file"
                                        accept="image/jpeg,image/png,image/webp"
                                        onChange={(e) => image.setData('file', e.target.files?.[0] ?? null)}
                                        required
                                    />
                                </label>
                            </div>
                            <button className="cc-btn" disabled={image.processing}>
                                Attach image
                            </button>
                        </form>
                    </Panel>
                    {importPanel}
                </>
            )}
            {section === 'knowledge' && (
                <>
                    <PageHead
                        title="Knowledge base"
                        description="Maintain approved policies, FAQ and business information."
                    />
                    <Panel title="Create or update knowledge">
                        <form
                            onSubmit={(e) => {
                                e.preventDefault();
                                saveKnowledge();
                            }}
                        >
                            <div className="cc-grid">
                                <label className="cc-field">
                                    Slug
                                    <input
                                        value={k.data.slug}
                                        onChange={(e) => k.setData('slug', e.target.value)}
                                        required
                                    />
                                </label>
                                <label className="cc-field">
                                    Title
                                    <input
                                        value={k.data.title}
                                        onChange={(e) => k.setData('title', e.target.value)}
                                        required
                                    />
                                </label>
                            </div>
                            <label className="cc-field">
                                Content
                                <textarea
                                    rows={5}
                                    maxLength={4000}
                                    value={k.data.body}
                                    onChange={(e) => k.setData('body', e.target.value)}
                                    required
                                />
                            </label>
                            <label className="flex gap-2 items-center mt-3">
                                <input
                                    type="checkbox"
                                    checked={k.data.published}
                                    onChange={(e) => k.setData('published', e.target.checked)}
                                />{' '}
                                Published
                            </label>
                            <div className="cc-actions">
                                <button className="cc-btn" disabled={importForm.processing}>
                                    Save knowledge
                                </button>
                                <button type="button" className="cc-btn secondary" onClick={() => k.reset()}>
                                    Clear
                                </button>
                            </div>
                        </form>
                    </Panel>
                    <Panel title={'Entries · ' + fmt(p.knowledge_total)}>
                        <input
                            className="cc-input mb-3"
                            placeholder="Filter displayed entries…"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                        />
                        {knowledge
                            .filter((x) => filter(x.title + ' ' + x.slug))
                            .map((x) => (
                                <article className="border-b border-neutral-200 py-3" key={x.slug}>
                                    <div className="flex justify-between gap-2">
                                        <strong>{x.title}</strong>
                                        <Status value={x.published ? 'published' : 'unpublished'} />
                                    </div>
                                    <p className="whitespace-pre-wrap my-2 text-sm">{x.body}</p>
                                    <button className="cc-btn secondary" onClick={() => k.setData(x)}>
                                        Edit
                                    </button>
                                </article>
                            ))}
                        {!knowledge.length && <Empty>No knowledge entries yet.</Empty>}
                    </Panel>
                    {importPanel}
                </>
            )}
            {section === 'indexing' && (
                <>
                    <PageHead title="AI indexing" description="Semantic retrieval through Voyage AI and Qdrant." />
                    <div className="cc-grid">
                        <Metric
                            label="Published offerings"
                            value={fmt(p.published_total)}
                            note="Eligible for indexing"
                        />
                        <Metric label="Vector ledger" value={fmt(p.indexed_total)} note="Entries recorded locally" />
                        <Metric label="Vector retrieval" value={yes(p.vector_enabled)} note="Configuration flag" />
                    </div>
                    <Panel
                        title="Run indexing"
                        description="Index up to 100 entries per batch through the dedicated catalog queue. Service credentials come from ENV."
                    >
                        <form
                            onSubmit={(e) => {
                                e.preventDefault();
                                index.post('/admin/indexing');
                            }}
                        >
                            <div className="cc-grid">
                                <label className="cc-field">
                                    Batch limit
                                    <input
                                        type="number"
                                        min={1}
                                        max={100}
                                        value={index.data.limit}
                                        onChange={(e) => index.setData('limit', Number(e.target.value))}
                                        required
                                    />
                                </label>
                                <label className="flex gap-2 items-center">
                                    <input
                                        type="checkbox"
                                        checked={index.data.force}
                                        onChange={(e) => index.setData('force', e.target.checked)}
                                    />{' '}
                                    Force reindex (may cost more)
                                </label>
                            </div>
                            <button
                                className="cc-btn"
                                disabled={
                                    !p.vector_enabled ||
                                    index.processing ||
                                    (p.index_runs ?? []).some((r) => ['queued', 'running'].includes(r.status))
                                }
                            >
                                Start indexing
                            </button>
                        </form>
                    </Panel>
                    <Panel title="Recent indexing runs">
                        <div className="cc-actions">
                            <button className="cc-btn secondary" onClick={() => router.reload()}>
                                Refresh status
                            </button>
                        </div>
                        <div className="cc-table">
                            <table>
                                <thead>
                                    <tr>
                                        <th>Status</th>
                                        <th>Indexed</th>
                                        <th>Updated</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {(p.index_runs ?? []).map((r) => (
                                        <tr key={r.id}>
                                            <td>
                                                <Status value={r.status} />
                                            </td>
                                            <td>{r.items}</td>
                                            <td>{new Date(r.updated_at).toLocaleString()}</td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                            {!p.index_runs?.length && <Empty>No indexing runs.</Empty>}
                        </div>
                    </Panel>
                    <Panel title="Indexing commands" description="Optional CLI fallback.">
                        <pre className="bg-neutral-100 rounded-xl p-4 overflow-auto text-sm">
                            .\\chichi.exe chichi:vector-index --limit 100{'\n'}.\\chichi.exe chichi:catalog-image --sku
                            SKU --file image.jpg
                        </pre>
                        <p className="cc-hint mt-3">
                            The ledger count does not prove every embedding is current. Indexing uses the catalog queue;
                            start the supervised runtime to process it.
                        </p>
                    </Panel>
                </>
            )}
            {section === 'gateways' && (
                <>
                    <PageHead title="Gateway connections" description="WhatsApp, Instagram and custom integrations." />
                    <Panel title="Configured connections">
                        {gateways.map((g) => (
                            <article key={g.id} className="py-3 border-b border-neutral-200">
                                <div className="flex items-center justify-between">
                                    <strong>
                                        {g.id} · {g.type}
                                    </strong>
                                    <Status value={g.enabled ? 'enabled' : 'disabled'} />
                                </div>
                                <dl className="cc-detail mt-3">
                                    <dt>Webhook</dt>
                                    <dd className="font-mono">/api/webhooks/{g.id}</dd>
                                    <dt>Test allowlist</dt>
                                    <dd>{g.allowed} sender(s)</dd>
                                    <dt>Automatic read</dt>
                                    <dd>{yes(g.auto_read)}</dd>
                                    <dt>Typing indicator</dt>
                                    <dd>{yes(g.auto_typing)}</dd>
                                    <dt>Active presence</dt>
                                    <dd>{yes(g.presence)}</dd>
                                    <dt>Inbound media</dt>
                                    <dd>{yes(g.media)}</dd>
                                </dl>
                            </article>
                        ))}
                        {!gateways.length && <Empty>No gateway configured.</Empty>}
                    </Panel>
                    <GatewayEditor
                        key={p.gateway_revision}
                        connections={p.gateway_settings ?? []}
                        revision={p.gateway_revision}
                        live={p.live}
                        result={p.gateway_save}
                    />
                    <Panel title="Connection setup">
                        <p className="cc-hint">
                            The encrypted gateway configuration supersedes the private JSON file after the first save.
                            Configured does not mean connected; use a separate sandbox account. Messaging remains
                            controlled by CHICHI_GO_LIVE.
                        </p>
                        <Link href="/admin?section=behavior" className="cc-btn secondary">
                            Bot behavior
                        </Link>
                    </Panel>
                </>
            )}
            {section === 'behavior' && (
                <>
                    <PageHead title="Bot behavior" description="Runtime capabilities and activity policies." />
                    <Panel title="Current behavior">
                        <dl className="cc-detail">
                            <dt>Messaging</dt>
                            <dd>{yes(p.live)}</dd>
                            <dt>Conversation memory</dt>
                            <dd>{yes(p.memory_enabled)}</dd>
                            <dt>Business requests</dt>
                            <dd>{yes(p.requests_enabled)}</dd>
                            <dt>Visual retrieval</dt>
                            <dd>{yes(p.vector_enabled)}</dd>
                        </dl>
                        <p className="cc-hint mt-3">
                            These flags currently come from ENV. Read and typing follow actual processing, not simulated
                            activity. Gateway capability switches are configured per connection.
                        </p>
                    </Panel>
                    <Panel title="Conversation provider">
                        <Link className="cc-btn secondary" href={hrefFor('configuration')}>
                            Configure AI
                        </Link>
                    </Panel>
                </>
            )}
            {section === 'monitoring' && (
                <>
                    <PageHead
                        title="System monitoring"
                        description="Recorded delivery states and runtime diagnostics."
                    />
                    <div className="cc-grid">
                        {counts.map((c) => (
                            <Metric
                                key={c.status}
                                label={c.status.replaceAll('_', ' ')}
                                value={fmt(c.total)}
                                note="Recorded messages"
                            />
                        ))}
                    </div>
                    <Panel title="Service diagnostics">
                        <p className="cc-hint">
                            HTTP health and engine version are directly accessible. Worker and scheduler health are not
                            inferred from the HTTP response.
                        </p>
                        <div className="cc-actions">
                            <a className="cc-btn secondary" href="/up">
                                Health endpoint
                            </a>
                            <a className="cc-btn secondary" href="/api/version">
                                Engine version
                            </a>
                        </div>
                    </Panel>
                </>
            )}
            {section === 'usage' && (
                <>
                    <PageHead title="AI usage" description="Provider-reported usage during the last 30 days." />
                    <Panel title="Provider activity">
                        <div className="cc-table">
                            <table>
                                <thead>
                                    <tr>
                                        <th>Provider / model</th>
                                        <th>Calls</th>
                                        <th>Input</th>
                                        <th>Output</th>
                                        <th>Mean ms</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {usage.map((u) => (
                                        <tr key={u.provider + ':' + u.model}>
                                            <td>
                                                {u.provider} / {u.model}
                                            </td>
                                            <td>{u.calls}</td>
                                            <td>{u.inputs ?? '—'}</td>
                                            <td>{u.outputs ?? '—'}</td>
                                            <td>{Math.round(u.latency)}</td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                            {!usage.length && <Empty>No provider usage recorded.</Empty>}
                        </div>
                    </Panel>
                </>
            )}
            {section === 'company' && (
                <>
                    <PageHead title="Business profile" description="Business identity used by the AI assistant." />
                    <Panel title="Current business">
                        <dl className="cc-detail">
                            <dt>Name</dt>
                            <dd>{p.settings.business || 'Not configured'}</dd>
                        </dl>
                        <div className="cc-actions">
                            <Link className="cc-btn" href={hrefFor('configuration')}>
                                Edit business name
                            </Link>
                        </div>
                    </Panel>
                </>
            )}
            {section === 'configuration' && (
                <>
                    <PageHead
                        title="System configuration"
                        description="Provider, model, encrypted runtime settings and dashboard-managed feature flags."
                    />
                    {p.role === 'admin' && (
                        <FeatureFlags
                            flags={p.feature_flags ?? []}
                            revision={p.feature_flags_revision ?? ''}
                            locked={p.feature_flags_locked ?? false}
                            saved={p.features_saved}
                            error={p.features_error}
                        />
                    )}
                    {settingsPanel}
                </>
            )}
            {section === 'security' && (
                <>
                    <PageHead title="Access & security" description="Administrator and operator permissions." />
                    <Panel title="Named operators">
                        <form
                            onSubmit={(e) => {
                                e.preventDefault();
                                operator.post('/admin/operators', { onSuccess: () => operator.reset('password') });
                            }}
                        >
                            <div className="cc-grid">
                                <label className="cc-field">
                                    Username
                                    <input
                                        value={operator.data.username}
                                        onChange={(e) => operator.setData('username', e.target.value)}
                                        required
                                    />
                                </label>
                                <label className="cc-field">
                                    Role
                                    <select
                                        value={operator.data.role}
                                        onChange={(e) => operator.setData('role', e.target.value)}
                                    >
                                        {['viewer', 'support', 'catalog', 'publisher'].map((v) => (
                                            <option key={v}>{v}</option>
                                        ))}
                                    </select>
                                </label>
                                <label className="cc-field">
                                    Password
                                    <input
                                        type="password"
                                        minLength={16}
                                        maxLength={72}
                                        autoComplete="new-password"
                                        value={operator.data.password}
                                        onChange={(e) => operator.setData('password', e.target.value)}
                                        required
                                    />
                                </label>
                            </div>
                            <button className="cc-btn" disabled={operator.processing}>
                                Create / update
                            </button>
                        </form>
                        <div className="cc-table mt-4">
                            <table>
                                <thead>
                                    <tr>
                                        <th>Username</th>
                                        <th>Role</th>
                                        <th>Status</th>
                                        <th />
                                    </tr>
                                </thead>
                                <tbody>
                                    {(p.operators ?? []).map((u) => (
                                        <tr key={u.username}>
                                            <td>{u.username}</td>
                                            <td>{u.role}</td>
                                            <td>
                                                <Status value={u.enabled ? 'enabled' : 'disabled'} />
                                            </td>
                                            <td>
                                                {u.enabled && (
                                                    <button
                                                        className="cc-btn secondary"
                                                        onClick={() => {
                                                            if (window.confirm('Disable this operator?'))
                                                                router.post('/admin/operators', {
                                                                    username: u.username,
                                                                    role: u.role,
                                                                    password: '',
                                                                    action: 'disable',
                                                                });
                                                        }}
                                                    >
                                                        Disable
                                                    </button>
                                                )}
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    </Panel>
                    <Panel title="Roles">
                        <dl className="cc-detail">
                            <dt>Administrator</dt>
                            <dd>Full workspace access</dd>
                            <dt>Support</dt>
                            <dd>Conversations and operator controls</dd>
                            <dt>Viewer</dt>
                            <dd>Read-only conversation and monitoring views</dd>
                            <dt>Catalog</dt>
                            <dd>Catalog and knowledge management</dd>
                            <dt>Publisher</dt>
                            <dd>Social drafts and approval</dd>
                        </dl>
                        <p className="cc-hint mt-3">
                            Root credentials are managed in ENV. Named operators can be created here or with the CLI.
                        </p>
                        <pre className="bg-neutral-100 rounded-xl p-3 overflow-auto text-sm">
                            .\\chichi.exe chichi:operator --username NAME --role support
                        </pre>
                    </Panel>
                </>
            )}
        </Workspace>
    );
}
