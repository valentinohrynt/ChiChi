import { router } from '@inertiajs/react';
import { useState, type ComponentProps } from 'react';
import ChannelLogo from './ChannelLogo';
import ErrorNotice from './ErrorNotice';
import GatewayEditor from './GatewayEditor';
import { channelName, channelNameForConnection } from '../lib/labels';
import { PageHead, Panel } from './Workspace';

type Gateway = { id: string; type: string; enabled: boolean; allow_all: boolean; allowed: number };
type Connection = ComponentProps<typeof GatewayEditor>['connections'][number];
type Verification = { gateway_id: string; ok: boolean; checked_at: string; message: string; revision: string };
type TestResult = {
    ok: boolean;
    supported: boolean;
    status: string;
    message: string;
    next_step?: string;
    checked_at?: string;
};

type AutoPairResult = {
    ok: boolean;
    status: string;
    message: string;
    gateway_id?: string;
    type?: string;
    account?: string;
    device?: string;
    profile?: string;
    webhook_url?: string;
};

type AutoPairForm = {
    phone: string;
    instagram_username: string;
    url: string;
    username: string;
    password: string;
    profile: string;
    webhook_url: string;
    allowed: string;
    allow_all: boolean;
};

type Props = {
    gateways: Gateway[];
    connections: Connection[];
    revision: string;
    live: boolean;
    result: string;
    error?: string;
    flags?: { telegram?: boolean; email?: boolean; web_chat?: boolean; web_chat_origins?: boolean };
    verifications?: Record<string, Verification>;
};

type ChannelKey = 'gowa' | 'gramrift' | 'telegram' | 'email' | 'webchat';

type ChannelDef = {
    key: ChannelKey;
    type: string;
    title: string;
    tagline: string;
    description: string;
    customerCan: string[];
    requirements: string[];
    docsUrl?: string;
    docsLabel?: string;
    flagEnabled: boolean;
    flagName?: string;
};

type FormState = {
    id: string;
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
    allowed: string;
    allow_all: boolean;
};

function csrfHeaders(): Record<string, string> {
    const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
    return {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
        'X-XSRF-TOKEN': decodeURIComponent(cookie?.slice(11) ?? ''),
    };
}

function defaultForm(type: ChannelKey, existing?: Connection, existingId?: string): FormState {
    const idBase = type === 'gowa' ? 'whatsapp' : type === 'gramrift' ? 'instagram' : type;
    return {
        id: existingId ?? idBase,
        enabled: existing?.enabled ?? true,
        url:
            existing?.url ||
            (type === 'gowa'
                ? 'http://127.0.0.1:3000'
                : type === 'gramrift'
                  ? 'http://127.0.0.1:18743'
                  : type === 'telegram'
                    ? 'https://api.telegram.org'
                    : type === 'email'
                      ? 'https://api.example.com'
                      : ''),
        account: existing?.account ?? '',
        device: existing?.device ?? '',
        profile: existing?.profile || (type === 'gramrift' ? 'default' : ''),
        auth:
            existing?.auth || (type === 'gowa' ? 'basic' : type === 'gramrift' || type === 'email' ? 'bearer' : 'none'),
        username: existing?.username ?? '',
        password: '',
        token: '',
        secret: '',
        allowed: (existing?.allowed ?? []).join('\n'),
        allow_all: existing?.allow_all ?? false,
    };
}

function connectionPayload(existing: Connection, enabled: boolean) {
    return {
        type: existing.type,
        enabled,
        url: existing.url,
        account: existing.account,
        device: existing.device,
        profile: existing.profile,
        auth: existing.auth,
        username: existing.username,
        password: '',
        token: '',
        secret: '',
        allowed: existing.allowed,
        blocked: existing.blocked,
        allow_all: existing.allow_all ?? false,
        auto_read: existing.auto_read,
        auto_typing: existing.auto_typing,
        active_presence: existing.active_presence,
        inbound_media: existing.inbound_media,
        inbound_audio: existing.inbound_audio,
        inbound_video: existing.inbound_video,
        outbound_audio: existing.outbound_audio,
        operator_actions: existing.operator_actions,
        operator_media: existing.operator_media,
        operator_preview: existing.operator_preview,
        observe_changes: existing.observe_changes,
        observe_receipts: existing.observe_receipts,
        allow_experimental_media: existing.allow_experimental_media,
    };
}

function formatCheckedAt(value?: string) {
    if (!value) return '';
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? '' : date.toLocaleString();
}

