import { useForm } from '@inertiajs/react';
import { Panel } from './Workspace';
type Connection = {
    type: string;
    enabled: boolean;
    url: string;
    account: string;
    device: string;
    profile: string;
    auth: string;
    username: string;
    password: string;
    token: string;
    secret: string;
    allowed: string[];
    blocked: string[];
    allow_all: boolean;
    auto_read: boolean;
    auto_typing: boolean;
    active_presence: boolean;
    inbound_media: boolean;
    inbound_audio: boolean;
    inbound_video: boolean;
    outbound_audio: boolean;
    operator_actions: boolean;
    operator_media: boolean;
    operator_preview: boolean;
    observe_changes: boolean;
    observe_receipts: boolean;
    allow_experimental_media: boolean;
};
type View = Omit<Connection, 'password' | 'token' | 'secret'> & { id: string; has_secret: boolean; has_password?: boolean; has_token?: boolean };
const blank: Connection = {
    type: 'gowa',
    enabled: false,
    url: 'http://127.0.0.1:3000',
    account: '',
    device: '',
    profile: 'default',
    auth: 'basic',
    username: '',
    password: '',
    token: '',
    secret: '',
    allowed: [],
    blocked: [],
    allow_all: false,
    auto_read: false,
    auto_typing: false,
    active_presence: false,
    inbound_media: false,
    inbound_audio: false,
    inbound_video: false,
    outbound_audio: false,
    operator_actions: false,
    operator_media: false,
    operator_preview: false,
    observe_changes: false,
    observe_receipts: false,
    allow_experimental_media: false,
};
const flags = [
    'enabled',
    'inbound_media',
    'inbound_audio',
    'inbound_video',
    'outbound_audio',
    'operator_media',
    'operator_preview',
    'observe_changes',
    'observe_receipts',
    'operator_actions',
    'auto_read',
    'auto_typing',
    'active_presence',
    'allow_experimental_media',
] as const;
export default function GatewayEditor({
    connections,
    revision,
    live,
    result,
    returnTo,
}: {
    connections: View[];
    revision: string;
    live: boolean;
    result: string;
    returnTo?: string;
}) {
    const form = useForm({ id: '', revision, connection: blank, return: returnTo ?? '' });
    const c = form.data.connection;
    const update = <K extends keyof Connection>(key: K, value: Connection[K]) =>
        form.setData('connection', { ...c, [key]: value });
    function edit(id: string) {
        const existing = connections.find((x) => x.id === id);
        if (existing) {
            const { id: _, has_secret: __, ...metadata } = existing;
            form.setData({ id, revision, connection: { ...blank, ...metadata }, return: returnTo ?? '' });
        } else form.setData({ id: '', revision, connection: { ...blank }, return: returnTo ?? '' });
    }
    function changeType(type: string) {
        form.setData('connection', {
            ...blank,
            type,
            enabled: c.enabled,
            allowed: c.allowed,
            blocked: c.blocked,
            inbound_media: c.inbound_media,
            inbound_audio: c.inbound_audio,
            url:
                type === 'gowa'
                    ? 'http://127.0.0.1:3000'
                    : type === 'telegram'
                      ? ''
                      : type === 'email'
                        ? 'https://api.example.com'
                        : 'http://127.0.0.1:18743',
            auth: type === 'gowa' ? 'basic' : type === 'telegram' || type === 'email' ? 'bearer' : 'bearer',
        });
    }
    const flagsFor = () =>
        flags.filter((k) =>
            c.type === 'email'
                ? ['enabled'].includes(k)
                : c.type === 'telegram'
                  ? ['enabled', 'inbound_media', 'inbound_audio', 'outbound_audio'].includes(k)
                  : c.type === 'gowa'
                    ? k !== 'allow_experimental_media'
                    : [
                          'enabled',
                          'inbound_media',
                          'inbound_audio',
                          'inbound_video',
                          'outbound_audio',
                          'operator_media',
                          'operator_preview',
                          'observe_changes',
                          'observe_receipts',
                          'allow_experimental_media',
                      ].includes(k),
        );
    return (
        <Panel
            title="Configure connection"
            description="Settings are encrypted in the local database. Existing secrets are never shown. Disable live messaging before changing a route."
        >
            {result === 'ok' && (
                <div role="status" className="cc-notice">
                    Gateway saved. All processes use the stored configuration on subsequent requests.
                </div>
            )}
            {result === 'failed' && (
                <div role="alert" className="cc-notice error">
                    Gateway not saved. Check credentials, account ID, sender policy, revision and live mode.
                </div>
            )}
            {live || !revision ? (
                <div className="cc-notice">
                    Gateway editing is unavailable while live processing is enabled or configuration is invalid. Stop
                    processing and correct the ENV/file first.
                </div>
            ) : (
                <form
                    onSubmit={(e) => {
                        e.preventDefault();
                        form.post('/admin/gateways', {
                            onSuccess: () => {
                                form.setData('connection', { ...c, password: '', token: '', secret: '' });
                            },
                        });
                    }}
                >
                    <label className="cc-field mb-4">
                        Existing connection
                        <select
                            value={connections.some((x) => x.id === form.data.id) ? form.data.id : ''}
                            onChange={(e) => edit(e.target.value)}
                        >
                            <option value="">New connection</option>
                            {connections.map((x) => (
                                <option key={x.id}>{x.id}</option>
                            ))}
                        </select>
                    </label>
                    <div className="cc-grid">
                        <label className="cc-field">
                            Connection ID
                            <input
                                value={form.data.id}
                                onChange={(e) => form.setData('id', e.target.value)}
                                pattern="[a-z0-9][a-z0-9_\-]{0,63}"
                                required
                            />
                        </label>
                        <label className="cc-field">
                            Gateway type
                            <select value={c.type} onChange={(e) => changeType(e.target.value)}>
                                <option value="gowa">GOWA - WhatsApp</option>
                                <option value="gramrift">GramRift - Instagram</option>
                                <option value="telegram">Telegram Bot API</option>
                                <option value="email">Email provider API / webhook</option>
                            </select>
                        </label>
                        {c.type !== 'telegram' && (
                            <label className="cc-field">
                                Gateway URL
                                <input required value={c.url} onChange={(e) => update('url', e.target.value)} />
                            </label>
                        )}
                        <label className="cc-field">
                            {c.type === 'telegram'
                                ? 'Bot account label (username or numeric bot ID)'
                                : c.type === 'email'
                                  ? 'From mailbox (support@example.com)'
                                  : 'Account'}
                            <input required value={c.account} onChange={(e) => update('account', e.target.value)} />
                        </label>
                        {c.type === 'gowa' && (
                            <label className="cc-field">
                                Device ID
                                <input value={c.device} onChange={(e) => update('device', e.target.value)} />
                            </label>
                        )}
                        {c.type === 'gramrift' && (
                            <label className="cc-field">
                                Profile
                                <input value={c.profile} onChange={(e) => update('profile', e.target.value)} />
                            </label>
                        )}
                        {c.type !== 'telegram' && (
                            <label className="cc-field">
                                Authentication
                                <select value={c.auth} onChange={(e) => update('auth', e.target.value)}>
                                    {(c.type === 'gramrift' || c.type === 'email'
                                        ? ['bearer', 'none']
                                        : ['basic', 'bearer', 'none']
                                    ).map((a) => (
                                        <option key={a}>{a}</option>
                                    ))}
                                </select>
                            </label>
                        )}
                        {c.auth === 'basic' && (
                            <>
                                <label className="cc-field">
                                    Username
                                    <input
                                        value={c.username}
                                        onChange={(e) => update('username', e.target.value)}
                                        required
                                    />
                                </label>
                                <label className="cc-field">
                                    Password
                                    <input
                                        type="password"
                                        autoComplete="new-password"
                                        value={c.password}
                                        onChange={(e) => update('password', e.target.value)}
                                        placeholder="Blank retains stored value"
                                    />
                                </label>
                            </>
                        )}
                        {(c.auth === 'bearer' || c.type === 'telegram') && (
                            <label className="cc-field">
                                {c.type === 'telegram'
                                    ? 'Telegram bot token'
                                    : c.type === 'email'
                                      ? 'Email provider API token'
                                      : 'Scoped API token'}
                                <input
                                    type="password"
                                    autoComplete="new-password"
                                    value={c.token}
                                    onChange={(e) => update('token', e.target.value)}
                                    placeholder="Blank retains stored value"
                                    required={(c.type === 'telegram' || c.type === 'email') && !form.data.id}
                                />
                            </label>
                        )}
                        <label className="cc-field">
                            {c.type === 'telegram' ? 'Telegram webhook secret token' : 'Webhook signing secret'}
                            <input
                                type="password"
                                autoComplete="new-password"
                                value={c.secret}
                                onChange={(e) => update('secret', e.target.value)}
                                placeholder="32+ characters; blank retains stored value"
                                required={!form.data.id}
                            />
                        </label>
                    </div>
                    <div className="cc-grid">
                        <label className="cc-field">
                            Allowed test senders
                            <textarea
                                value={(c.allowed ?? []).join('\n')}
                                onChange={(e) => update('allowed', e.target.value.split('\n'))}
                                placeholder={
                                    c.allow_all && (c.type === 'gowa' || c.type === 'gramrift')
                                        ? 'Optional while allow all is on'
                                        : c.type === 'telegram'
                                          ? 'One numeric Telegram user ID per line'
                                          : c.type === 'email'
                                            ? 'One customer email address per line'
                                            : 'One sender ID per line'
                                }
                            />
                        </label>
                        <label className="cc-field">
                            Blocked senders
                            <textarea
                                value={(c.blocked ?? []).join('\n')}
                                onChange={(e) => update('blocked', e.target.value.split('\n'))}
                            />
                        </label>
                    </div>
                    {(c.type === 'gowa' || c.type === 'gramrift') && (
                        <label className="cc-check">
                            <input
                                type="checkbox"
                                checked={!c.allow_all}
                                onChange={(e) => update('allow_all', !e.target.checked)}
                            />
                            <span>Require sender allowlist (turn off to reply to every direct customer)</span>
                        </label>
                    )}
                    <div className="cc-grid">
                        {flagsFor().map((k) => (
                            <label key={k} className="flex gap-2 items-center text-sm">
                                <input type="checkbox" checked={c[k]} onChange={(e) => update(k, e.target.checked)} />
                                {k.replaceAll('_', ' ')}
                            </label>
                        ))}
                    </div>
                    {c.type === 'telegram' && (
                        <p className="cc-hint">
                            Configure the Telegram webhook URL as{' '}
                            {form.data.id ? '/api/webhooks/' + form.data.id : '/api/webhooks/&lt;connection-id&gt;'}{' '}
                            with the same secret token. Only allowlisted numeric user IDs are processed; groups, bots
                            and unsupported media are ignored.
                        </p>
                    )}
                    {c.type === 'email' && (
                        <p className="cc-hint">
                            Send normalized signed email webhooks to /api/webhooks/
                            {form.data.id || '&lt;connection-id&gt;'} with X-Hub-Signature-256 HMAC using the webhook
                            secret. Outbound replies POST to the provider URL and accept a JSON id. Text-only:
                            attachments are rejected by this contract.
                        </p>
                    )}
                    <p className="cc-hint">
                        Use the same signing secret in the gateway webhook configuration. Read/typing reflect real
                        processing; GramRift requires its own supported auto-read settings.
                    </p>
                    <div className="cc-actions">
                        <button className="cc-btn" disabled={form.processing}>
                            Save encrypted configuration
                        </button>
                    </div>
                </form>
            )}
        </Panel>
    );
}
