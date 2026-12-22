import { Head } from '@inertiajs/react';
import { useState } from 'react';
import { Workspace, PageHead, Panel, Empty, Status } from '../components/Workspace';

type WebsiteSource = {
    id: string;
    knowledge_base: string;
    seed_url: string;
    allowed_hosts: string[];
    allowed_path_prefixes?: string[];
    max_pages: number;
    max_depth: number;
    max_bytes_per_page: number;
    timeout_ms: number;
    interval_minutes: number;
    status: string;
    revision: string;
    last_crawl_at?: string;
    last_error?: string;
};
type Props = {
    role: string;
    advanced_rag_enabled?: boolean;
    website_knowledge_enabled?: boolean;
    visual_hash_search_enabled?: boolean;
    local_vector_enabled?: boolean;
    visual_reranking_enabled?: boolean;
    unified_provider_enabled?: boolean;
    vector_enabled?: boolean;
    voyage_configured?: boolean;
    qdrant_configured?: boolean;
    embedding_provider_id?: string;
    embedding_model?: string;
    embedding_dimensions?: string;
    embedding_revision?: string;
    rag_mode?: string;
    rag_rerank?: boolean;
    rag_rewrite?: boolean;
    visual_mode?: string;
    website_sources?: WebsiteSource[];
};

const csrfHeaders = () => {
    const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
    return {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
        'X-XSRF-TOKEN': decodeURIComponent(cookie?.slice(11) ?? ''),
    };
};
const blankSource = {
    id: '',
    revision: '',
    knowledge_base: 'default',
    seed_url: '',
    allowed_hosts: '',
    allowed_path_prefixes: '',
    max_pages: '20',
    max_depth: '2',
    timeout_ms: '8000',
    interval_minutes: '0',
    max_bytes_per_page: '2097152',
};