export default function SimpleChannels({
    gateways,
    connections,
    revision,
    live,
    result,
    error,
    flags,
    verifications = {},
}: Props) {
    const [selected, setSelected] = useState<ChannelKey | null>(null);
    const [formOpen, setFormOpen] = useState(false);
    const [showHelp, setShowHelp] = useState(false);
    const [form, setForm] = useState<FormState>(() => defaultForm('gowa'));
    const [formError, setFormError] = useState('');
    const [saving, setSaving] = useState(false);
    const [busyId, setBusyId] = useState('');
    const [testingId, setTestingId] = useState('');
    const [testResults, setTestResults] = useState<Record<string, TestResult>>({});
    const [localVerifications, setLocalVerifications] = useState<Record<string, Verification>>(verifications);
    const [autoPairOpen, setAutoPairOpen] = useState(false);
    const [pairing, setPairing] = useState(false);
    const [pairError, setPairError] = useState('');
    const [pairResult, setPairResult] = useState<AutoPairResult | null>(null);
    const [pairForm, setPairForm] = useState<AutoPairForm>({
        phone: '',
        instagram_username: '',
        url: 'http://127.0.0.1:3000',
        username: '',
        password: '',
        profile: 'default',
        webhook_url: '',
        allowed: '',
        allow_all: false,
    });

    const channelDefs: ChannelDef[] = [
        {
            key: 'gowa',
            type: 'gowa',
            title: 'WhatsApp',
            tagline: 'Chat with customers on WhatsApp',
            description: 'Let customers message your business on WhatsApp and get helpful replies from your assistant.',
            customerCan: [
                'Send messages to your business on WhatsApp',
                'Get automatic replies from your assistant',
                'Share photos and PDF files when this is turned on',
            ],
            requirements: [
                'Requires an independently running GOWA messaging service connected to your WhatsApp account.',
                'You need the GOWA service address, account details and a security secret.',
                'Pair your WhatsApp account in the GOWA service before connecting it here.',
            ],
            docsUrl: 'https://github.com/valentinohrynt/ChiChi/blob/main/docs/GOWA.md',
            docsLabel: 'WhatsApp setup guide (technical)',
            flagEnabled: true,
        },
        {
            key: 'gramrift',
            type: 'gramrift',
            title: 'Instagram',
            tagline: 'Answer Instagram direct messages',
            description:
                'Let customers contact your business through Instagram Direct Messages and receive automatic replies.',
            customerCan: [
                'Send your business Instagram direct messages',
                'Get automatic replies from your assistant',
                'Keep each connected Instagram profile separate',
            ],
            requirements: [
                'Requires an independently running GramRift messaging service. This integration uses the GramRift gateway contract rather than the official Instagram API.',
                'You need your Instagram account ID, profile name and a scoped Read + Send service key.',
                'Add the same security secret in ChiChi and GramRift, then test with a sandbox account.',
            ],
            docsUrl: 'https://github.com/valentinohrynt/ChiChi/blob/main/docs/GRAMRIFT.md',
            docsLabel: 'Instagram setup guide (technical)',
            flagEnabled: true,
        },
        {
            key: 'telegram',
            type: 'telegram',
            title: 'Telegram',
            tagline: 'Chat with customers on Telegram',
            description:
                'Let customers message your business through a Telegram bot and receive automatic replies from your assistant.',
            customerCan: [
                'Send private messages to your Telegram bot',
                'Get automatic replies from your assistant',
                'Exchange photos, PDFs and audio when turned on',
            ],
            requirements: [
                'Create a bot with @BotFather in Telegram and copy its bot token.',
                'Use a security secret of at least 32 characters in both ChiChi and Telegram.',
                'Add numeric Telegram user IDs to the approved test customers list.',
                'A technical administrator may need to enable Telegram for this workspace in Advanced Mode.',
            ],
            docsUrl: 'https://core.telegram.org/bots/tutorial',
            docsLabel: 'How to create a Telegram bot',
            flagEnabled: flags?.telegram !== false,
            flagName: 'Telegram',
        },
        {
            key: 'email',
            type: 'email',
            title: 'Email',
            tagline: 'Receive and answer customer emails',
            description: 'Receive customer emails and send replies from your assistant through your email service.',
            customerCan: [
                'Send emails to your business address',
                'Receive replies from your assistant',
                'Keep incoming and outgoing email separate and verifiable',
            ],
            requirements: [
                'Your email service must support signed webhooks and an outbound send API.',
                'You need the email service address, send-from address and an access key (or no sign-in if supported).',
                'Ask your technical administrator to configure the webhook URL /api/webhooks/<connection-id> with your email service.',
                'Attachments are not supported; replies are text only.',
            ],
            docsUrl: 'https://github.com/valentinohrynt/ChiChi/blob/main/docs/OPERATIONS_EVOLUTION.md',
            docsLabel: 'Email setup notes (technical)',
            flagEnabled: flags?.email !== false,
            flagName: 'Email',
        },
        {
            key: 'webchat',
            type: 'webchat',
            title: 'Website Chat',
            tagline: 'Add chat to your website',
            description: 'Let visitors chat with your assistant directly from your website.',
            customerCan: [
                'Chat with your assistant from an approved website',
                'Keep each website visit separate',
                'Continue a conversation after a page refresh',
            ],
            requirements: [
                'Website chat must be enabled by a technical administrator in Advanced Mode → Feature flags.',
                'Your website address must be added to CHICHI_WEB_CHAT_ORIGINS in .env, then ChiChi restarted.',
                'Add the ChiChi chat widget to your website. Only approved website addresses can start a chat.',
                'Optional visitor identity signing uses CHICHI_WEB_CHAT_IDENTITY_SECRET.',
            ],
            docsUrl: 'https://github.com/valentinohrynt/ChiChi/blob/main/docs/OPERATIONS_EVOLUTION.md',
            docsLabel: 'Website chat setup notes (technical)',
            flagEnabled: flags?.web_chat === true,
            flagName: 'Website chat',
        },
    ];

    const selectedDef = channelDefs.find((c) => c.key === selected);
    const existingForType = (type: string) => connections.filter((c) => c.type === type);
    const firstConnectionForType = (type: string) => {
        const list = existingForType(type);
        return list.find((c) => c.enabled) ?? list[0];
    };

    function statusFor(def: ChannelDef) {
        if (def.key === 'webchat') {
            if (!def.flagEnabled)
                return {
                    label: 'Not connected',
                    tone: '',
                    detail: 'Website chat is turned off for this workspace.',
                };
            if (!live)
                return {
                    label: 'Not live',
                    tone: 'wait',
                    detail: 'Website chat is configured, but live customer messaging is off until CHICHI_GO_LIVE=true.',
                };
            if (!flags?.web_chat_origins)
                return {
                    label: 'Verification needed',
                    tone: 'wait',
                    detail: 'Your website address has not been approved yet.',
                };
            return {
                label: 'Connected',
                tone: 'good',
                detail: 'Website chat is switched on for your approved website.',
            };
        }
        const list = existingForType(def.type);
        if (list.length === 0)
            return { label: 'Not connected', tone: '', detail: 'Not connected yet. Choose Connect to set it up.' };
        const enabled = list.filter((c) => c.enabled);
        if (enabled.length === 0)
            return {
                label: 'Paused',
                tone: 'wait',
                detail: 'This connection is saved but paused. Turn it on when you are ready to test.',
            };
        const current = enabled[0];
        const verification = localVerifications[current.id];
        if (!verification || verification.revision !== revision) {
            return {
                label: 'Verification needed',
                tone: 'wait',
                detail: 'Saved, but not tested yet. Test the connection to check it.',
            };
        }
        if (verification.ok) {
            const checked = formatCheckedAt(verification.checked_at);
            return {
                label: 'Connected',
                tone: 'good',
                detail:
                    'Connection verified' +
                    (checked ? ' on ' + checked : '') +
                    '. Connection tests do not confirm end-to-end message delivery.',
            };
        }
        const failed = /auth|rejected|invalid|credential|token|password/i.test(verification.message);
        return {
            label: failed ? 'Connection failed' : 'Needs attention',
            tone: 'bad',
            detail: 'The last connection test did not succeed. Check the connection details and test again.',
        };
    }

    function openChannel(key: ChannelKey) {
        setSelected(key);
        setFormOpen(false);
        setAutoPairOpen(false);
        setPairError('');
        setPairResult(null);
        setShowHelp(false);
        setFormError('');
        setTestResults({});
        if (key !== 'webchat') {
            const existing = firstConnectionForType(key === 'gowa' ? 'gowa' : key === 'gramrift' ? 'gramrift' : key);
            setForm(defaultForm(key, existing, existing?.id));
        }
    }

    function beginForm() {
        if (!selectedDef) return;
        const existing = firstConnectionForType(selectedDef.type);
        setForm(defaultForm(selectedDef.key, existing, existing?.id));
        setFormError('');
        setShowHelp(false);
        setAutoPairOpen(false);
        setFormOpen(true);
    }

    function openAutoPair() {
        if (!selectedDef || (selectedDef.key !== 'gowa' && selectedDef.key !== 'gramrift')) return;
        const existing = firstConnectionForType(selectedDef.type);
        setPairForm({
            phone: '',
            instagram_username: '',
            url: existing?.url || (selectedDef.key === 'gowa' ? 'http://127.0.0.1:3000' : 'http://127.0.0.1:18743'),
            username: selectedDef.key === 'gowa' ? existing?.username || '' : '',
            password: '',
            profile: selectedDef.key === 'gramrift' ? existing?.profile || 'default' : '',
            webhook_url: '',
            allowed: (existing?.allowed ?? []).join('\n'),
            allow_all: existing?.allow_all ?? false,
        });
        setPairError('');
        setPairResult(null);
        setFormOpen(false);
        setShowHelp(false);
        setAutoPairOpen(true);
    }

    function updatePair<K extends keyof AutoPairForm>(key: K, value: AutoPairForm[K]) {
        setPairForm((old) => ({ ...old, [key]: value }));
    }

    async function submitAutoPair() {
        if (!selectedDef) return;
        setPairError('');
        setPairResult(null);
        if (!pairForm.url.trim()) {
            setPairError('Enter the gateway service address.');
            return;
        }
        if (selectedDef.key === 'gowa' && !pairForm.phone.trim()) {
            setPairError('Enter the WhatsApp phone number already signed in to GOWA.');
            return;
        }
        if (selectedDef.key === 'gramrift' && !pairForm.instagram_username.trim()) {
            setPairError('Enter the Instagram username already connected in GramRift.');
            return;
        }
        if (selectedDef.key === 'gowa' && !pairForm.username.trim()) {
            setPairError('Enter the GOWA service username.');
            return;
        }
        if (selectedDef.key === 'gramrift' && (!pairForm.username.trim() || !pairForm.password)) {
            setPairError('Enter the GramRift administrator username and password.');
            return;
        }
        const existing = firstConnectionForType(selectedDef.type);
        const gatewayId = existing?.id || (selectedDef.key === 'gowa' ? 'gowa' : 'ig-shop');
        const allowed = pairForm.allowed
            .split('\n')
            .map((value) => value.trim())
            .filter(Boolean);
        if (!pairForm.allow_all && allowed.length === 0) {
            setPairError('Add at least one allowed test customer, or turn off the sender allowlist.');
            return;
        }
        setPairing(true);
        try {
            const res = await fetch('/admin/channels/auto-pair', {
                method: 'POST',
                credentials: 'same-origin',
                headers: csrfHeaders(),
                body: JSON.stringify({
                    type: selectedDef.type,
                    gateway_id: gatewayId,
                    revision,
                    url: pairForm.url.trim(),
                    username: pairForm.username.trim(),
                    password: pairForm.password,
                    phone: pairForm.phone.trim(),
                    instagram_username: pairForm.instagram_username.trim(),
                    profile: selectedDef.key === 'gramrift' ? pairForm.profile.trim() || 'default' : '',
                    webhook_url: pairForm.webhook_url.trim(),
                    allowed,
                    allow_all: pairForm.allow_all,
                }),
            });
            let value: AutoPairResult;
            try {
                value = (await res.json()) as AutoPairResult;
            } catch {
                value = { ok: false, status: 'failed', message: "We couldn't auto-pair this channel right now." };
            }
            setPairResult(value);
            if (value.ok) {
                setPairForm((old) => ({ ...old, password: '' }));
                router.reload();
            } else if (!value.message) {
                setPairResult({ ...value, message: 'Auto-pair did not succeed.' });
            }
        } catch {
            setPairError("We couldn't auto-pair this channel right now. Check that ChiChi is running and try again.");
        } finally {
            setPairing(false);
        }
    }

    function update<K extends keyof FormState>(key: K, value: FormState[K]) {
        setForm((old) => ({ ...old, [key]: value }));
    }

    function generateSecret() {
        const bytes = new Uint8Array(32);
        crypto.getRandomValues(bytes);
        update('secret', Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join(''));
    }

    function toggleConnection(conn: Connection) {
        if (live || busyId) return;
        setBusyId(conn.id);
        router.post(
            '/admin/gateways',
            {
                id: conn.id,
                revision,
                connection: connectionPayload(conn, !conn.enabled),
                return: '',
            },
            {
                preserveScroll: true,
                onFinish: () => setBusyId(''),
            },
        );
    }

    function submitForm() {
        if (!selectedDef) return;
        setFormError('');
        if (!/^[a-z0-9][a-z0-9_-]{0,63}$/.test(form.id.trim())) {
            setFormError('Connection name can use lowercase letters, numbers, dashes and underscores.');
            return;
        }
        const allowed = form.allowed
            .split('\n')
            .map((x) => x.trim())
            .filter(Boolean);
        const openChannel = selectedDef.key === 'gowa' || selectedDef.key === 'gramrift';
        if (allowed.length === 0 && !(openChannel && form.allow_all)) {
            setFormError('Add at least one allowed test customer, or turn off the sender allowlist.');
            return;
        }
        if (form.secret.trim().length < 32) {
            const existing = connections.find((c) => c.id === form.id);
            if (!existing) {
                setFormError('Create a security secret with at least 32 characters, or use Generate security secret.');
                return;
            }
        }
        if (selectedDef.key !== 'telegram' && !form.url.trim()) {
            setFormError(
                selectedDef.key === 'email'
                    ? 'Enter the email service address.'
                    : selectedDef.key === 'gramrift'
                      ? 'Enter the Instagram service address.'
                      : 'Enter the WhatsApp service address.',
            );
            return;
        }
        if (!form.account.trim()) {
            setFormError(
                selectedDef.key === 'email'
                    ? 'Enter the send-from email address.'
                    : selectedDef.key === 'telegram'
                      ? 'Enter the bot username or label.'
                      : selectedDef.key === 'gramrift'
                        ? 'Enter the Instagram account ID.'
                        : 'Enter the WhatsApp account ID.',
            );
            return;
        }
        if (
            (selectedDef.key === 'gowa' || selectedDef.key === 'gramrift') &&
            form.auth === 'basic' &&
            (!form.username.trim() || !form.password.trim())
        ) {
            const existing = connections.find((c) => c.id === form.id);
            if (!existing || !existing.username) {
                setFormError('Enter the WhatsApp service username and password.');
                return;
            }
        }
        if (selectedDef.key === 'gramrift' && !form.token.trim()) {
            const existing = connections.find((c) => c.id === form.id);
            if (!existing?.has_secret) {
                setFormError('Enter the Instagram service key.');
                return;
            }
        }
        if (selectedDef.key === 'telegram' && !form.token.trim()) {
            const existing = connections.find((c) => c.id === form.id);
            if (!existing?.has_secret) {
                setFormError('Enter the Telegram bot token.');
                return;
            }
        }
        if (selectedDef.key === 'email' && form.auth === 'bearer' && !form.token.trim()) {
            const existing = connections.find((c) => c.id === form.id);
            if (!existing?.has_secret) {
                setFormError('Enter the email service key.');
                return;
            }
        }
        const existing = connections.find((c) => c.id === form.id.trim());
        const connection = {
            type: selectedDef.type,
            enabled: form.enabled,
            url: selectedDef.key === 'telegram' ? 'https://api.telegram.org' : form.url.trim(),
            account: form.account.trim(),
            device: selectedDef.key === 'gowa' ? form.device.trim() : '',
            profile: selectedDef.key === 'gramrift' ? form.profile.trim() || 'default' : '',
            auth: selectedDef.key === 'telegram' ? 'none' : form.auth,
            username: selectedDef.key === 'gowa' && form.auth === 'basic' ? form.username.trim() : '',
            password: selectedDef.key === 'gowa' && form.auth === 'basic' ? form.password : '',
            token: form.token,
            secret: form.secret,
            allowed,
            blocked: existing?.blocked ?? [],
            allow_all: openChannel && form.allow_all,
            auto_read: existing?.auto_read ?? false,
            auto_typing: existing?.auto_typing ?? false,
            active_presence: existing?.active_presence ?? false,
            inbound_media: existing?.inbound_media ?? false,
            inbound_audio: existing?.inbound_audio ?? false,
            inbound_video: existing?.inbound_video ?? false,
            outbound_audio: existing?.outbound_audio ?? false,
            operator_actions: existing?.operator_actions ?? false,
            operator_media: existing?.operator_media ?? false,
            operator_preview: existing?.operator_preview ?? false,
            observe_changes: existing?.observe_changes ?? false,
            observe_receipts: existing?.observe_receipts ?? false,
            allow_experimental_media: existing?.allow_experimental_media ?? false,
        };
        setSaving(true);
        router.post(
            '/admin/gateways',
            { id: form.id.trim(), revision, connection, return: '' },
            {
                preserveScroll: true,
                onFinish: () => setSaving(false),
            },
        );
    }

    async function testChannel(id: string) {
        setTestingId(id);
        setTestResults((old) => ({
            ...old,
            [id]: { ok: false, supported: true, status: 'testing', message: 'Testing connection…' },
        }));
        try {
            const res = await fetch('/admin/channels/test', {
                method: 'POST',
                credentials: 'same-origin',
                headers: csrfHeaders(),
                body: JSON.stringify({ id }),
            });
            const value = (await res.json()) as TestResult;
            setTestResults((old) => ({ ...old, [id]: value }));
            if (res.ok && value.supported) {
                setLocalVerifications((old) => ({
                    ...old,
                    [id]: {
                        gateway_id: id,
                        ok: value.ok,
                        checked_at: value.checked_at ?? new Date().toISOString(),
                        message: value.message,
                        revision,
                    },
                }));
            }
        } catch {
            setTestResults((old) => ({
                ...old,
                [id]: {
                    ok: false,
                    supported: true,
                    status: 'failed',
                    message: "We couldn't test this connection right now. Check that ChiChi is running and try again.",
                    next_step: 'Try the connection test again in a moment.',
                },
            }));
        } finally {
            setTestingId('');
        }
    }

    const formCopy = (() => {
        switch (selectedDef?.key) {
            case 'gowa':
                return {
                    url: 'WhatsApp service address',
                    account: 'WhatsApp account ID',
                    device: 'Device ID (optional)',
                    username: 'WhatsApp service username',
                    password: 'WhatsApp service password',
                    token: '',
                    secret: 'Security secret (32+ characters)',
                    allowedLabel: 'Optional test customers (one per line)',
                    allowedPlaceholder: 'Optional; all direct WhatsApp customers are accepted',
                };
            case 'gramrift':
                return {
                    url: 'Instagram service address',
                    account: 'Instagram account ID',
                    device: '',
                    username: '',
                    password: '',
                    token: 'Instagram service key',
                    secret: 'Security secret (32+ characters)',
                    allowedLabel: 'Optional test customers (one per line)',
                    allowedPlaceholder: 'Optional; all Instagram DM customers are accepted',
                };
            case 'telegram':
                return {
                    url: '',
                    account: 'Bot username or label',
                    device: '',
                    username: '',
                    password: '',
                    token: 'Telegram bot token',
                    secret: 'Security secret (32+ characters)',
                    allowedLabel: 'Allowed test customers (one per line)',
                    allowedPlaceholder: 'One numeric Telegram user ID per line',
                };
            case 'email':
                return {
                    url: 'Email service address',
                    account: 'Send from email address',
                    device: '',
                    username: '',
                    password: '',
                    token: 'Email service key',
                    secret: 'Security secret (32+ characters)',
                    allowedLabel: 'Allowed test customers (one per line)',
                    allowedPlaceholder: 'One customer email address per line',
                };
            default:
                return {
                    url: '',
                    account: '',
                    device: '',
                    username: '',
                    password: '',
                    token: '',
                    secret: '',
                    allowedLabel: 'Allowed test customers (one per line)',
                    allowedPlaceholder: '',
                };
        }
    })();

    const resultLabel = (id: string) => {
        const conn = connections.find((c) => c.id === id);
        return conn ? channelName(conn.type) : channelNameForConnection(id, connections);
    };

    return (
        <>
            <PageHead
                title="Channels"
                description="Choose how customers can talk to your assistant. You can connect and test each channel before live customer messaging is turned on."
            />
            {result === 'ok' && (
                <div role="status" className="cc-notice">
                    Connection saved. Select <strong>Test connection</strong> to check that ChiChi can reach your
                    messaging service. Saving does not turn on live customer messaging.
                </div>
            )}
            {result === 'failed' && <ErrorNotice message={error} title="We couldn't save this connection." />}
            {live && (
                <div className="cc-notice">
                    Live customer messaging is on. Connection changes are limited until a technical administrator turns
                    live messaging off.
                </div>
            )}
            {Object.entries(testResults).map(([id, tr]) => {
                const label = resultLabel(id);
                if (tr.status === 'testing') {
                    return (
                        <div role="status" className="cc-notice" key={id}>
                            Testing the {label} connection…
                        </div>
                    );
                }
                if (!tr.supported || tr.status === 'verification_required') {
                    return (
                        <div role="status" className="cc-notice" key={id}>
                            <strong>{label}: verification needed.</strong> ChiChi cannot check this connection
                            automatically. Follow the setup guide and send a test message from an approved customer to
                            confirm it works.
                        </div>
                    );
                }
                if (tr.ok) {
                    return (
                        <div role="status" className="cc-notice" key={id}>
                            <strong>{label}: connection verified.</strong> ChiChi reached your messaging service and
                            accepted the connection details. This does not confirm end-to-end message delivery.
                        </div>
                    );
                }
                return (
                    <ErrorNotice
                        key={id}
                        title={label + ': connection test did not succeed.'}
                        message={tr.message + (tr.next_step ? ' ' + tr.next_step : '')}
                    />
                );
            })}
            <div className="cc-channel-grid">
                {channelDefs.map((def) => {
                    const status = statusFor(def);
                    const connection = firstConnectionForType(def.type);
                    const cardAction = status.label === 'Not connected' ? 'Connect ' + def.title : 'Manage connection';
                    return (
                        <div className={'cc-channel-card' + (selected === def.key ? ' cc-selected' : '')} key={def.key}>
                            <div className="cc-channel-head">
                                <div className="cc-channel-title">
                                    <ChannelLogo type={def.key} />
                                    <div>
                                        <strong>{def.title}</strong>
                                        <span>{def.tagline}</span>
                                    </div>
                                </div>
                                <span className={'cc-pill ' + status.tone}>{status.label}</span>
                            </div>
                            <p>{def.description}</p>
                            <p className="cc-hint">{status.detail}</p>
                            <div className="cc-actions">
                                <button
                                    type="button"
                                    className="cc-btn secondary"
                                    onClick={() => openChannel(def.key)}
                                    aria-label={cardAction + ' for ' + def.title}
                                >
                                    {cardAction}
                                </button>
                                {def.key !== 'webchat' && connection?.enabled && (
                                    <button
                                        type="button"
                                        className="cc-btn secondary"
                                        disabled={testingId === connection.id}
                                        onClick={() => void testChannel(connection.id)}
                                    >
                                        {testingId === connection.id ? 'Testing…' : 'Test connection'}
                                    </button>
                                )}
                            </div>
                        </div>
                    );
                })}
            </div>

            {selectedDef && (
                <Panel title={selectedDef.title} description={selectedDef.tagline}>
                    <div className="cc-channel-guide">
                        <div>
                            <h3 className="cc-subhead">What customers can do</h3>
                            <ul className="cc-guide-list">
                                {selectedDef.customerCan.map((item) => (
                                    <li key={item}>{item}</li>
                                ))}
                            </ul>
                            <details className="cc-details">
                                <summary>Technical information</summary>
                                <ul className="cc-guide-list">
                                    {selectedDef.requirements.map((item) => (
                                        <li key={item}>{item}</li>
                                    ))}
                                </ul>
                                {selectedDef.docsUrl && (
                                    <p className="cc-hint">
                                        <a href={selectedDef.docsUrl} target="_blank" rel="noopener noreferrer">
                                            {selectedDef.docsLabel}
                                        </a>
                                    </p>
                                )}
                            </details>
                        </div>
                        <div className="cc-channel-next">
                            <div className="cc-assistant-status">
                                <span className={'cc-pill ' + statusFor(selectedDef).tone}>
                                    {statusFor(selectedDef).label}
                                </span>
                                <span className="cc-hint">{statusFor(selectedDef).detail}</span>
                            </div>
                            {selectedDef.key === 'webchat' ? (
                                <>
                                    <h3 className="cc-subhead">Website chat status</h3>
                                    <p className="cc-hint">
                                        {selectedDef.flagEnabled
                                            ? !live
                                                ? 'Website chat is configured, but live customer messaging is off. A technical administrator must set CHICHI_GO_LIVE=true and restart ChiChi before visitors can start a conversation.'
                                                : flags?.web_chat_origins
                                                  ? 'Website chat is ready. Add the ChiChi chat widget to your website so visitors can start a conversation.'
                                                  : 'Website chat is switched on, but your website address has not been approved yet. Ask a technical administrator to add your website address and restart ChiChi.'
                                            : 'Website chat is turned off for this workspace. A technical administrator can turn it on in Advanced Mode.'}
                                    </p>
                                    <div className="cc-actions">
                                        <button
                                            type="button"
                                            className="cc-btn secondary"
                                            onClick={() => setSelected(null)}
                                        >
                                            Close
                                        </button>
                                    </div>
                                </>
                            ) : (
                                <>
                                    {!selectedDef.flagEnabled && (
                                        <div className="cc-notice">
                                            {selectedDef.flagName} is turned off for this workspace. A technical
                                            administrator can turn it on in Advanced Mode.
                                        </div>
                                    )}
                                    {!formOpen ? (
                                        <>
                                            {existingForType(selectedDef.type).length > 0 && (
                                                <div className="cc-check-list">
                                                    {existingForType(selectedDef.type).map((conn) => {
                                                        const v = localVerifications[conn.id];
                                                        const current = v && v.revision === revision;
                                                        return (
                                                            <div className="cc-setup-item" key={conn.id}>
                                                                <div className="cc-setup-copy">
                                                                    <strong>
                                                                        {channelName(conn.type)} connection
                                                                        {existingForType(selectedDef.type).length > 1
                                                                            ? ' · ' + conn.id
                                                                            : ''}
                                                                    </strong>
                                                                    <span>
                                                                        {conn.enabled ? 'Turned on' : 'Paused'} ·{' '}
                                                                        {(conn.type === 'gowa' || conn.type === 'gramrift') && conn.allow_all
                                                                            ? 'All direct customers'
                                                                            : conn.allowed.length +
                                                                              ' approved test customer' +
                                                                              (conn.allowed.length === 1 ? '' : 's')}
                                                                    </span>
                                                                    {current && (
                                                                        <span className={v.ok ? '' : 'cc-flag-warn'}>
                                                                            {v.ok
                                                                                ? 'Connection verified ' +
                                                                                  formatCheckedAt(v.checked_at)
                                                                                : 'Last test did not succeed'}
                                                                        </span>
                                                                    )}
                                                                </div>
                                                                {conn.enabled && (
                                                                    <button
                                                                        type="button"
                                                                        className="cc-btn secondary"
                                                                        disabled={testingId === conn.id}
                                                                        onClick={() => void testChannel(conn.id)}
                                                                    >
                                                                        {testingId === conn.id
                                                                            ? 'Testing…'
                                                                            : 'Test connection'}
                                                                    </button>
                                                                )}
                                                            </div>
                                                        );
                                                    })}
                                                </div>
                                            )}
                                            <div className="cc-actions">
                                                {(selectedDef.key === 'gowa' || selectedDef.key === 'gramrift') && (
                                                    <button
                                                        type="button"
                                                        className="cc-btn"
                                                        onClick={openAutoPair}
                                                        disabled={live || !selectedDef.flagEnabled}
                                                        title={
                                                            live
                                                                ? 'Turn off live customer messaging before changing connections.'
                                                                : undefined
                                                        }
                                                    >
                                                        Auto-pair
                                                    </button>
                                                )}
                                                <button
                                                    type="button"
                                                    className={(selectedDef.key === 'gowa' || selectedDef.key === 'gramrift') ? 'cc-btn secondary' : 'cc-btn'}
                                                    onClick={beginForm}
                                                    disabled={!selectedDef.flagEnabled}
                                                >
                                                    {existingForType(selectedDef.type).length
                                                        ? 'Edit connection details'
                                                        : 'Set up connection'}
                                                </button>
                                                <button
                                                    type="button"
                                                    className="cc-btn secondary"
                                                    onClick={() => setShowHelp((v) => !v)}
                                                >
                                                    {showHelp ? 'Hide setup help' : 'How do I set this up?'}
                                                </button>
                                                <button
                                                    type="button"
                                                    className="cc-btn secondary"
                                                    onClick={() => setSelected(null)}
                                                >
                                                    Close
                                                </button>
                                            </div>
                                            {autoPairOpen && (selectedDef.key === 'gowa' || selectedDef.key === 'gramrift') && (
                                                <form
                                                    className="cc-channel-form"
                                                    onSubmit={(e) => {
                                                        e.preventDefault();
                                                        void submitAutoPair();
                                                    }}
                                                >
                                                    <h3 className="cc-subhead">
                                                        Auto-pair {selectedDef.title}
                                                    </h3>
                                                    {live && (
                                                        <div className="cc-notice">
                                                            Live customer messaging is on. A technical administrator must
                                                            turn it off (CHICHI_GO_LIVE=false and restart ChiChi) before
                                                            auto-pairing can change a connection.
                                                        </div>
                                                    )}
                                                    <div className="cc-grid">
                                                        {selectedDef.key === 'gowa' ? (
                                                            <label className="cc-field">
                                                                WhatsApp phone number
                                                                <input
                                                                    value={pairForm.phone}
                                                                    onChange={(e) => updatePair('phone', e.target.value)}
                                                                    placeholder="628123456789 or 0812..."
                                                                    required
                                                                    disabled={live || pairing}
                                                                />
                                                            </label>
                                                        ) : (
                                                            <label className="cc-field">
                                                                Instagram username
                                                                <input
                                                                    value={pairForm.instagram_username}
                                                                    onChange={(e) =>
                                                                        updatePair('instagram_username', e.target.value)
                                                                    }
                                                                    placeholder="yourbrand (without @)"
                                                                    required
                                                                    disabled={live || pairing}
                                                                />
                                                            </label>
                                                        )}
                                                        <label className="cc-field">
                                                            {selectedDef.key === 'gowa'
                                                                ? 'GOWA service address'
                                                                : 'GramRift service address'}
                                                            <input
                                                                value={pairForm.url}
                                                                onChange={(e) => updatePair('url', e.target.value)}
                                                                required
                                                                disabled={live || pairing}
                                                            />
                                                        </label>
                                                        <label className="cc-field">
                                                            {selectedDef.key === 'gowa'
                                                                ? 'GOWA username'
                                                                : 'GramRift admin username'}
                                                            <input
                                                                value={pairForm.username}
                                                                onChange={(e) => updatePair('username', e.target.value)}
                                                                autoComplete="off"
                                                                required
                                                                disabled={live || pairing}
                                                            />
                                                        </label>
                                                        <label className="cc-field">
                                                            {selectedDef.key === 'gowa'
                                                                ? 'GOWA password'
                                                                : 'GramRift admin password'}
                                                            <input
                                                                type="password"
                                                                value={pairForm.password}
                                                                onChange={(e) => updatePair('password', e.target.value)}
                                                                autoComplete="new-password"
                                                                placeholder={
                                                                    selectedDef.key === 'gowa' &&
                                                                    connections.find((c) => c.type === 'gowa')?.has_password
                                                                        ? 'Stored — leave blank to keep'
                                                                        : ''
                                                                }
                                                                required={
                                                                    selectedDef.key === 'gramrift' ||
                                                                    !connections.find((c) => c.type === 'gowa')?.has_password
                                                                }
                                                                disabled={live || pairing}
                                                            />
                                                        </label>
                                                        {selectedDef.key === 'gramrift' && (
                                                            <label className="cc-field">
                                                                GramRift profile
                                                                <input
                                                                    value={pairForm.profile}
                                                                    onChange={(e) => updatePair('profile', e.target.value)}
                                                                    placeholder="default"
                                                                    disabled={live || pairing}
                                                                />
                                                            </label>
                                                        )}
                                                        <label className="cc-field">
                                                            ChiChi webhook URL (optional)
                                                            <input
                                                                value={pairForm.webhook_url}
                                                                onChange={(e) =>
                                                                    updatePair('webhook_url', e.target.value)
                                                                }
                                                                placeholder="Auto-detect from ChiChi settings"
                                                                disabled={live || pairing}
                                                            />
                                                        </label>
                                                    </div>
                                                    <label className="cc-check">
                                                        <input
                                                            type="checkbox"
                                                            checked={!pairForm.allow_all}
                                                            onChange={(e) => updatePair('allow_all', !e.target.checked)}
                                                            disabled={live || pairing}
                                                        />
                                                        <span>Require sender allowlist (turn off to reply to every direct customer)</span>
                                                    </label>
                                                    <label className="cc-field">
                                                        Allowed test customers (one per line)
                                                        <textarea
                                                            rows={3}
                                                            value={pairForm.allowed}
                                                            onChange={(e) => updatePair('allowed', e.target.value)}
                                                            placeholder={
                                                                pairForm.allow_all
                                                                    ? 'Optional while allow all is on'
                                                                    : selectedDef.key === 'gowa'
                                                                      ? 'One phone number or JID per line'
                                                                      : 'One Instagram sender ID per line'
                                                            }
                                                            disabled={live || pairing}
                                                        />
                                                    </label>
                                                    <p className="cc-hint">
                                                        {selectedDef.key === 'gowa'
                                                            ? 'The WhatsApp account must already be paired and signed in inside GOWA. ChiChi finds its device from the phone number and configures the signed webhook automatically.'
                                                            : 'The Instagram account must already be connected inside GramRift. ChiChi resolves the username to its numeric account ID, creates a profile-scoped chatbot key and configures the webhook automatically. Administrator credentials are used only for this pairing request and are not stored.'}
                                                    </p>
                                                    {pairError && (
                                                        <ErrorNotice
                                                            title="Auto-pair did not succeed."
                                                            detail={pairError}
                                                            next="Check the details and try again."
                                                        />
                                                    )}
                                                    {pairResult &&
                                                        (pairResult.ok ? (
                                                            <div role="status" className="cc-notice">
                                                                <strong>{pairResult.message}</strong> Connection{' '}
                                                                {pairResult.gateway_id} was saved with encrypted
                                                                credentials.
                                                            </div>
                                                        ) : (
                                                            <ErrorNotice
                                                                title="Auto-pair did not succeed."
                                                                detail={pairResult.message}
                                                                next="Make sure the account is already authenticated in the gateway service, then try again."
                                                            />
                                                        ))}
                                                    <div className="cc-actions">
                                                        <button
                                                            className="cc-btn"
                                                            disabled={pairing || live || !selectedDef.flagEnabled}
                                                        >
                                                            {pairing ? 'Pairing…' : 'Pair automatically'}
                                                        </button>
                                                        <button
                                                            type="button"
                                                            className="cc-btn secondary"
                                                            onClick={() => {
                                                                setAutoPairOpen(false);
                                                                setPairError('');
                                                                setPairResult(null);
                                                            }}
                                                            disabled={pairing}
                                                        >
                                                            Cancel
                                                        </button>
                                                    </div>
                                                </form>
                                            )}
                                            {showHelp && (
                                                <div className="cc-notice">
                                                    <strong>ChiChi works with your messaging service.</strong> For
                                                    WhatsApp and Instagram, a separate messaging service (GOWA or
                                                    GramRift) must be installed, paired and kept running by you or a
                                                    technical administrator. ChiChi cannot install or pair that service
                                                    for you. See the setup guide under Technical information for the
                                                    exact steps.
                                                </div>
                                            )}
                                        </>
                                    ) : (
                                        <form
                                            className="cc-channel-form"
                                            onSubmit={(e) => {
                                                e.preventDefault();
                                                submitForm();
                                            }}
                                        >
                                            <div className="cc-grid">
                                                <label className="cc-field">
                                                    Connection name
                                                    <input
                                                        value={form.id}
                                                        onChange={(e) => update('id', e.target.value)}
                                                        pattern="[a-z0-9][a-z0-9_\-]{0,63}"
                                                        required
                                                        disabled={connections.some(
                                                            (c) => c.id === form.id && c.type === selectedDef.type,
                                                        )}
                                                    />
                                                </label>
                                                {selectedDef.key !== 'telegram' && (
                                                    <label className="cc-field">
                                                        {formCopy.url}
                                                        <input
                                                            value={form.url}
                                                            onChange={(e) => update('url', e.target.value)}
                                                            required
                                                        />
                                                    </label>
                                                )}
                                                <label className="cc-field">
                                                    {formCopy.account}
                                                    <input
                                                        value={form.account}
                                                        onChange={(e) => update('account', e.target.value)}
                                                        required
                                                    />
                                                </label>
                                                {selectedDef.key === 'gowa' && (
                                                    <label className="cc-field">
                                                        {formCopy.device}
                                                        <input
                                                            value={form.device}
                                                            onChange={(e) => update('device', e.target.value)}
                                                        />
                                                    </label>
                                                )}
                                                {selectedDef.key === 'gramrift' && (
                                                    <label className="cc-field">
                                                        Profile name
                                                        <input
                                                            value={form.profile}
                                                            onChange={(e) => update('profile', e.target.value)}
                                                            placeholder="default"
                                                        />
                                                    </label>
                                                )}
                                                {selectedDef.key === 'gowa' && (
                                                    <>
                                                        <label className="cc-field">
                                                            {formCopy.username}
                                                            <input
                                                                value={form.username}
                                                                onChange={(e) => update('username', e.target.value)}
                                                                autoComplete="off"
                                                            />
                                                        </label>
                                                        <label className="cc-field">
                                                            {formCopy.password}
                                                            <input
                                                                type="password"
                                                                value={form.password}
                                                                onChange={(e) => update('password', e.target.value)}
                                                                autoComplete="new-password"
                                                                placeholder={
                                                                    connections.find((c) => c.id === form.id)
                                                                        ?.has_secret
                                                                        ? 'Stored — leave blank to keep'
                                                                        : ''
                                                                }
                                                            />
                                                        </label>
                                                    </>
                                                )}
                                                {(selectedDef.key === 'gramrift' || selectedDef.key === 'telegram') && (
                                                    <label className="cc-field">
                                                        {formCopy.token}
                                                        <input
                                                            type="password"
                                                            value={form.token}
                                                            onChange={(e) => update('token', e.target.value)}
                                                            autoComplete="new-password"
                                                            placeholder={
                                                                connections.find((c) => c.id === form.id)?.has_secret
                                                                    ? 'Stored — leave blank to keep'
                                                                    : ''
                                                            }
                                                        />
                                                    </label>
                                                )}
                                                {selectedDef.key === 'email' && (
                                                    <>
                                                        <label className="cc-field">
                                                            Sign-in method
                                                            <select
                                                                value={form.auth}
                                                                onChange={(e) => update('auth', e.target.value)}
                                                            >
                                                                <option value="bearer">Access key</option>
                                                                <option value="none">No sign-in required</option>
                                                            </select>
                                                        </label>
                                                        {form.auth === 'bearer' && (
                                                            <label className="cc-field">
                                                                {formCopy.token}
                                                                <input
                                                                    type="password"
                                                                    value={form.token}
                                                                    onChange={(e) => update('token', e.target.value)}
                                                                    autoComplete="new-password"
                                                                    placeholder={
                                                                        connections.find((c) => c.id === form.id)
                                                                            ?.has_secret
                                                                            ? 'Stored — leave blank to keep'
                                                                            : ''
                                                                    }
                                                                />
                                                            </label>
                                                        )}
                                                    </>
                                                )}
                                                <label className="cc-field">
                                                    {formCopy.secret}
                                                    <input
                                                        type="password"
                                                        value={form.secret}
                                                        onChange={(e) => update('secret', e.target.value)}
                                                        autoComplete="new-password"
                                                        placeholder={
                                                            connections.find((c) => c.id === form.id)?.has_secret
                                                                ? 'Stored — leave blank to keep'
                                                                : 'Paste or generate a secret'
                                                        }
                                                    />
                                                </label>
                                            </div>
                                            <div className="cc-actions" style={{ marginTop: 0 }}>
                                                <button
                                                    type="button"
                                                    className="cc-btn secondary"
                                                    onClick={generateSecret}
                                                >
                                                    Generate security secret
                                                </button>
                                            </div>
                                            {(selectedDef.key === 'gowa' || selectedDef.key === 'gramrift') && (
                                                <label className="cc-check">
                                                    <input
                                                        type="checkbox"
                                                        checked={!form.allow_all}
                                                        onChange={(e) => update('allow_all', !e.target.checked)}
                                                    />
                                                    <span>Require sender allowlist (turn off to reply to every direct customer)</span>
                                                </label>
                                            )}
                                            <label className="cc-field">
                                                Test customers (one per line)
                                                <textarea
                                                    rows={3}
                                                    value={form.allowed}
                                                    onChange={(e) => update('allowed', e.target.value)}
                                                    placeholder={
                                                        form.allow_all && (selectedDef.key === 'gowa' || selectedDef.key === 'gramrift')
                                                            ? 'Optional while allow all is on'
                                                            : formCopy.allowedPlaceholder
                                                    }
                                                />
                                            </label>
                                            <p className="cc-hint">
                                                {selectedDef.key === 'gowa' || selectedDef.key === 'gramrift'
                                                    ? form.allow_all
                                                        ? 'All direct customers are answered. Blocked senders remain blocked.'
                                                        : 'Only listed customers can message. Turn on allow all to reply to every direct customer.'
                                                    : 'Only these customers can message during testing. Live customer messaging is turned on separately by a technical administrator.'}
                                            </p>
                                            <label className="cc-check">
                                                <input
                                                    type="checkbox"
                                                    checked={form.enabled}
                                                    onChange={(e) => update('enabled', e.target.checked)}
                                                />
                                                <span>Turn on this connection</span>
                                            </label>
                                            {formError && (
                                                <ErrorNotice
                                                    title="Check the connection details."
                                                    detail={formError}
                                                    next="Correct the details above and save the connection again."
                                                />
                                            )}
                                            <div className="cc-actions">
                                                <button
                                                    className="cc-btn"
                                                    disabled={saving || !selectedDef.flagEnabled}
                                                >
                                                    {saving ? 'Saving…' : 'Save connection'}
                                                </button>
                                                <button
                                                    type="button"
                                                    className="cc-btn secondary"
                                                    onClick={() => setFormOpen(false)}
                                                >
                                                    Cancel
                                                </button>
                                            </div>
                                        </form>
                                    )}
                                </>
                            )}
                        </div>
                    </div>
                </Panel>
            )}

            <Panel
                title="Saved connections"
                description="Turn connections on or pause them, and review who can test each one. A saved connection is not the same as a verified connection."
            >
                {gateways.length === 0 ? (
                    <div className="cc-empty">
                        <strong>No messaging channels connected yet.</strong>
                        <p>Choose a channel card above to connect your first one.</p>
                    </div>
                ) : (
                    <div className="cc-inbox-list">
                        {gateways.map((gateway) => {
                            const conn = connections.find((c) => c.id === gateway.id);
                            const verification = localVerifications[gateway.id];
                            const current = verification && verification.revision === revision;
                            const def = channelDefs.find((d) => d.type === gateway.type);
                            return (
                                <div className="cc-inbox-row" key={gateway.id}>
                                    <div className="cc-inbox-main">
                                        <strong>{def?.title || channelName(gateway.type)}</strong>
                                        <span>
                                            {(gateway.type === 'gowa' || gateway.type === 'gramrift') && gateway.allow_all
                                                ? 'All direct customers'
                                                : gateway.allowed +
                                                  ' approved test customer' +
                                                  (gateway.allowed === 1 ? '' : 's')}
                                            {current
                                                ? ' · ' +
                                                  (verification.ok
                                                      ? 'verified ' + formatCheckedAt(verification.checked_at)
                                                      : 'last test did not succeed')
                                                : ' · not tested yet'}
                                        </span>
                                    </div>
                                    <span className={'cc-pill ' + (gateway.enabled ? 'good' : 'wait')}>
                                        {gateway.enabled ? 'Turned on' : 'Paused'}
                                    </span>
                                    {conn && (
                                        <button
                                            type="button"
                                            className="cc-btn secondary"
                                            disabled={live || !!busyId}
                                            title={
                                                live
                                                    ? 'Turn off live customer messaging before changing connections.'
                                                    : undefined
                                            }
                                            onClick={() => toggleConnection(conn)}
                                        >
                                            {busyId === conn.id
                                                ? 'Saving…'
                                                : gateway.enabled
                                                  ? 'Pause connection'
                                                  : 'Turn on connection'}
                                        </button>
                                    )}
                                </div>
                            );
                        })}
                    </div>
                )}
            </Panel>
            <details className="cc-details">
                <summary>Advanced connection settings</summary>
                <p className="cc-hint">
                    For technical administrators. These settings edit the same saved connections used by the guided
                    setup above.
                </p>
                <GatewayEditor connections={connections} revision={revision} live={live} result={result} />
            </details>
        </>
    );
}
