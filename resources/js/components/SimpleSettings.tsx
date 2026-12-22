import { Link } from '@inertiajs/react';
import { setUiMode } from '../lib/uiMode';
import { PageHead, Panel } from './Workspace';

type Props = {
    businessName: string;
    aiConnected: boolean;
    channelsConnected: number;
    assistantReady: boolean;
    live: boolean;
};

export default function SimpleSettings({ businessName, aiConnected, channelsConnected, assistantReady, live }: Props) {
    const items = [
        {
            title: 'Business profile',
            description: businessName
                ? `Current business: ${businessName}`
                : 'Add your business name, type and description.',
            href: '/admin?section=company',
            action: 'Edit profile',
        },
        {
            title: 'AI Assistant',
            description: assistantReady
                ? 'Your assistant is configured and ready for testing.'
                : 'Choose your assistant personality, capabilities and knowledge.',
            href: '/admin/agents',
            action: 'Open assistant',
        },
        {
            title: 'Messaging channels',
            description:
                channelsConnected > 0
                    ? `${channelsConnected} channel${channelsConnected === 1 ? '' : 's'} turned on.`
                    : 'Connect WhatsApp, Instagram, Telegram, email or website chat.',
            href: '/admin?section=gateways',
            action: 'Manage channels',
        },
        {
            title: 'Team & permissions',
            description: 'Add employee accounts and choose what each person can access.',
            href: '/admin?section=security',
            action: 'Manage team',
        },
    ];
    return (
        <>
            <PageHead
                title="Settings"
                description="Manage your business assistant, channels and team. Technical settings are kept in Advanced Mode."
            />
            <Panel title="Workspace settings">
                <div className="cc-settings-grid">
                    {items.map((item) => (
                        <div className="cc-settings-card" key={item.title}>
                            <div>
                                <strong>{item.title}</strong>
                                <p className="cc-hint">{item.description}</p>
                            </div>
                            <Link href={item.href} className="cc-btn secondary">
                                {item.action}
                            </Link>
                        </div>
                    ))}
                </div>
            </Panel>
            <Panel title="General">
                <div className="cc-settings-card">
                    <div>
                        <strong>Appearance</strong>
                        <p className="cc-hint">Switch between light and dark appearance.</p>
                    </div>
                    <button
                        type="button"
                        className="cc-btn secondary"
                        onClick={() => window.dispatchEvent(new Event('cc:toggle-theme'))}
                    >
                        Switch light / dark
                    </button>
                </div>
                <div className="cc-settings-card">
                    <div>
                        <strong>Setup status</strong>
                        <p className="cc-hint">
                            AI service: {aiConnected ? 'connected' : 'not connected'} · Assistant:{' '}
                            {assistantReady ? 'configured' : 'not configured'} · Live customer messaging:{' '}
                            {live ? 'on' : 'off'}
                        </p>
                    </div>
                    <Link href="/admin/onboarding" className="cc-btn secondary">
                        Open guided setup
                    </Link>
                </div>
                <div className="cc-settings-card">
                    <div>
                        <strong>Advanced Administration</strong>
                        <p className="cc-hint">
                            Technical settings for administrators: AI providers, integrations, workflows, diagnostics
                            and other advanced controls.
                        </p>
                    </div>
                    <button type="button" className="cc-btn secondary" onClick={() => setUiMode('advanced')}>
                        Switch to Advanced Mode
                    </button>
                </div>
            </Panel>
            <Panel
                title="When a technical administrator is needed"
                description="Most daily work can be done here. These setup tasks are intentionally kept in Advanced Mode or on the server."
            >
                <ul className="cc-guide-list">
                    <li>Turning on live customer messaging on the server.</li>
                    <li>Installing and connecting external messaging services for WhatsApp or Instagram.</li>
                    <li>Enabling document preparation and advanced integrations.</li>
                    <li>Backups, upgrades, server health checks and recovery.</li>
                </ul>
                <p className="cc-hint">
                    Finishing setup and turning on live customer messaging are separate. You can prepare and test your
                    assistant safely while live messaging remains off.
                </p>
                <div className="cc-actions">
                    <button type="button" className="cc-btn secondary" onClick={() => setUiMode('advanced')}>
                        Open Advanced Mode
                    </button>
                </div>
                <details className="cc-details cc-details-inline">
                    <summary>Technical details for your administrator</summary>
                    <ul className="cc-guide-list">
                        <li>
                            Live customer messaging requires <code>CHICHI_GO_LIVE=true</code> in <code>.env</code> and a
                            restart of ChiChi.
                        </li>
                        <li>
                            WhatsApp uses a separate GOWA service; Instagram uses a separate GramRift service. Website
                            chat requires <code>CHICHI_WEB_CHAT_ENABLED=true</code> and approved website addresses in{' '}
                            <code>CHICHI_WEB_CHAT_ORIGINS</code>.
                        </li>
                        <li>
                            Document preparation requires an embedding provider. Advanced providers, routing, feature
                            flags and diagnostics are in Advanced Mode.
                        </li>
                        <li>
                            Application health can be checked at{' '}
                            <a href="/up" target="_blank" rel="noopener noreferrer">
                                /up
                            </a>
                            .
                        </li>
                    </ul>
                </details>
            </Panel>
        </>
    );
}
