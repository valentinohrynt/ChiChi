import { Head, Link, router, useForm } from '@inertiajs/react';
import { Workspace, PageHead, Panel, Empty, Status } from '../components/Workspace';
import { useState } from 'react';
import InternalDatabaseWizard from '../components/InternalDatabaseWizard';
type Mapping = {
    image: string;
    sku: string;
    name: string;
    category: string;
    description: string;
    price: string;
    stock: string;
    currency: string;
    kind: string;
    default_currency: string;
    default_category: string;
};
type PrivatePolicy = {
    gateway: string;
    account: string;
    channel: string;
    identity_column: string;
    identity_format: string;
    reference_column: string;
    status_column: string;
};
type Config = {
    private?: PrivatePolicy;
    image_origin: string;
    driver: string;
    host: string;
    port: number;
    database: string;
    schema: string;
    username: string;
    password: string;
    tls: boolean;
    view: string;
    mapping: Mapping;
    approved: boolean;
    enabled: boolean;
    interval: number;
};
type Entry = {
    id: string;
    revision: string;
    status: string;
    items: number;
    last_sync: string | null;
    last_attempt: string | null;
    config: Config;
    has_password: boolean;
};
type View = { name: string; columns: { name: string; type: string }[] };
type Props = {
    internal_probe: string;
    role: string;
    entries: Entry[];
    internal_driver: string;
    internal_healthy: boolean;
    internal_ms: number;
    views: View[];
    inspect: string;
    inspection: string;
    result: string;
};
const privateBlank: PrivatePolicy = {
    gateway: '',
    account: '',
    channel: 'gowa',
    identity_column: '',
    identity_format: 'digits',
    reference_column: '',
    status_column: '',
};
const mapping: Mapping = {
    image: '',
    sku: '',
    name: '',
    category: '',
    description: '',
    price: '',
    stock: '',
    currency: '',
    kind: '',
    default_currency: 'IDR',
    default_category: 'General',
};
const blank: Config = {
    image_origin: '',
    driver: 'mysql',
    host: '127.0.0.1',
    port: 3306,
    database: '',
    schema: 'public',
    username: '',
    password: '',
    tls: true,
    view: '',
    mapping,
    approved: false,
    enabled: false,
    interval: 0,
};
const drivers = [
    ['mysql', 'MySQL'],
    ['mariadb', 'MariaDB'],
    ['tidb', 'TiDB / MySQL-compatible'],
    ['postgres', 'PostgreSQL'],
    ['sqlite', 'SQLite file'],
    ['rest', 'HTTPS REST API'],
    ['oracle', 'Oracle (TCPS)'],
    ['sqlserver', 'SQL Server'],
];
const port: Record<string, number> = {
    mysql: 3306,
    mariadb: 3306,
    tidb: 4000,
    postgres: 5432,
    sqlite: 0,
    rest: 0,
    oracle: 2484,
    sqlserver: 1433,
};
export default function Databases(p: Props) {
    const entries = p.entries ?? [],
        inspected = entries.find((e) => e.id === p.inspect);
    const form = useForm({
        id: inspected?.id ?? '',
        revision: inspected?.revision ?? '',
        action: 'save',
        config: inspected ? { ...inspected.config, password: '' } : { ...blank },
    });
    const [confirm, setConfirm] = useState(false);
    const c = form.data.config,
        selected = entries.find((e) => e.id === form.data.id && e.revision === form.data.revision);
    const views = selected?.id === p.inspect ? (p.views ?? []) : [];
    const columns = views.find((v) => v.name === c.view)?.columns ?? [];
    const set = <K extends keyof Config>(key: K, value: Config[K]) => form.setData('config', { ...c, [key]: value });
    const map = (key: keyof Mapping, value: string) => set('mapping', { ...c.mapping, [key]: value });
    function select(e?: Entry) {
        setConfirm(false);
        form.setData({
            id: e?.id ?? '',
            revision: e?.revision ?? '',
            action: 'save',
            config: e ? { ...e.config, password: '' } : { ...blank },
        });
    }
    function submit(action: string) {
        if (action === 'save' && selected && !confirm && selected.items > 0) {
            if (
                !window.confirm(
                    'Saving will unpublish this source’s previous catalog until the next successful sync. Continue?',
                )
            )
                return;
            setConfirm(true);
        }
        form.transform((data) => ({ ...data, action }));
        form.post('/admin/databases', { preserveState: action === 'test_candidate' });
    }
    function savedAction(e: Entry, action: string) {
        router.post('/admin/databases', { id: e.id, revision: e.revision, action }, { preserveState: false });
    }
    return (
        <Workspace role={p.role} section="databases">
            <Head title="ChiChi · Database connections" />
            <PageHead
                title="Database connections"
                description="Separate application storage from approved business data sources."
            />
            {p.result && (
                <div role="status" className={'cc-notice ' + (p.result === 'failed' ? 'error' : '')}>
                    {(
                        {
                            saved: 'Connection saved. Previous imported records are unpublished until sync.',
                            tested: 'Connection probe succeeded.',
                            queued: 'Catalog synchronization queued.',
                            images_queued: 'Image batch queued (up to 10 missing photos).',
                            disabled: 'Source disabled and imported records unpublished.',
                            failed: 'Operation failed. Verify credentials, TLS, read-only permissions, mapping and revision.',
                        } as Record<string, string>
                    )[p.result] ?? 'Operation completed.'}
                </div>
            )}
            <Panel
                title="Internal database"
                description="Conversation history, runtime settings, queue, catalog cache and operators."
            >
                <dl className="cc-detail">
                    <dt>Driver</dt>
                    <dd>{p.internal_driver}</dd>
                    <dt>Health</dt>
                    <dd>
                        <Status value={p.internal_healthy ? 'success' : 'failed'} /> · {p.internal_ms} ms
                    </dd>
                </dl>
                <p className="cc-hint mt-4">
                    Configured at startup through DATABASE_URL. The connection test below does not switch or migrate
                    application storage. Back up the current database and application key before any offline migration.
                </p>
                <Link className="cc-btn secondary" href="/admin/databases">
                    Refresh health
                </Link>
            </Panel>
            <InternalDatabaseWizard driver={p.internal_driver} result={p.internal_probe} />
            <Panel
                title="Business data sources"
                description="Only explicitly approved public views are imported; no AI-generated SQL or direct customer-table access."
            >
                <div className="cc-table">
                    <table>
                        <thead>
                            <tr>
                                <th>Source</th>
                                <th>Database</th>
                                <th>Status</th>
                                <th>Last successful sync</th>
                                <th>Actions</th>
                            </tr>
                        </thead>
                        <tbody>
                            {entries.map((e) => (
                                <tr key={e.id}>
                                    <td>
                                        <strong>{e.id}</strong>
                                        <div className="cc-hint">{e.config.view || 'No view mapped'}</div>
                                    </td>
                                    <td>
                                        {e.config.driver} · {e.config.database}
                                    </td>
                                    <td>
                                        <Status value={e.status} />
                                        <div className="cc-hint">
                                            {e.items} imported · {e.config.enabled ? 'enabled' : 'disabled'}
                                            {['failed', 'interrupted'].includes(e.status) && (
                                                <p className="text-red-700">Previous snapshot may be stale.</p>
                                            )}
                                        </div>
                                    </td>
                                    <td>{e.last_sync ? new Date(e.last_sync).toLocaleString() : 'Never'}</td>
                                    <td>
                                        <div className="flex flex-wrap gap-2">
                                            <button className="cc-btn secondary" onClick={() => select(e)}>
                                                Edit
                                            </button>
                                            <Link
                                                className="cc-btn secondary"
                                                href={'/admin/databases?inspect=' + encodeURIComponent(e.id)}
                                            >
                                                Discover views
                                            </Link>
                                            <button className="cc-btn secondary" onClick={() => savedAction(e, 'test')}>
                                                Test
                                            </button>
                                            <button
                                                className="cc-btn"
                                                disabled={
                                                    !!e.config.private ||
                                                    !e.config.enabled ||
                                                    ['queued', 'running'].includes(e.status)
                                                }
                                                onClick={() => savedAction(e, 'sync')}
                                            >
                                                Sync now
                                            </button>
                                            {e.config.mapping.image && (
                                                <button
                                                    className="cc-btn secondary"
                                                    disabled={!e.config.enabled || e.status !== 'synced'}
                                                    onClick={() => savedAction(e, 'images')}
                                                >
                                                    Sync images
                                                </button>
                                            )}
                                            {e.config.enabled && (
                                                <button
                                                    className="cc-btn secondary"
                                                    disabled={['queued', 'running'].includes(e.status)}
                                                    onClick={() => {
                                                        if (
                                                            window.confirm(
                                                                'Disable this source and unpublish its imported records?',
                                                            )
                                                        )
                                                            savedAction(e, 'disable');
                                                    }}
                                                >
                                                    Disable
                                                </button>
                                            )}
                                        </div>
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {!entries.length && <Empty>No business data sources. Add one below.</Empty>}
                </div>
                <button className="cc-btn secondary mt-3" onClick={() => select()}>
                    New source
                </button>
            </Panel>
            <Panel
                title={selected ? 'Edit ' + selected.id : 'Add data source'}
                description="Credentials are encrypted at rest. Use a database account granted SELECT on approved views only. Remote connections require verified TLS."
            >
                <form
                    onSubmit={(e) => {
                        e.preventDefault();
                        submit('save');
                    }}
                >
                    <div className="cc-grid">
                        <label className="cc-field">
                            Source ID
                            <input
                                required
                                pattern="[a-z0-9][a-z0-9_\-]{0,63}"
                                readOnly={!!selected}
                                value={form.data.id}
                                onChange={(e) => form.setData('id', e.target.value)}
                            />
                        </label>
                        <label className="cc-field">
                            Driver
                            <select
                                value={c.driver}
                                onChange={(e) => {
                                    const driver = e.target.value;
                                    form.setData('config', {
                                        ...blank,
                                        driver,
                                        host: driver === 'sqlite' || driver === 'rest' ? '' : '127.0.0.1',
                                        port: port[driver],
                                        username: '',
                                        password: '',
                                        database: '',
                                    });
                                }}
                            >
                                {drivers.map(([v, label]) => (
                                    <option key={v} value={v}>
                                        {label}
                                    </option>
                                ))}
                            </select>
                        </label>
                        {c.driver !== 'sqlite' && c.driver !== 'rest' && (
                            <>
                                <label className="cc-field">
                                    Host
                                    <input required value={c.host} onChange={(e) => set('host', e.target.value)} />
                                </label>
                                <label className="cc-field">
                                    Port
                                    <input
                                        type="number"
                                        min={1}
                                        max={65535}
                                        required
                                        value={c.port}
                                        onChange={(e) => set('port', Number(e.target.value))}
                                    />
                                </label>
                                <label className="cc-field">
                                    Username
                                    <input
                                        required
                                        value={c.username}
                                        onChange={(e) => set('username', e.target.value)}
                                    />
                                </label>
                                <label className="cc-field">
                                    Password
                                    <input
                                        type="password"
                                        autoComplete="new-password"
                                        value={c.password}
                                        onChange={(e) => set('password', e.target.value)}
                                        placeholder={
                                            selected?.has_password
                                                ? 'Blank retains credentials only for same connection'
                                                : 'Read-only password'
                                        }
                                    />
                                </label>
                                <label className="flex gap-2 items-center">
                                    <input
                                        type="checkbox"
                                        checked={c.tls}
                                        disabled={['oracle', 'sqlserver', 'tidb'].includes(c.driver)}
                                        onChange={(e) => set('tls', e.target.checked)}
                                    />{' '}
                                    Verify TLS certificate
                                </label>
                            </>
                        )}
                        {c.driver === 'rest' && (
                            <>
                                <label className="cc-field">
                                    HTTPS snapshot endpoint
                                    <input
                                        required
                                        type="url"
                                        value={c.host}
                                        onChange={(e) => set('host', e.target.value)}
                                    />
                                </label>
                                <label className="cc-field">
                                    Bearer token (optional)
                                    <input
                                        type="password"
                                        autoComplete="new-password"
                                        value={c.password}
                                        onChange={(e) => set('password', e.target.value)}
                                    />
                                </label>
                            </>
                        )}
                        {c.driver !== 'rest' && (
                            <label className="cc-field">
                                {c.driver === 'sqlite'
                                    ? 'File in storage/imports'
                                    : c.driver === 'oracle'
                                      ? 'Service name'
                                      : 'Database'}
                                <input
                                    required
                                    value={c.database}
                                    onChange={(e) => set('database', e.target.value)}
                                    placeholder={c.driver === 'sqlite' ? 'catalog.sqlite' : 'catalog'}
                                />
                            </label>
                        )}
                        {['postgres', 'oracle', 'sqlserver'].includes(c.driver) && (
                            <label className="cc-field">
                                Schema
                                <input required value={c.schema} onChange={(e) => set('schema', e.target.value)} />
                            </label>
                        )}
                    </div>
                    {c.driver === 'sqlite' && (
                        <p className="cc-hint">
                            Create storage/imports manually and copy an existing SQLite source there. ChiChi opens it
                            read-only; do not use the internal database.
                        </p>
                    )}
                    <div className="cc-actions">
                        <button
                            type="button"
                            className="cc-btn secondary"
                            disabled={form.processing || (!!selected && !c.password)}
                            onClick={() => submit('test_candidate')}
                        >
                            Test entered connection
                        </button>
                        {selected && (
                            <Link
                                className="cc-btn secondary"
                                href={'/admin/databases?inspect=' + encodeURIComponent(selected.id)}
                            >
                                Discover saved schema
                            </Link>
                        )}
                    </div>
                    {p.inspection === 'failed' && selected?.id === p.inspect && (
                        <div className="cc-notice error mt-4">
                            Schema discovery failed. Check read-only permissions and connectivity.
                        </div>
                    )}
                    {selected && (
                        <section className="mt-5 border-t border-neutral-200 pt-4">
                            <label className="cc-field mb-3">
                                Data access scope
                                <select
                                    value={c.private ? 'private' : 'public'}
                                    onChange={(e) =>
                                        form.setData('config', {
                                            ...c,
                                            private: e.target.value === 'private' ? { ...privateBlank } : undefined,
                                            approved: false,
                                            enabled: false,
                                            interval: 0,
                                            image_origin: '',
                                            mapping: { ...mapping },
                                        })
                                    }
                                >
                                    <option value="public">Public catalog</option>
                                    <option value="private" disabled={c.driver === 'rest'}>
                                        Customer status (private)
                                    </option>
                                </select>
                            </label>
                            <h2>{c.private ? 'Private customer status policy' : 'Catalog mapping'}</h2>
                            <p className="cc-hint">
                                Discover saved views before selecting columns. Mapping is validated against the live
                                schema again on save and synchronization.
                            </p>
                            <label className="cc-field">
                                Approved view
                                {views.length ? (
                                    <select
                                        value={c.view}
                                        onChange={(e) => {
                                            form.setData('config', {
                                                ...c,
                                                view: e.target.value,
                                                mapping: { ...mapping },
                                                approved: false,
                                                enabled: false,
                                            });
                                        }}
                                    >
                                        <option value="">Select view</option>
                                        {views.map((v) => (
                                            <option key={v.name}>{v.name}</option>
                                        ))}
                                    </select>
                                ) : (
                                    <input
                                        value={c.view}
                                        onChange={(e) => set('view', e.target.value)}
                                        placeholder="Discover schema or enter exact view name"
                                    />
                                )}
                            </label>
                            {c.private ? (
                                <>
                                    {' '}
                                    <div className="cc-grid mt-3">
                                        {c.private &&
                                            (
                                                [
                                                    'gateway',
                                                    'account',
                                                    'identity_column',
                                                    'reference_column',
                                                    'status_column',
                                                ] as const
                                            ).map((k) => (
                                                <label className="cc-field" key={k}>
                                                    {k.replaceAll('_', ' ')}
                                                    {k.endsWith('_column') && columns.length ? (
                                                        <select
                                                            value={c.private?.[k]}
                                                            onChange={(e) =>
                                                                set('private', { ...c.private!, [k]: e.target.value })
                                                            }
                                                        >
                                                            <option value="">Select column</option>
                                                            {columns.map((col) => (
                                                                <option key={col.name}>{col.name}</option>
                                                            ))}
                                                        </select>
                                                    ) : (
                                                        <input
                                                            value={c.private?.[k] ?? ''}
                                                            onChange={(e) =>
                                                                set('private', { ...c.private!, [k]: e.target.value })
                                                            }
                                                        />
                                                    )}
                                                </label>
                                            ))}
                                        <label className="cc-field">
                                            Channel
                                            <select
                                                value={c.private?.channel}
                                                onChange={(e) =>
                                                    set('private', {
                                                        ...c.private!,
                                                        channel: e.target.value,
                                                        identity_format: 'digits',
                                                    })
                                                }
                                            >
                                                <option value="gowa">GOWA</option>
                                                <option value="gramrift">GramRift</option>
                                            </select>
                                        </label>
                                        <label className="cc-field">
                                            Identity format
                                            <select
                                                value={c.private?.identity_format}
                                                onChange={(e) =>
                                                    set('private', { ...c.private!, identity_format: e.target.value })
                                                }
                                            >
                                                <option value="digits">Exact numeric sender ID</option>
                                                {c.private?.channel === 'gowa' && (
                                                    <option value="jid">Exact phone JID</option>
                                                )}
                                            </select>
                                        </label>
                                    </div>
                                    <p className="cc-hint">
                                        Only the exact verified sender, gateway and account can retrieve the reference
                                        and status. The view is not synchronized into the public catalog. No arbitrary
                                        SQL or private fields are sent to the model.
                                    </p>{' '}
                                </>
                            ) : (
                                <>
                                    {' '}
                                    <div className="cc-grid mt-3">
                                        {(
                                            [
                                                'sku',
                                                'name',
                                                'category',
                                                'description',
                                                'price',
                                                'stock',
                                                'currency',
                                                'kind',
                                                'image',
                                            ] as const
                                        ).map((k) => (
                                            <label className="cc-field" key={k}>
                                                {k}
                                                {k === 'sku' || k === 'name' ? ' (required)' : ' (optional)'}
                                                {columns.length ? (
                                                    <select
                                                        value={c.mapping[k]}
                                                        onChange={(e) => map(k, e.target.value)}
                                                    >
                                                        <option value="">Not mapped</option>
                                                        {columns.map((col) => (
                                                            <option value={col.name} key={col.name}>
                                                                {col.name} · {col.type}
                                                            </option>
                                                        ))}
                                                    </select>
                                                ) : (
                                                    <input
                                                        value={c.mapping[k]}
                                                        onChange={(e) => map(k, e.target.value)}
                                                    />
                                                )}
                                            </label>
                                        ))}
                                        <label className="cc-field">
                                            Approved HTTPS image origin (optional)
                                            <input
                                                value={c.image_origin ?? ''}
                                                onChange={(e) => set('image_origin', e.target.value)}
                                                placeholder="https://images.example.com"
                                            />
                                            <span className="cc-hint">
                                                Blank: map a filename in storage/imports/images/SOURCE_ID. HTTPS: exact
                                                public origin, no redirects.
                                            </span>
                                        </label>
                                        <label className="cc-field">
                                            Fallback currency
                                            <input
                                                maxLength={3}
                                                value={c.mapping.default_currency}
                                                onChange={(e) => map('default_currency', e.target.value.toUpperCase())}
                                            />
                                        </label>
                                        <label className="cc-field">
                                            Fallback category
                                            <input
                                                value={c.mapping.default_category}
                                                onChange={(e) => map('default_category', e.target.value)}
                                            />
                                        </label>
                                        <label className="cc-field">
                                            Sync interval (minutes)
                                            <input
                                                type="number"
                                                min={0}
                                                max={1440}
                                                value={c.interval}
                                                onChange={(e) => set('interval', Number(e.target.value))}
                                            />
                                            <span className="cc-hint">0 = manual only; scheduled 5–1440.</span>
                                        </label>
                                    </div>
                                </>
                            )}
                            <label className="flex gap-2 items-start my-3">
                                <input
                                    type="checkbox"
                                    checked={c.approved}
                                    onChange={(e) =>
                                        form.setData('config', {
                                            ...c,
                                            approved: e.target.checked,
                                            enabled: e.target.checked ? c.enabled : false,
                                        })
                                    }
                                />
                                <span>
                                    {c.private
                                        ? 'I approve disclosure of only the mapped reference and status to the verified owner of that record.'
                                        : 'I confirm all mapped values are public catalog information, with no customer or confidential data.'}
                                </span>
                            </label>
                            <label className="flex gap-2 items-center">
                                <input
                                    type="checkbox"
                                    checked={c.enabled}
                                    disabled={!c.approved}
                                    onChange={(e) => set('enabled', e.target.checked)}
                                />{' '}
                                {c.private ? 'Enable private status lookup' : 'Enable catalog synchronization'}
                            </label>
                        </section>
                    )}
                    <div className="cc-actions">
                        <button className="cc-btn" disabled={form.processing}>
                            {form.processing ? 'Working…' : 'Test & save connection'}
                        </button>
                    </div>
                </form>
            </Panel>
            <Panel title="Connector availability">
                <p>
                    MySQL, MariaDB, TiDB-compatible, PostgreSQL and SQLite are implemented. External server
                    compatibility still needs validation against the actual server. HTTPS REST snapshots are also
                    supported. Oracle TCPS and SQL Server connectors are implemented but not yet tested on actual
                    servers. Private status lookups are scoped to exact verified sender identity. Offline SQLite
                    relocation is available; cross-engine internal migration remains manual.
                </p>
            </Panel>
        </Workspace>
    );
}