export default function Retrieval(p: Props) {
    const rag = !!p.advanced_rag_enabled,
        website = rag && !!p.website_knowledge_enabled;
    const sources = p.website_sources ?? [];
    const [busy, setBusy] = useState(false),
        [error, setError] = useState(''),
        [notice, setNotice] = useState('');
    const [backfillLimit, setBackfillLimit] = useState('8'),
        [visualLimit, setVisualLimit] = useState('20');
    const [source, setSource] = useState(blankSource),
        [editing, setEditing] = useState(false);

    async function post(body: Record<string, unknown>) {
        setBusy(true);
        setError('');
        setNotice('');
        try {
            const res = await fetch('/admin/retrieval', {
                method: 'POST',
                credentials: 'same-origin',
                headers: csrfHeaders(),
                body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data.error ?? 'Retrieval action failed');
            return data;
        } catch (e) {
            setError(e instanceof Error ? e.message : 'Retrieval action failed');
            return null;
        } finally {
            setBusy(false);
        }
    }
    async function backfill() {
        const data = await post({ action: 'backfill', limit: Number(backfillLimit) || 8 });
        if (data) {
            setNotice(
                `Backfill pass complete: ${data.backfilled} legacy document(s) mirrored (limit ${data.limit}). Legacy documents remain intact.`,
            );
        }
    }
    async function saveSource() {
        const data = await post({
            action: 'website_save',
            id: source.id,
            revision: source.revision,
            knowledge_base: source.knowledge_base,
            seed_url: source.seed_url,
            allowed_hosts: source.allowed_hosts,
            allowed_path_prefixes: source.allowed_path_prefixes,
            max_pages: Number(source.max_pages),
            max_depth: Number(source.max_depth),
            timeout_ms: Number(source.timeout_ms),
            interval_minutes: Number(source.interval_minutes),
            max_bytes_per_page: Number(source.max_bytes_per_page),
        });
        if (data) {
            setNotice(`Website source ${data.source?.id ?? ''} saved. Use Sync to crawl and index allowed pages.`);
            window.location.reload();
        }
    }
    function editSource(item: WebsiteSource) {
        setEditing(true);
        setError('');
        setNotice('');
        setSource({
            id: item.id,
            revision: item.revision,
            knowledge_base: item.knowledge_base,
            seed_url: item.seed_url,
            allowed_hosts: (item.allowed_hosts ?? []).join('\n'),
            allowed_path_prefixes: (item.allowed_path_prefixes ?? []).join('\n'),
            max_pages: String(item.max_pages),
            max_depth: String(item.max_depth),
            timeout_ms: String(item.timeout_ms),
            interval_minutes: String(item.interval_minutes),
            max_bytes_per_page: String(item.max_bytes_per_page),
        });
    }
    async function syncSource(item: WebsiteSource) {
        if (
            !window.confirm(
                `Crawl approved pages for ${item.id}? Only allowlisted HTTPS hosts are fetched; progress may take up to a minute.`,
            )
        )
            return;
        const data = await post({ action: 'website_sync', id: item.id });
        if (data) {
            const r = data.result ?? {};
            setNotice(
                `Sync ${r.status ?? 'completed'}: ${r.pages ?? 0} page(s), ${r.indexed ?? 0} indexed, ${(r.removed ?? []).length} removed, ${(r.failures ?? []).length} failure(s).`,
            );
            window.location.reload();
        }
    }
    async function deleteSource(item: WebsiteSource) {
        const confirmation = window.prompt(
            `Type DELETE to remove website source ${item.id} and delete its indexed pages.`,
        );
        if (confirmation !== 'DELETE') return;
        const data = await post({ action: 'website_delete', id: item.id, revision: item.revision, confirmation });
        if (data) {
            setNotice(`Website source ${item.id} deleted.`);
            window.location.reload();
        }
    }
    async function indexVisual() {
        const data = await post({ action: 'visual_index', limit: Number(visualLimit) || 20 });
        if (data) {
            setNotice(`Visual indexing pass complete: ${data.indexed} offering(s) embedded (limit ${data.limit}).`);
        }
    }
    return (
        <Workspace role={p.role} section="retrieval">
            <Head title="ChiChi · Retrieval & sources" />
            <PageHead
                title="Retrieval & sources"
                description="Rollout configuration for advanced RAG, allowlisted website knowledge and the visual product-search pipeline. Legacy retrieval remains available."
            />
            {error && (
                <p role="alert" className="cc-notice error">
                    {error}
                </p>
            )}
            {notice && (
                <p role="status" className="cc-notice">
                    {notice}
                </p>
            )}
            <Panel
                title="Advanced RAG rollout"
                description="Shadow mode keeps legacy results and compares retrieval. Primary mode uses the advanced index with legacy fallback only after sandbox acceptance."
            >
                <dl className="cc-detail">
                    <dt>Status</dt>
                    <dd>
                        <Status value={rag ? 'enabled' : 'disabled'} />
                    </dd>
                    <dt>Rollout mode</dt>
                    <dd>{rag ? (p.rag_mode ?? 'shadow') : 'legacy only'}</dd>
                    <dt>Embedding provider</dt>
                    <dd>
                        {p.embedding_provider_id || (p.voyage_configured ? 'Voyage (legacy config)' : 'not configured')}
                    </dd>
                    <dt>Embedding model</dt>
                    <dd>{p.embedding_model || 'provider default'}</dd>
                    <dt>Dimensions / revision</dt>
                    <dd>
                        {p.embedding_dimensions || '—'} / {p.embedding_revision || '—'}
                    </dd>
                    <dt>Conditional reranking</dt>
                    <dd>{p.rag_rerank ? 'enabled' : 'disabled'}</dd>
                    <dt>Query rewriting</dt>
                    <dd>{p.rag_rewrite ? 'enabled' : 'disabled'}</dd>
                </dl>
                {!rag ? (
                    <Empty>
                        Set <code>CHICHI_ADVANCED_RAG_ENABLED=true</code> and{' '}
                        <code>CHICHI_UNIFIED_PROVIDER_ENABLED=true</code> for pluggable embeddings, then choose shadow
                        or primary rollout.
                    </Empty>
                ) : (
                    <div className="cc-actions">
                        <label className="cc-field">
                            Backfill limit
                            <input
                                type="number"
                                min={1}
                                max={100}
                                value={backfillLimit}
                                onChange={(e) => setBackfillLimit(e.target.value)}
                            />
                        </label>
                        <button className="cc-btn" disabled={busy} onClick={() => void backfill()}>
                            Backfill legacy documents
                        </button>
                    </div>
                )}
            </Panel>
            <Panel
                title="Website knowledge sources"
                description="Bounded, SSRF-protected HTTPS crawler. Sources require an explicit host allowlist; changed pages replace prior chunks and removed pages are de-indexed."
            >
                {!website ? (
                    <Empty>
                        Set <code>CHICHI_ADVANCED_RAG_ENABLED=true</code> and{' '}
                        <code>CHICHI_WEBSITE_KNOWLEDGE_ENABLED=true</code> to manage website sources. Scheduled
                        synchronization also requires the feature flags.
                    </Empty>
                ) : (
                    <>
                        {sources.length === 0 ? (
                            <Empty>No website sources configured.</Empty>
                        ) : (
                            <div className="cc-table">
                                <table>
                                    <thead>
                                        <tr>
                                            <th>Source</th>
                                            <th>Seed URL</th>
                                            <th>Allowlist</th>
                                            <th>Limits</th>
                                            <th>Status</th>
                                            <th />
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {sources.map((item) => (
                                            <tr key={item.id}>
                                                <td>
                                                    <strong>{item.id}</strong>
                                                    <p className="cc-hint text-xs">{item.knowledge_base}</p>
                                                </td>
                                                <td className="font-mono text-xs break-all">{item.seed_url}</td>
                                                <td className="text-xs">{(item.allowed_hosts ?? []).join(', ')}</td>
                                                <td className="text-xs">
                                                    {item.max_pages} pages · depth {item.max_depth} ·{' '}
                                                    {Math.round((item.max_bytes_per_page ?? 0) / 1024)} KiB
                                                </td>
                                                <td>
                                                    <Status value={item.status} />
                                                    {item.last_crawl_at && (
                                                        <p className="cc-hint text-xs">
                                                            {new Date(item.last_crawl_at).toLocaleString()}
                                                        </p>
                                                    )}
                                                    {item.last_error && (
                                                        <p className="cc-hint text-xs text-red-700">
                                                            {item.last_error}
                                                        </p>
                                                    )}
                                                </td>
                                                <td>
                                                    <button
                                                        className="cc-btn secondary"
                                                        disabled={busy}
                                                        onClick={() => editSource(item)}
                                                    >
                                                        Edit
                                                    </button>
                                                    <button
                                                        className="cc-btn secondary"
                                                        disabled={busy}
                                                        onClick={() => void syncSource(item)}
                                                    >
                                                        Sync
                                                    </button>
                                                    <button
                                                        className="cc-btn secondary"
                                                        disabled={busy}
                                                        onClick={() => void deleteSource(item)}
                                                    >
                                                        Delete
                                                    </button>
                                                </td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </div>
                        )}
                        <form
                            className="mt-4"
                            onSubmit={(e) => {
                                e.preventDefault();
                                void saveSource();
                            }}
                        >
                            <div className="cc-grid">
                                <label className="cc-field">
                                    Source ID
                                    <input
                                        value={source.id}
                                        onChange={(e) => setSource({ ...source, id: e.target.value })}
                                        pattern="[a-z0-9][a-z0-9_\-]{0,63}"
                                        disabled={editing}
                                        required
                                    />
                                </label>
                                <label className="cc-field">
                                    Knowledge base
                                    <input
                                        value={source.knowledge_base}
                                        maxLength={64}
                                        onChange={(e) => setSource({ ...source, knowledge_base: e.target.value })}
                                    />
                                </label>
                                <label className="cc-field">
                                    Seed URL
                                    <input
                                        value={source.seed_url}
                                        onChange={(e) => setSource({ ...source, seed_url: e.target.value })}
                                        placeholder="https://docs.example.com"
                                        required
                                    />
                                </label>
                                <label className="cc-field">
                                    Max pages
                                    <input
                                        type="number"
                                        min={1}
                                        max={200}
                                        value={source.max_pages}
                                        onChange={(e) => setSource({ ...source, max_pages: e.target.value })}
                                    />
                                </label>
                                <label className="cc-field">
                                    Max depth
                                    <input
                                        type="number"
                                        min={0}
                                        max={5}
                                        value={source.max_depth}
                                        onChange={(e) => setSource({ ...source, max_depth: e.target.value })}
                                    />
                                </label>
                                <label className="cc-field">
                                    Timeout (ms)
                                    <input
                                        type="number"
                                        min={500}
                                        max={30000}
                                        value={source.timeout_ms}
                                        onChange={(e) => setSource({ ...source, timeout_ms: e.target.value })}
                                    />
                                </label>
                                <label className="cc-field">
                                    Interval (minutes, 0 = manual)
                                    <input
                                        type="number"
                                        min={0}
                                        max={1440}
                                        value={source.interval_minutes}
                                        onChange={(e) => setSource({ ...source, interval_minutes: e.target.value })}
                                    />
                                </label>
                                <label className="cc-field">
                                    Max bytes per page
                                    <input
                                        type="number"
                                        min={1024}
                                        max={8388608}
                                        value={source.max_bytes_per_page}
                                        onChange={(e) => setSource({ ...source, max_bytes_per_page: e.target.value })}
                                    />
                                </label>
                            </div>
                            <div className="cc-grid">
                                <label className="cc-field">
                                    Allowed hosts (one per line)
                                    <textarea
                                        rows={3}
                                        value={source.allowed_hosts}
                                        onChange={(e) => setSource({ ...source, allowed_hosts: e.target.value })}
                                        placeholder="docs.example.com"
                                        required
                                    />
                                </label>
                                <label className="cc-field">
                                    Allowed path prefixes (optional, one per line)
                                    <textarea
                                        rows={3}
                                        value={source.allowed_path_prefixes}
                                        onChange={(e) =>
                                            setSource({ ...source, allowed_path_prefixes: e.target.value })
                                        }
                                        placeholder="/docs"
                                    />
                                </label>
                            </div>
                            <div className="cc-actions">
                                <button className="cc-btn" disabled={busy}>
                                    {busy ? 'Saving…' : editing ? 'Update source' : 'Add source'}
                                </button>
                                {editing && (
                                    <button
                                        type="button"
                                        className="cc-btn secondary"
                                        onClick={() => {
                                            setEditing(false);
                                            setSource(blankSource);
                                        }}
                                    >
                                        Cancel edit
                                    </button>
                                )}
                            </div>
                        </form>
                    </>
                )}
            </Panel>
            <Panel
                title="Visual product search"
                description="Visual indexing requires Voyage multimodal configuration and an enabled local or Qdrant vector store. SQL product rows remain authoritative for availability, price and publication."
            >
                <dl className="cc-detail">
                    <dt>Pipeline rollout</dt>
                    <dd>{p.visual_hash_search_enabled ? (p.visual_mode ?? 'shadow') : 'legacy only'}</dd>
                    <dt>Exact + perceptual hash</dt>
                    <dd>{p.visual_hash_search_enabled ? 'enabled' : 'disabled'}</dd>
                    <dt>Embedding cache</dt>
                    <dd>{p.visual_hash_search_enabled ? 'enabled' : 'disabled'}</dd>
                    <dt>Vector store</dt>
                    <dd>
                        {p.local_vector_enabled
                            ? 'local encrypted store'
                            : p.qdrant_configured
                              ? 'Qdrant (configured)'
                              : 'not configured'}
                    </dd>
                    <dt>Visual reranking</dt>
                    <dd>{p.visual_reranking_enabled ? 'enabled' : 'disabled'}</dd>
                    <dt>Voyage credentials</dt>
                    <dd>{p.voyage_configured ? 'configured' : 'not configured'}</dd>
                </dl>
                {!p.visual_hash_search_enabled ? (
                    <Empty>
                        Set <code>CHICHI_VISUAL_HASH_SEARCH_ENABLED=true</code> to enable exact/perceptual hash matching
                        and optional visual indexing. Existing Voyage/Qdrant retrieval remains the default.
                    </Empty>
                ) : (
                    <div className="cc-actions">
                        <label className="cc-field">
                            Index limit
                            <input
                                type="number"
                                min={1}
                                max={100}
                                value={visualLimit}
                                onChange={(e) => setVisualLimit(e.target.value)}
                            />
                        </label>
                        <button
                            className="cc-btn"
                            disabled={busy || (!p.local_vector_enabled && !p.vector_enabled) || !p.voyage_configured}
                            onClick={() => void indexVisual()}
                        >
                            Index catalog images
                        </button>
                    </div>
                )}
            </Panel>
        </Workspace>
    );
}
