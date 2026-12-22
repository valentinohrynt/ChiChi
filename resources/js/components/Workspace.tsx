import { Link } from '@inertiajs/react';
import { useEffect, useState, type ReactNode } from 'react';
import { roleLabel } from '../lib/labels';
import { setUiMode, useUiMode } from '../lib/uiMode';
import { BrandLogo } from './Brand';

const groups = [
    {
        label: 'Workspace',
        items: [
            ['overview', 'Overview', 'grid'],
            ['conversations', 'Conversations', 'chat'],
            ['crm', 'Contacts & CRM', 'building'],
            ['workspaces', 'Workspaces', 'layers'],
        ],
    },
    {
        label: 'Data & catalog',
        items: [
            ['databases', 'Database connections', 'layers'],
            ['catalog', 'Products & services', 'box'],
            ['indexing', 'AI indexing', 'layers'],
            ['knowledge', 'Knowledge base', 'book'],
            ['retrieval', 'Retrieval & sources', 'layers'],
            ['booking', 'Booking & reservations', 'book'],
        ],
    },
    {
        label: 'Chatbot & channels',
        items: [
            ['agents', 'AI Agent Studio', 'sliders'],
            ['providers', 'Providers & routing', 'link'],
            ['workflows', 'Workflow Studio', 'layers'],
            ['audio', 'Voice & audio', 'activity'],
            ['tools', 'Custom tools', 'link'],
            ['mcp', 'MCP server', 'link'],
            ['plugins', 'Plugin catalog', 'box'],
            ['automation', 'Automation', 'layers'],
            ['campaigns', 'Consent campaigns', 'send'],
            ['behavior', 'Bot behavior', 'sliders'],
            ['gateways', 'Gateway connections', 'link'],
            ['social', 'Social operations', 'send'],
        ],
    },
    {
        label: 'Operations',
        items: [
            ['monitoring', 'System monitoring', 'activity'],
            ['observability', 'Observability & audit', 'activity'],
            ['evaluations', 'Evaluation & quality', 'chart'],
            ['payments', 'Payments', 'chart'],
            ['usage', 'AI usage', 'chart'],
            ['analytics', 'Analytics', 'chart'],
            ['finance', 'Billing & revenue', 'chart'],
        ],
    },
    {
        label: 'Settings',
        items: [
            ['company', 'Business profile', 'building'],
            ['security', 'Access & security', 'shield'],
            ['configuration', 'System configuration', 'settings'],
        ],
    },
];
const simpleGroups = [
    {
        label: 'Main',
        items: [
            ['overview', 'Dashboard', 'grid'],
            ['conversations', 'Inbox', 'chat'],
            ['crm', 'Customers', 'building'],
        ],
    },
    {
        label: 'Business',
        items: [
            ['catalog', 'Products & Services', 'box'],
            ['knowledge', 'Business Knowledge', 'book'],
            ['agents', 'AI Assistant', 'sliders'],
            ['automation', 'Automation', 'layers'],
            ['analytics', 'Reports', 'chart'],
            ['social', 'Social posts', 'send'],
        ],
    },
    {
        label: 'Configuration',
        items: [
            ['gateways', 'Channels', 'link'],
            ['company', 'Business Profile', 'building'],
            ['security', 'Team & Permissions', 'shield'],
            ['configuration', 'Settings', 'settings'],
        ],
    },
];
export const titles = Object.fromEntries(groups.flatMap((g) => g.items.map((i) => [i[0], i[1]])));
export const simpleTitles = Object.fromEntries(simpleGroups.flatMap((g) => g.items.map((i) => [i[0], i[1]])));
const paths: Record<string, { base: string; accent?: string }> = {
    grid: { base: 'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z', accent: 'M14 3h7v7h-7z' },
    chat: { base: 'M4 4h16v13H9l-5 4z M8 9h8', accent: 'M8 13h5' },
    box: { base: 'M3 7l9-4 9 4v10l-9 4-9-4z M3 7l9 4 9-4 M12 11v10', accent: 'M12 11v10' },
    layers: { base: 'M3 7l9-4 9 4-9 4z M3 12l9 4 9-4 M3 17l9 4 9-4', accent: 'M3 7l9-4 9 4-9 4z' },
    book: { base: 'M4 4h12a3 3 0 0 1 3 3v13H7a3 3 0 0 1-3-3z M7 4v16 M10 9h6 M10 13h6', accent: 'M10 9h6' },
    sliders: { base: 'M4 6h16 M4 12h16 M4 18h16 M8 3v6 M16 9v6 M10 15v6', accent: 'M8 3v6' },
    link: {
        base: 'M9 15l6-6 M8 12l-2 2a4 4 0 0 0 6 6l3-3 M9 7l3-3a4 4 0 0 1 6 6l-2 2',
        accent: 'M9 15l6-6',
    },
    send: { base: 'M3 4l18 8-18 8 4-8z', accent: 'M7 12h14' },
    activity: { base: 'M2 12h5l3-8 4 16 3-8h5', accent: 'M17 12h5' },
    chart: { base: 'M4 4v16h16 M8 16v-4 M12 16V8 M16 16v-7', accent: 'M16 16v-7' },
    building: { base: 'M4 21V3h12v18 M16 9h4v12 M8 7h4 M8 11h4 M8 15h4 M2 21h20', accent: 'M8 15h4' },
    shield: { base: 'M12 3l8 3v6c0 5-8 9-8 9s-8-4-8-9V6z', accent: 'M8 12l3 3 5-6' },
    settings: { base: 'M4 7h16 M4 17h16 M9 4v6 M15 14v6', accent: 'M9 4v6' },
    search: { base: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14z M16 16l4 4', accent: 'M11 8a3 3 0 0 1 3 3' },
    plus: { base: 'M12 5v14', accent: 'M5 12h14' },
    bell: { base: 'M6 17V10a6 6 0 0 1 12 0v7l2 1H4z', accent: 'M10 21h4' },
    panel: { base: 'M3 4h18v16H3z', accent: 'M9 4v16' },
    sun: {
        base: 'M12 2v2 M12 20v2 M4.93 4.93l1.41 1.41 M17.66 17.66l1.41 1.41 M2 12h2 M20 12h2 M4.93 19.07l1.41-1.41 M17.66 6.34l1.41-1.41',
        accent: 'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8z',
    },
    moon: { base: 'M20 14.5A8.5 8.5 0 0 1 9.5 4 8.5 8.5 0 1 0 20 14.5z', accent: 'M17.5 4v3 M16 5.5h3' },
};
type Theme = 'light' | 'dark';
function initialTheme(): Theme {
    if (typeof document === 'undefined') return 'light';
    return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light';
}
export function Glyph({ name }: { name: string }) {
    const glyph = paths[name] ?? paths.grid;
    return (
        <svg
            className="cc-icon"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
        >
            <path d={glyph.base} />
            {glyph.accent && <path className="cc-icon-accent" d={glyph.accent} />}
        </svg>
    );
}
export function allowsSection(role: string, section: string) {
    if (role === 'admin') return true;
    if (section === 'overview') return true;
    if (role === 'catalog') return ['catalog', 'knowledge', 'indexing', 'retrieval'].includes(section);
    if (role === 'publisher') return section === 'social';
    return (
        ['viewer', 'support'].includes(role) &&
        ['conversations', 'monitoring', 'usage', 'crm', 'analytics'].includes(section)
    );
}
export function hrefFor(section: string) {
    return [
        'tools',
        'crm',
        'automation',
        'analytics',
        'workspaces',
        'finance',
        'campaigns',
        'plugins',
        'workflows',
        'providers',
        'observability',
        'evaluations',
        'mcp',
        'audio',
        'payments',
        'booking',
        'retrieval',
    ].includes(section)
        ? '/admin/' + section
        : section === 'agents'
          ? '/admin/agents'
          : section === 'databases'
            ? '/admin/databases'
            : section === 'social'
              ? '/admin/social'
              : section === 'overview'
                ? '/admin'
                : '/admin?section=' + section;
}
export function Workspace({
    role,
    section,
    children,
    business = 'ChiChi workspace',
    gateways = [],
}: {
    role: string;
    section: string;
    children: ReactNode;
    business?: string;
    gateways?: string[];
}) {
    const [mobileOpen, setMobileOpen] = useState(false);
    const [collapsed, setCollapsed] = useState(false);
    const [theme, setTheme] = useState<Theme>(initialTheme);
    const mode = useUiMode(role);
    const simple = mode === 'simple';
    const navGroups = simple ? simpleGroups : groups;
    useEffect(() => {
        document.documentElement.dataset.theme = theme;
    }, [theme]);
    useEffect(() => {
        const toggle = () =>
            setTheme((current) => {
                const next = current === 'dark' ? 'light' : 'dark';
                try {
                    window.localStorage.setItem('cc-theme', next);
                } catch {}
                return next;
            });
        window.addEventListener('cc:toggle-theme', toggle);
        return () => window.removeEventListener('cc:toggle-theme', toggle);
    }, []);
    const toggleTheme = () => {
        const next = theme === 'dark' ? 'light' : 'dark';
        setTheme(next);
        try {
            window.localStorage.setItem('cc-theme', next);
        } catch {}
    };
    useEffect(() => {
        try {
            setCollapsed(window.localStorage.getItem('cc-sidebar-collapsed') === '1');
        } catch {}
    }, []);
    useEffect(() => {
        try {
            window.localStorage.setItem('cc-sidebar-collapsed', collapsed ? '1' : '0');
        } catch {}
    }, [collapsed]);
    useEffect(() => {
        if (!mobileOpen) return;
        const close = (e: KeyboardEvent) => {
            if (e.key === 'Escape') setMobileOpen(false);
        };
        window.addEventListener('keydown', close);
        return () => window.removeEventListener('keydown', close);
    }, [mobileOpen]);
    const can = (k: string) => allowsSection(role, k);
    const link = (key: string, icon: string, cls: string, label?: string, showCaption = true) =>
        can(key) && (
            <Link
                key={key}
                href={hrefFor(key)}
                className={cls + (section === key ? ' cc-active' : '')}
                aria-current={section === key ? 'page' : undefined}
                aria-label={label ?? titles[key]}
                title={label ?? titles[key]}
                onClick={() => setMobileOpen(false)}
            >
                <Glyph name={icon} />
                {label && showCaption && <span className="cc-caption">{label}</span>}
            </Link>
        );
    return (
        <div className={'cc-shell' + (collapsed ? ' cc-collapsed' : '')}>
            <a className="cc-skip" href="#cc-content">
                Skip navigation
            </a>
            {mobileOpen && (
                <button
                    type="button"
                    aria-label="Close navigation"
                    className="cc-overlay"
                    onClick={() => setMobileOpen(false)}
                />
            )}
            <aside className={'cc-sidebar' + (mobileOpen ? ' cc-open' : '')} id="cc-sidebar">
                <div className="cc-sidebar-head">
                    <Link href="/admin" className="cc-brand" onClick={() => setMobileOpen(false)}>
                        <span className="cc-brand-full" aria-hidden="true">
                            <BrandLogo variant="horizontal" tone="on-dark" decorative />
                        </span>
                        <span className="cc-brand-compact" aria-hidden="true">
                            <BrandLogo variant="symbol" tone="on-dark" small decorative />
                        </span>
                        {business && <small className="cc-brand-business">{business}</small>}
                    </Link>
                    <button
                        type="button"
                        className="cc-side-toggle cc-desktop-toggle"
                        aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
                        title={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
                        aria-expanded={!collapsed}
                        aria-controls="cc-sidebar"
                        onClick={() => setCollapsed((v) => !v)}
                    >
                        <Glyph name="panel" />
                    </button>
                </div>
                {role === 'admin' && (
                    <div className="cc-mode-box" role="group" aria-label="Interface mode">
                        <span className="cc-mode-label">Mode</span>
                        <div className="cc-mode-options">
                            <button
                                type="button"
                                className={'cc-mode-option' + (simple ? ' cc-active' : '')}
                                aria-pressed={simple}
                                onClick={() => setUiMode('simple')}
                            >
                                Simple
                            </button>
                            <button
                                type="button"
                                className={'cc-mode-option' + (mode === 'advanced' ? ' cc-active' : '')}
                                aria-pressed={mode === 'advanced'}
                                onClick={() => setUiMode('advanced')}
                            >
                                Advanced
                            </button>
                        </div>
                    </div>
                )}
                <nav aria-label="All sections">
                    {navGroups.map((g) => {
                        const items = g.items.filter(([k]) => (k === 'social' ? role === 'publisher' : can(k)));
                        return (
                            items.length > 0 && (
                                <div className="cc-nav-group" key={g.label}>
                                    <div className="cc-nav-label">{g.label}</div>
                                    {items.map(([k, l, i]) => link(k, i, 'cc-nav-link', l))}
                                </div>
                            )
                        );
                    })}
                    {simple && role === 'admin' && (
                        <div className="cc-nav-group">
                            <div className="cc-nav-label">Advanced</div>
                            <button
                                type="button"
                                className="cc-nav-link"
                                title="Advanced Administration"
                                onClick={() => {
                                    setUiMode('advanced');
                                    setMobileOpen(false);
                                }}
                            >
                                <Glyph name="settings" />
                                <span className="cc-caption">Advanced Administration</span>
                            </button>
                        </div>
                    )}
                </nav>
            </aside>
            <div className="cc-main">
                <header className="cc-topbar">
                    <button
                        type="button"
                        className="cc-icon-button cc-mobile-toggle"
                        aria-label="Open navigation"
                        title="Open navigation"
                        aria-expanded={mobileOpen}
                        aria-controls="cc-sidebar"
                        onClick={() => setMobileOpen(true)}
                    >
                        <Glyph name="panel" />
                    </button>
                    <Link
                        href="/admin"
                        className="cc-mobile-brand"
                        aria-label={(business || 'ChiChi') + ' dashboard'}
                        onClick={() => setMobileOpen(false)}
                    >
                        <BrandLogo variant="symbol" tone="auto" small decorative className="cc-mobile-brand-logo" />
                        <strong>ChiChi</strong>
                        <small>{business || 'Workspace'}</small>
                    </Link>
                    <nav className="cc-topbar-links" aria-label="Quick links">
                        {link('overview', 'grid', 'cc-tab', 'Dashboard')}
                        {link('conversations', 'chat', 'cc-tab', simple ? 'Inbox' : 'Conversations')}
                        {link('crm', 'building', 'cc-tab', simple ? 'Customers' : 'Contacts')}
                    </nav>
                    <div className="cc-topbar-right">
                        <div className="cc-avatars">
                            {gateways.slice(0, 3).map((g) => (
                                <span key={g} title={g}>
                                    {g.slice(0, 2).toUpperCase()}
                                </span>
                            ))}
                            {gateways.length > 3 && (
                                <span title={gateways.slice(3).join(', ')}>{gateways.length - 3}+</span>
                            )}
                        </div>
                        {link('gateways', 'plus', 'cc-tab cc-tab-add', simple ? 'Connect channel' : 'Add gateway')}
                        {role === 'admin' && (
                            <button
                                type="button"
                                className="cc-chip cc-mode-button"
                                aria-label={simple ? 'Switch to Advanced Mode' : 'Switch to Simple Mode'}
                                title={simple ? 'Switch to Advanced Mode' : 'Switch to Simple Mode'}
                                onClick={() => setUiMode(simple ? 'advanced' : 'simple')}
                            >
                                <Glyph name="panel" />
                                <span className="cc-caption">{simple ? 'Simple Mode' : 'Advanced Mode'}</span>
                            </button>
                        )}
                        <button
                            type="button"
                            className="cc-icon-button cc-theme-toggle"
                            aria-label={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
                            title={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
                            onClick={toggleTheme}
                        >
                            <Glyph name={theme === 'dark' ? 'sun' : 'moon'} />
                        </button>
                        <span className="cc-me" title={'Signed in as ' + roleLabel(role)} aria-hidden="true">
                            {role.slice(0, 1).toUpperCase()}
                        </span>
                        {link(
                            'monitoring',
                            'bell',
                            'cc-icon-button',
                            simple ? 'System status' : 'System monitoring',
                            false,
                        )}
                    </div>
                </header>
                <main id="cc-content" className="cc-content" tabIndex={-1}>
                    {children}
                </main>
            </div>
        </div>
    );
}
export function PageHead({
    title,
    description,
    children,
}: {
    title: string;
    description: string;
    children?: ReactNode;
}) {
    return (
        <div className="cc-page-head">
            <div>
                <h1>{title}</h1>
                <p>{description}</p>
            </div>
            {children}
        </div>
    );
}
export function Panel({ title, description, children }: { title: string; description?: string; children: ReactNode }) {
    return (
        <section className="cc-card">
            <h2>{title}</h2>
            {description && <p className="cc-hint">{description}</p>}
            {children}
        </section>
    );
}
export function Empty({ children }: { children: ReactNode }) {
    return <div className="cc-empty">{children}</div>;
}
export function Status({ value }: { value: string }) {
    const tone = ['sent', 'confirmed', 'enabled', 'published', 'success'].includes(value)
        ? 'good'
        : ['failed', 'delivery_rejected', 'unknown', 'delivery_unknown', 'invalid'].includes(value)
          ? 'bad'
          : ['pending', 'ready', 'sending', 'human_pending', 'queued'].includes(value)
            ? 'wait'
            : '';
    return <span className={'cc-pill ' + tone}>{value.replaceAll('_', ' ')}</span>;
}
export function Metric({
    label,
    value,
    note,
    progress,
}: {
    label: string;
    value: string | number;
    note: string;
    progress?: number;
}) {
    return (
        <div className="cc-stat">
            <span>{label}</span>
            <strong>{value}</strong>
            {progress !== undefined && (
                <div
                    className="cc-meter"
                    role="progressbar"
                    aria-label={label}
                    aria-valuenow={Math.round(progress)}
                    aria-valuemin={0}
                    aria-valuemax={100}
                >
                    <i style={{ width: Math.max(0, Math.min(100, progress)) + '%' }} />
                </div>
            )}
            <small>{note}</small>
        </div>
    );
}
