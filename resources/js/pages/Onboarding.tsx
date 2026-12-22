import { Head, Link, router } from '@inertiajs/react';
import { useState, type ComponentProps } from 'react';
import ChannelLogo from '../components/ChannelLogo';
import ErrorNotice from '../components/ErrorNotice';
import GatewayEditor from '../components/GatewayEditor';
import KnowledgeDocs from '../components/KnowledgeDocs';
import { PageHead, Panel, Workspace } from '../components/Workspace';
import { friendlyError } from '../lib/errors';

type Profile = { name: string; category: string; description: string; language: string; timezone: string };
type Doc = { id: string; title: string; chunk_count?: number | null };
type Agent = { id: string; name: string; description?: string };
type Props = {
    business?: string;
    role: string;
    step: number;
    revision: string;
    completed: boolean;
    skipped: boolean;
    skipped_steps?: number[];
    completed_steps?: number[];
    profile: Profile;
    profile_revision: string;
    ai: { provider: string; model: string; has_key: boolean; revision: string };
    gateway_settings: ComponentProps<typeof GatewayEditor>['connections'];
    gateway_revision: string;
    live: boolean;
    gateway_save: string;
    gateway_error?: string;
    channel_verifications?: Record<
        string,
        { gateway_id: string; ok: boolean; checked_at: string; message: string; revision: string }
    >;
    studio: { default: string; agents: Agent[] };
    studio_revision: string;
    documents: Doc[];
    index_progress?: Record<string, number>;
    embedding_ready?: boolean;
    checklist: {
        business_profile: boolean;
        ai_service: boolean;
        channel: boolean;
        assistant: boolean;
        knowledge: boolean;
        onboarding: boolean;
    };
    channels: number;
    flags?: {
        telegram_enabled?: boolean;
        email_enabled?: boolean;
        web_chat_enabled?: boolean;
        web_chat_origins?: boolean;
    };
    result?: string;
    error?: string;
    probe?: string;
};

const steps = [
    'Business profile',
    'AI service',
    'Channels',
    'AI assistant',
    'Business knowledge',
    'Test assistant',
    'Activation',
];

function post(action: string, data: Record<string, unknown> = {}) {
    router.post('/admin/onboarding', { action, ...data }, { preserveScroll: true, preserveState: false });
}

function csrfHeaders(): Record<string, string> {
    const cookie = document.cookie.split('; ').find((x) => x.startsWith('XSRF-TOKEN='));
    return {
        'Content-Type': 'application/json',
        Accept: 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
        'X-XSRF-TOKEN': decodeURIComponent(cookie?.slice(11) ?? ''),
    };
}

export default function Onboarding(p: Props) {
    const [profile, setProfile] = useState<Profile>({
        name: p.profile.name || '',
        category: p.profile.category || '',
        description: p.profile.description || '',
        language: p.profile.language || 'en',
        timezone: p.profile.timezone || 'UTC',
    });
    const [provider, setProvider] = useState(p.ai.provider || 'openrouter');
    const [model, setModel] = useState(p.ai.model || '');
    const [key, setKey] = useState('');
    const [assistantName, setAssistantName] = useState(
        p.studio.agents.find((a) => a.id === p.studio.default)?.name || 'My Assistant',
    );
    const [personality, setPersonality] = useState('friendly');
    const [language, setLanguage] = useState(p.profile.language || 'en');
    const [capabilities, setCapabilities] = useState<string[]>(['answer_questions', 'recommend_products', 'escalate']);
    const [extra, setExtra] = useState('');
    const [question, setQuestion] = useState('');
    const [testAgent, setTestAgent] = useState(p.studio.default || p.studio.agents[0]?.id || '');
    const [turns, setTurns] = useState<{ customer: string; assistant: string }[]>([]);
    const [playing, setPlaying] = useState(false);
    const [testError, setTestError] = useState('');

    const toggleCapability = (keyName: string) =>
        setCapabilities((old) => (old.includes(keyName) ? old.filter((x) => x !== keyName) : [...old, keyName]));

    const resultMessage: Record<string, string> = {
        profile_saved: 'Business profile saved.',
        ai_saved: 'AI service saved.',
        assistant_saved: 'Assistant configuration saved.',
        uploaded: 'Document uploaded.',
        indexed: 'Document prepared for your assistant.',
        deleted: 'Document removed.',
        skipped: 'Step skipped. You can complete it later.',
    };

    async function testAssistant() {
        if (!question.trim() || playing) return;
        setPlaying(true);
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
                    conversation_id: 'onboarding-test',
                }),
            });
            if (!res.ok) throw new Error('Playground request failed (' + res.status + ').');
            const value = (await res.json()) as { status: string; answer: string };
            if (value.status === 'ok') {
                setTurns((old) => [...old, { customer: question, assistant: value.answer }].slice(-6));
                setQuestion('');
            } else {
                setTestError(
                    value.status === 'human_handoff'
                        ? 'The assistant asked for a team member. This is a simulation only.'
                        : 'The assistant could not reply. Check your AI service connection and try again.',
                );
            }
        } catch (e) {
            setTestError(friendlyError(e instanceof Error ? e.message : ''));
        } finally {
            setPlaying(false);
        }
    }

    const step = Math.min(7, Math.max(1, p.step || 1));
    const canComplete = p.checklist.business_profile && p.checklist.ai_service && p.checklist.assistant;
    const assistantReady = p.checklist.ai_service && p.checklist.assistant;
    const configuredChannels = p.gateway_settings.filter((g) => g.enabled).length;
    const skippedSteps = new Set(p.skipped_steps ?? []);
    const completedSteps = new Set(p.completed_steps ?? []);
    const stepDone = (n: number) => {
        if (n === 1) return p.checklist.business_profile;
        if (n === 2) return p.checklist.ai_service;
        if (n === 3) return p.checklist.channel;
        if (n === 4) return p.checklist.assistant;
        if (n === 5) return p.checklist.knowledge;
        if (n === 6) return completedSteps.has(6);
        return p.completed;
    };
    const stepSkipped = (n: number) => skippedSteps.has(n) && !stepDone(n);
    const requiredSteps = [1, 2, 4, 7];
    const requiredDone = requiredSteps.filter(stepDone).length;
    const requiredPercent = Math.round((100 * requiredDone) / requiredSteps.length);
    const totalDone = [1, 2, 3, 4, 5, 6, 7].filter(stepDone).length;

    return (
        <Workspace role={p.role} section="overview" business={p.business}>
            <Head title="ChiChi — Setup" />
            <PageHead
                title="Set up your business assistant"
                description="A few simple steps to connect your AI service, channels and business knowledge. You can stop and continue later."
            >
                <button type="button" className="cc-btn secondary" onClick={() => post('skip')}>
                    Skip setup
                </button>
            </PageHead>

            <div className="cc-wizard-progress">
                <div className="cc-progress-head">
                    <strong>
                        Required setup: {requiredDone} of {requiredSteps.length} complete
                    </strong>
                    <span>{requiredPercent}%</span>
                </div>
                <div
                    className="cc-progress-bar"
                    role="progressbar"
                    aria-label="Required setup progress"
                    aria-valuenow={requiredPercent}
                    aria-valuemin={0}
                    aria-valuemax={100}
                >
                    <i style={{ width: requiredPercent + '%' }} />
                </div>
                <p className="cc-hint">
                    {totalDone} of 7 steps complete. Required steps are business profile, AI service, AI assistant and
                    finishing setup. Channels and business knowledge are recommended optional steps. Finishing setup
                    does not enable live customer messaging.
                </p>
            </div>
            <nav className="cc-wizard-steps" aria-label="Setup steps">
                {steps.map((label, index) => {
                    const n = index + 1;
                    const done = stepDone(n);
                    const skipped = stepSkipped(n);
                    return (
                        <button
                            key={label}
                            type="button"
                            aria-current={step === n ? 'step' : undefined}
                            className={
                                'cc-wizard-step' +
                                (step === n ? ' cc-active' : '') +
                                (done ? ' cc-done' : '') +
                                (skipped ? ' cc-skipped' : '')
                            }
                            onClick={() => post('save_progress', { step: n })}
                            title={skipped ? 'Skipped — you can complete this later' : done ? 'Completed' : undefined}
                        >
                            <span>{done ? '✓' : n}</span>
                            {label}
                            {skipped && <em>Skipped</em>}
                        </button>
                    );
                })}
            </nav>

            {p.error && (
                <ErrorNotice
                    title="We couldn't complete that setup step."
                    detail={p.error}
                    next="Check the details and try again. Your saved progress is kept."
                />
            )}
            {p.result && resultMessage[p.result] && (
                <div role="status" className="cc-notice">
                    {resultMessage[p.result]}
                </div>
            )}
            {p.probe === 'ok' && (
                <div role="status" className="cc-notice">
                    AI service connection verified. Save the step to keep it.
                </div>
            )}
            {p.probe && p.probe !== 'ok' && (
                <ErrorNotice
                    title="We couldn't verify your AI service connection."
                    message={
                        p.probe === 'stale'
                            ? 'Settings changed in another window.'
                            : "We couldn't connect to your AI service. Check the provider, model and access key, then try again."
                    }
                />
            )}

            {step === 1 && (
                <Panel
                    title="Step 1 · Business profile"
                    description="Tell us about your business so your assistant can answer in the right context."
                >
                    <div className="cc-grid">
                        <label className="cc-field">
                            Business name
                            <input
                                value={profile.name}
                                onChange={(e) => setProfile({ ...profile, name: e.target.value })}
                                required
                                maxLength={255}
                                placeholder="e.g. Warung Nusantara"
                            />
                        </label>
                        <label className="cc-field">
                            What type of business do you operate?
                            <input
                                value={profile.category}
                                onChange={(e) => setProfile({ ...profile, category: e.target.value })}
                                maxLength={120}
                                placeholder="Retail shop, restaurant, clinic, services…"
                            />
                        </label>
                    </div>
                    <label className="cc-field">
                        What products or services do you offer?
                        <textarea
                            rows={4}
                            value={profile.description}
                            onChange={(e) => setProfile({ ...profile, description: e.target.value })}
                            maxLength={2000}
                            placeholder="Describe your business, products, services and typical customers."
                        />
                    </label>
                    <div className="cc-grid">
                        <label className="cc-field">
                            Primary language
                            <select
                                value={profile.language}
                                onChange={(e) => setProfile({ ...profile, language: e.target.value })}
                            >
                                <option value="en">English</option>
                                <option value="id">Bahasa Indonesia</option>
                                <option value="ms">Bahasa Melayu</option>
                                <option value="es">Español</option>
                                <option value="ar">العربية</option>
                            </select>
                        </label>
                        <label className="cc-field">
                            Business timezone
                            <input
                                value={profile.timezone}
                                onChange={(e) => setProfile({ ...profile, timezone: e.target.value })}
                                placeholder="UTC, Asia/Jakarta, Asia/Singapore…"
                                maxLength={64}
                            />
                        </label>
                    </div>
                    <div className="cc-actions">
                        <button
                            type="button"
                            className="cc-btn"
                            onClick={() => post('profile', { ...profile, revision: p.profile_revision })}
                        >
                            Save and continue
                        </button>
                        <button
                            type="button"
                            className="cc-btn secondary"
                            onClick={() => post('skip_step', { step: 1 })}
                        >
                            Skip for now
                        </button>
                    </div>
                </Panel>
            )}

            {step === 2 && (
                <Panel
                    title="Step 2 · Connect an AI service"
                    description="Your AI assistant needs an AI service to understand and respond to customers. Connection details are encrypted and never shown again."
                >
                    <div className="cc-provider-options">
                        {[
                            [
                                'openrouter',
                                'OpenRouter (recommended)',
                                'One connection for many AI models. Good for most businesses.',
                            ],
                            ['openai', 'OpenAI', 'Use an OpenAI access key and model.'],
                            ['gemini', 'Google Gemini', 'Use a Google AI Studio access key and model.'],
                        ].map(([value, label, help]) => (
                            <button
                                key={value}
                                type="button"
                                className={'cc-provider-option' + (provider === value ? ' cc-active' : '')}
                                onClick={() => setProvider(value)}
                            >
                                <strong>{label}</strong>
                                <span>{help}</span>
                            </button>
                        ))}
                    </div>
                    <div className="cc-grid">
                        <label className="cc-field">
                            AI model
                            <input
                                value={model}
                                onChange={(e) => setModel(e.target.value)}
                                placeholder={
                                    provider === 'openrouter'
                                        ? 'e.g. openai/gpt-4o-mini'
                                        : provider === 'openai'
                                          ? 'e.g. gpt-4o-mini'
                                          : 'e.g. gemini-2.0-flash'
                                }
                                required
                            />
                        </label>
                        <label className="cc-field">
                            Access key
                            <input
                                type="password"
                                autoComplete="new-password"
                                value={key}
                                onChange={(e) => setKey(e.target.value)}
                                placeholder={
                                    p.ai.has_key && p.ai.provider === provider
                                        ? 'Stored — leave blank to keep'
                                        : 'Paste your access key'
                                }
                            />
                        </label>
                    </div>
                    <p className="cc-hint">
                        You can get an access key from your chosen AI service:{' '}
                        <a href="https://openrouter.ai/keys" target="_blank" rel="noopener noreferrer">
                            OpenRouter keys
                        </a>
                        {' · '}
                        <a href="https://platform.openai.com/api-keys" target="_blank" rel="noopener noreferrer">
                            OpenAI keys
                        </a>
                        {' · '}
                        <a href="https://aistudio.google.com/apikey" target="_blank" rel="noopener noreferrer">
                            Google AI Studio keys
                        </a>
                        .
                    </p>
                    <div className="cc-actions">
                        <button
                            type="button"
                            className="cc-btn"
                            onClick={() =>
                                post('ai', {
                                    provider,
                                    model,
                                    key,
                                    name: profile.name || p.profile.name,
                                    revision: p.ai.revision,
                                })
                            }
                        >
                            Save and continue
                        </button>
                        <button
                            type="button"
                            className="cc-btn secondary"
                            disabled={!model}
                            onClick={() =>
                                post('probe_ai', {
                                    provider,
                                    model,
                                    key,
                                    name: profile.name || p.profile.name,
                                    revision: p.ai.revision,
                                })
                            }
                        >
                            Test connection
                        </button>
                        <button
                            type="button"
                            className="cc-btn secondary"
                            onClick={() => post('skip_step', { step: 2 })}
                        >
                            Skip for now
                        </button>
                    </div>
                    <p className="cc-hint">
                        Testing sends one small request to your AI service and may use a little usage.
                    </p>
                </Panel>
            )}

            {step === 3 && (
                <>
                    <Panel
                        title="Step 3 · Connect messaging channels"
                        description="Connect where customers talk to you. Live customer messaging stays off until the business is ready and a technical administrator turns it on."
                    >
                        <div className="cc-channel-pick-grid">
                            {[
                                [
                                    'gowa',
                                    'WhatsApp',
                                    'Let customers message your business on WhatsApp and get automatic replies from your assistant.',
                                ],
                                [
                                    'gramrift',
                                    'Instagram',
                                    'Let customers contact your business through Instagram Direct Messages.',
                                ],
                                ['telegram', 'Telegram', 'Let customers message your business through a Telegram bot.'],
                                ['email', 'Email', 'Receive customer emails and send replies from your assistant.'],
                                [
                                    'webchat',
                                    'Website chat',
                                    'Let visitors chat with your assistant directly from your website.',
                                ],
                            ].map(([type, title, help]) => (
                                <div
                                    className={'cc-channel-pick' + (type === 'webchat' ? ' cc-channel-pick-wide' : '')}
                                    key={type}
                                >
                                    <ChannelLogo type={type} />
                                    <div>
                                        <strong>{title}</strong>
                                        <p className="cc-hint">{help}</p>
                                    </div>
                                </div>
                            ))}
                        </div>
                        {p.gateway_save === 'failed' && (
                            <ErrorNotice message={p.gateway_error} title="We couldn't save this channel connection." />
                        )}
                        <div className="cc-actions">
                            <button type="button" className="cc-btn" onClick={() => post('save_progress', { step: 4 })}>
                                Continue
                            </button>
                            <button
                                type="button"
                                className="cc-btn secondary"
                                onClick={() => post('skip_step', { step: 3 })}
                            >
                                Skip for now
                            </button>
                            <Link href="/admin?section=gateways" className="cc-btn secondary">
                                Open Channels
                            </Link>
                        </div>
                        <p className="cc-hint">
                            Saving a connection does not verify it. Use the Channels page to test the connection and see
                            whether it is connected, paused or needs attention.
                        </p>
                    </Panel>
                    <details className="cc-details" open={p.gateway_save === 'failed' ? true : undefined}>
                        <summary>Advanced connection settings</summary>
                        <p className="cc-hint">
                            For technical administrators. The guided setup on the Channels page is recommended for most
                            businesses.
                        </p>
                        <GatewayEditor
                            key={p.gateway_revision}
                            connections={p.gateway_settings}
                            revision={p.gateway_revision}
                            live={p.live}
                            result={p.gateway_save}
                            returnTo="onboarding"
                        />
                    </details>
                </>
            )}

            {step === 4 && (
                <Panel
                    title="Step 4 · Configure your AI assistant"
                    description="Choose how your assistant talks and what it should help customers with. Technical settings remain available in Advanced Mode."
                >
                    <div className="cc-grid">
                        <label className="cc-field">
                            Assistant name
                            <input
                                value={assistantName}
                                onChange={(e) => setAssistantName(e.target.value)}
                                maxLength={100}
                            />
                        </label>
                        <label className="cc-field">
                            Response language
                            <select value={language} onChange={(e) => setLanguage(e.target.value)}>
                                <option value="en">English</option>
                                <option value="id">Bahasa Indonesia</option>
                                <option value="ms">Bahasa Melayu</option>
                                <option value="es">Español</option>
                                <option value="ar">العربية</option>
                            </select>
                        </label>
                    </div>
                    <h3 className="cc-subhead">Personality</h3>
                    <div className="cc-personality-grid">
                        {[
                            ['friendly', 'Friendly and helpful'],
                            ['professional', 'Professional and concise'],
                            ['casual', 'Casual and conversational'],
                            ['formal', 'Formal'],
                        ].map(([value, label]) => (
                            <button
                                key={value}
                                type="button"
                                className={'cc-personality' + (personality === value ? ' cc-active' : '')}
                                onClick={() => setPersonality(value)}
                            >
                                {label}
                            </button>
                        ))}
                    </div>
                    <h3 className="cc-subhead">What should the assistant do?</h3>
                    <div className="cc-check-list">
                        {[
                            [
                                'answer_questions',
                                'Answer customer questions',
                                'Use your business knowledge to reply accurately.',
                            ],
                            [
                                'recommend_products',
                                'Recommend products and services',
                                'Use your published catalog to suggest items.',
                            ],
                            ['explain_products', 'Explain product details', 'Look up prices, stock and descriptions.'],
                            [
                                'customer_info',
                                'Check customer or order information',
                                'Help customers check their own reference.',
                            ],
                            [
                                'bookings',
                                'Assist with bookings and requests',
                                'Prepare requests for your team to confirm.',
                            ],
                            ['collect_info', 'Collect customer information', 'Gather requirements for follow-up.'],
                            ['escalate', 'Transfer to a team member', 'Ask for a human when needed.'],
                        ].map(([value, label, help]) => (
                            <label className="cc-check" key={value}>
                                <input
                                    type="checkbox"
                                    checked={capabilities.includes(value)}
                                    onChange={() => toggleCapability(value)}
                                />
                                <span>
                                    {label}
                                    <span className="cc-check-note"> — {help}</span>
                                </span>
                            </label>
                        ))}
                    </div>
                    <label className="cc-field">
                        Anything else your assistant should know? (optional)
                        <textarea
                            rows={3}
                            value={extra}
                            onChange={(e) => setExtra(e.target.value)}
                            maxLength={1500}
                            placeholder="Example: Always mention our free delivery for orders above Rp250.000."
                        />
                    </label>
                    <div className="cc-actions">
                        <button
                            type="button"
                            className="cc-btn"
                            onClick={() =>
                                post('assistant', {
                                    name: assistantName,
                                    personality,
                                    language,
                                    capabilities,
                                    extra_instructions: extra,
                                    revision: p.studio_revision,
                                })
                            }
                        >
                            Save and continue
                        </button>
                        <button
                            type="button"
                            className="cc-btn secondary"
                            onClick={() => post('skip_step', { step: 4 })}
                        >
                            Skip for now
                        </button>
                    </div>
                </Panel>
            )}

            {step === 5 && (
                <>
                    <Panel
                        title="Step 5 · Add business knowledge"
                        description="Help your assistant learn about your business by adding useful information and documents. Documents are encrypted and can be removed safely."
                    >
                        <div className="cc-actions" style={{ marginTop: 0 }}>
                            <button type="button" className="cc-btn" onClick={() => post('save_progress', { step: 6 })}>
                                Continue
                            </button>
                            <button
                                type="button"
                                className="cc-btn secondary"
                                onClick={() => post('skip_step', { step: 5 })}
                            >
                                Skip for now
                            </button>
                            <Link href="/admin?section=knowledge" className="cc-btn secondary">
                                Open Business Knowledge
                            </Link>
                        </div>
                        <p className="cc-hint">
                            Add policies, opening hours and FAQs in Business Knowledge. Uploaded documents appear below
                            and can be prepared for your assistant.
                        </p>
                    </Panel>
                    <KnowledgeDocs
                        documents={p.documents}
                        indexProgress={p.index_progress}
                        embeddingReady={p.embedding_ready}
                        returnTo="onboarding"
                    />
                </>
            )}

            {step === 6 && (
                <Panel
                    title="Step 6 · Test your assistant"
                    description="Ask a question like a customer would. Testing uses your AI service and may use some AI usage, but never sends customer messages."
                >
                    {!p.checklist.ai_service ? (
                        <ErrorNotice
                            title="Connect your AI service before testing."
                            detail="Testing needs a working AI service. Connect one first, then come back to this step."
                            next="Complete the AI service step, then return here to test your assistant."
                            action={
                                <button
                                    type="button"
                                    className="cc-btn secondary"
                                    onClick={() => post('save_progress', { step: 2 })}
                                >
                                    Go to AI service step
                                </button>
                            }
                        />
                    ) : (
                        <>
                            <label className="cc-field">
                                Assistant
                                <select value={testAgent} onChange={(e) => setTestAgent(e.target.value)}>
                                    <option value="">Default assistant</option>
                                    {p.studio.agents.map((a) => (
                                        <option key={a.id} value={a.id}>
                                            {a.name}
                                        </option>
                                    ))}
                                </select>
                            </label>
                            <div className="cc-chat">
                                {turns.length === 0 && (
                                    <div className="cc-empty">
                                        Try a customer question, for example: "Do you have any products under
                                        Rp100.000?"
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
                            </div>
                            <label className="cc-field">
                                Customer message
                                <textarea
                                    rows={3}
                                    value={question}
                                    onChange={(e) => setQuestion(e.target.value)}
                                    maxLength={4000}
                                    placeholder="Type a customer question…"
                                />
                            </label>
                            {testError && (
                                <ErrorNotice
                                    title="The test message could not be completed."
                                    detail={testError}
                                    next=""
                                />
                            )}
                        </>
                    )}
                    <div className="cc-actions">
                        <button
                            type="button"
                            className="cc-btn"
                            disabled={playing || !question.trim() || !p.checklist.ai_service}
                            onClick={() => void testAssistant()}
                        >
                            {playing ? 'Testing…' : 'Send test message'}
                        </button>
                        <button
                            type="button"
                            className="cc-btn secondary"
                            onClick={() => post('save_progress', { step: 7, completed_step: 6 })}
                        >
                            Continue
                        </button>
                        <button
                            type="button"
                            className="cc-btn secondary"
                            onClick={() => post('skip_step', { step: 6 })}
                        >
                            Skip for now
                        </button>
                    </div>
                </Panel>
            )}

            {step === 7 && (
                <Panel
                    title="Step 7 · Review and finish setup"
                    description="Check what is ready before finishing setup. Setup progress, assistant readiness and live customer messaging are separate things."
                >
                    <div className="cc-setup-list">
                        {[
                            [
                                'Business profile',
                                p.checklist.business_profile,
                                'Your business name and description are saved.',
                                'Required',
                            ],
                            [
                                'AI service',
                                p.checklist.ai_service,
                                'An AI service is connected with an access key and model.',
                                'Required',
                            ],
                            [
                                'Messaging channel',
                                p.checklist.channel,
                                'At least one messaging channel is turned on with approved test customers.',
                                'Recommended',
                            ],
                            [
                                'AI assistant',
                                p.checklist.assistant,
                                'Your assistant is configured and saved.',
                                'Required',
                            ],
                            [
                                'Business knowledge',
                                p.checklist.knowledge,
                                'At least one business information entry or document is added.',
                                'Recommended',
                            ],
                        ].map(([label, done, help, requirement], index) => {
                            const stepNumber = index + 1;
                            const skipped = stepSkipped(stepNumber);
                            return (
                                <div className={'cc-setup-item' + (done ? ' cc-done' : '')} key={String(label)}>
                                    <span className="cc-setup-check" aria-hidden="true">
                                        {done ? '✓' : ''}
                                    </span>
                                    <div className="cc-setup-copy">
                                        <strong>{label}</strong>
                                        <span>
                                            {help} ({requirement})
                                        </span>
                                    </div>
                                    <span
                                        className={
                                            'cc-pill ' +
                                            (done ? 'good' : skipped ? '' : requirement === 'Required' ? 'wait' : '')
                                        }
                                    >
                                        {done
                                            ? 'Completed'
                                            : skipped
                                              ? 'Skipped'
                                              : requirement === 'Required'
                                                ? 'Required'
                                                : 'Optional'}
                                    </span>
                                </div>
                            );
                        })}
                    </div>
                    <div className="cc-grid">
                        <div className="cc-channel-card">
                            <strong>Setup progress</strong>
                            <p className="cc-hint">
                                Required steps are business profile, AI service, AI assistant and finishing setup.
                                Channels and business knowledge are recommended.
                            </p>
                            <span className={'cc-pill ' + (requiredDone === 4 ? 'good' : 'wait')}>
                                {requiredDone} of 4 required complete
                            </span>
                        </div>
                        <div className="cc-channel-card">
                            <strong>Assistant readiness</strong>
                            <p className="cc-hint">
                                {assistantReady
                                    ? 'Your AI service and assistant are configured. You can test the assistant before going live.'
                                    : 'Your assistant still needs a connected AI service and saved assistant settings.'}
                            </p>
                            <span className={'cc-pill ' + (assistantReady ? 'good' : 'wait')}>
                                {assistantReady ? 'Ready to test' : 'Not ready yet'}
                            </span>
                        </div>
                        <div className="cc-channel-card">
                            <strong>Live customer messaging</strong>
                            <p className="cc-hint">
                                {p.live
                                    ? 'Live customer messaging is on. Only turned-on channels with approved test customers process messages.'
                                    : 'Live customer messaging is off. A technical administrator must turn it on on the server before customers are served live.'}
                            </p>
                            <span className={'cc-pill ' + (p.live ? 'good' : 'wait')}>
                                {p.live ? 'Live messaging on' : 'Test mode only'}
                            </span>
                            <details className="cc-details cc-details-inline">
                                <summary>Technical details for your administrator</summary>
                                <p className="cc-hint">
                                    Live customer messaging requires <code>CHICHI_GO_LIVE=true</code> in{' '}
                                    <code>.env</code> and a restart of ChiChi.
                                </p>
                            </details>
                        </div>
                    </div>
                    {!canComplete && (
                        <div className="cc-notice">
                            Complete your business profile, connect an AI service and configure your assistant before
                            finishing setup. You can return to earlier steps above.
                        </div>
                    )}
                    {p.channels > 0 && (
                        <p className="cc-hint">
                            {p.channels} channel{p.channels === 1 ? '' : 's'} turned on · {configuredChannels} saved
                            connection
                            {configuredChannels === 1 ? '' : 's'}.
                        </p>
                    )}
                    <div className="cc-actions">
                        <button
                            type="button"
                            className="cc-btn"
                            disabled={!canComplete}
                            onClick={() => post('complete')}
                        >
                            Finish setup
                        </button>
                        <Link href="/admin" className="cc-btn secondary">
                            Back to dashboard
                        </Link>
                    </div>
                    <p className="cc-hint">Finishing setup does not turn on live customer messaging.</p>
                </Panel>
            )}
        </Workspace>
    );
}
