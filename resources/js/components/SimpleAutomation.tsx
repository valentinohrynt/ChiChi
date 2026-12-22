import { router } from '@inertiajs/react';
import { useState } from 'react';
import ErrorNotice from './ErrorNotice';
import { setUiMode } from '../lib/uiMode';
import { channelName } from '../lib/labels';
import { PageHead, Panel } from './Workspace';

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
    nodes?: unknown[];
};
type Entry = { id: string; revision: string; rule: Rule; enabled: boolean };

type Props = {
    rules: Entry[];
    gateways: string[];
    agents: { id: string; name: string }[];
    owners?: { username: string }[];
    result?: string;
    error?: string;
};

const templates = [
    {
        id: 'label',
        label: 'Add a label to conversations',
        description: 'Add a label when a customer sends a message.',
    },
    { id: 'stage', label: 'Update customer stage', description: 'Move customers to a stage when they message you.' },
    {
        id: 'assign_agent',
        label: 'Assign an assistant',
        description: 'Use a specific assistant for matching conversations.',
    },
    {
        id: 'assign_operator',
        label: 'Assign conversations to an employee',
        description: 'Assign new conversations to a support employee.',
    },
    { id: 'hold', label: 'Pause for a team member', description: 'Pause the assistant and wait for a team member.' },
] as const;

const stageLabels: Record<string, string> = {
    new: 'New',
    lead: 'Lead',
    qualified: 'Qualified',
    customer: 'Customer',
    closed: 'Closed',
};

function describeRule(rule: Rule) {
    const trigger =
        rule.trigger === 'incoming'
            ? 'When a customer sends a message'
            : rule.trigger === 'delivered'
              ? 'After a reply is delivered'
              : rule.trigger === 'daily'
                ? 'Daily on a schedule'
                : 'On a custom schedule';
    const steps = (rule.steps ?? []).map((s) => {
        switch (s.action) {
            case 'add_label':
                return 'add label "' + s.value + '"';
            case 'remove_label':
                return 'remove label "' + s.value + '"';
            case 'set_stage':
                return 'move customer to ' + (stageLabels[s.value] ?? s.value);
            case 'assign_operator':
                return 'assign to employee ' + s.value;
            case 'assign_agent':
                return 'use assistant ' + s.value;
            case 'hold':
                return 'pause for a team member';
            case 'external_approval':
                return 'request approval for an outside action';
            default:
                return s.action.replaceAll('_', ' ');
        }
    });
    return (
        trigger + (rule.gateway ? ' on ' + channelName(rule.gateway) : '') + ' → ' + (steps.join(', ') || 'no action')
    );
}

export default function SimpleAutomation({ rules, gateways, agents, owners = [], result, error: serverError }: Props) {
    const [template, setTemplate] = useState<string>('label');
    const [name, setName] = useState('');
    const [gateway, setGateway] = useState('');
    const [value, setValue] = useState('');
    const [enabled, setEnabled] = useState(true);
    const [error, setError] = useState('');
    const [busy, setBusy] = useState(false);

    const selectedTemplate = templates.find((t) => t.id === template) ?? templates[0];

    function submit() {
        setError('');
        if (!name.trim()) {
            setError('Give this automation a name.');
            return;
        }
        const steps: Step[] =
            template === 'hold'
                ? [{ action: 'hold', value: '' }]
                : template === 'label'
                  ? [{ action: 'add_label', value: value.trim() }]
                  : template === 'stage'
                    ? [{ action: 'set_stage', value }]
                    : template === 'assign_agent'
                      ? [{ action: 'assign_agent', value }]
                      : [{ action: 'assign_operator', value }];
        if (template !== 'hold' && !steps[0].value) {
            setError('Choose or enter what this automation should do.');
            return;
        }
        const slug = name
            .toLowerCase()
            .replace(/[^a-z0-9]+/g, '_')
            .replace(/^_+|_+$/g, '')
            .slice(0, 30);
        const id = ('rule_' + (slug || 'automation') + '_' + Math.random().toString(36).slice(2, 6)).slice(0, 48);
        const rule: Rule = {
            id,
            name: name.trim(),
            enabled,
            trigger: 'incoming',
            gateway,
            media: '',
            stage: '',
            label: '',
            steps,
        };
        setBusy(true);
        router.post(
            '/admin/automation',
            { revision: '', snapshot: JSON.stringify(rule) },
            {
                preserveScroll: true,
                onFinish: () => setBusy(false),
                onSuccess: () => {
                    setName('');
                    setValue('');
                },
            },
        );
    }

    function toggle(entry: Entry) {
        setBusy(true);
        router.post(
            '/admin/automation',
            { revision: entry.revision, snapshot: JSON.stringify({ ...entry.rule, enabled: !entry.rule.enabled }) },
            { preserveScroll: true, onFinish: () => setBusy(false) },
        );
    }

    return (
        <>
            <PageHead
                title="Automation"
                description="Set up simple automatic actions for common tasks without editing technical workflows. Advanced automation remains available in Advanced Mode."
            ></PageHead>
            {result === 'saved' && (
                <div role="status" className="cc-notice">
                    Automation saved.
                </div>
            )}
            {result === 'failed' && <ErrorNotice message={serverError} title="We couldn't save this automation." />}
            <Panel
                title="Create an automation"
                description="Choose a common business template and describe when it should run."
            >
                <div className="cc-grid">
                    <label className="cc-field">
                        What should happen?
                        <select
                            value={template}
                            onChange={(e) => {
                                setTemplate(e.target.value);
                                setValue('');
                            }}
                        >
                            {templates.map((t) => (
                                <option key={t.id} value={t.id}>
                                    {t.label}
                                </option>
                            ))}
                        </select>
                    </label>
                    <label className="cc-field">
                        Automation name
                        <input
                            value={name}
                            onChange={(e) => setName(e.target.value)}
                            maxLength={100}
                            placeholder="e.g. Label new customers"
                        />
                    </label>
                </div>
                <p className="cc-hint">{selectedTemplate.description}</p>
                <div className="cc-grid">
                    <label className="cc-field">
                        Channel
                        <select value={gateway} onChange={(e) => setGateway(e.target.value)}>
                            <option value="">All channels</option>
                            {gateways.map((g) => (
                                <option key={g} value={g}>
                                    {channelName(g)}
                                </option>
                            ))}
                        </select>
                    </label>
                    {template === 'label' && (
                        <label className="cc-field">
                            Label to add
                            <input
                                value={value}
                                onChange={(e) => setValue(e.target.value)}
                                maxLength={64}
                                placeholder="e.g. new-customer"
                            />
                        </label>
                    )}
                    {template === 'stage' && (
                        <label className="cc-field">
                            Move to stage
                            <select value={value} onChange={(e) => setValue(e.target.value)}>
                                <option value="">Choose a stage</option>
                                {Object.entries(stageLabels).map(([key, label]) => (
                                    <option key={key} value={key}>
                                        {label}
                                    </option>
                                ))}
                            </select>
                        </label>
                    )}
                    {template === 'assign_agent' && (
                        <label className="cc-field">
                            Assistant
                            <select value={value} onChange={(e) => setValue(e.target.value)}>
                                <option value="">Choose an assistant</option>
                                {agents.map((a) => (
                                    <option key={a.id} value={a.id}>
                                        {a.name}
                                    </option>
                                ))}
                            </select>
                        </label>
                    )}
                    {template === 'assign_operator' && (
                        <label className="cc-field">
                            Employee
                            <select value={value} onChange={(e) => setValue(e.target.value)}>
                                <option value="">Choose an employee</option>
                                {owners.length === 0 && (
                                    <option value="">No support employees yet — add them in Team & Permissions</option>
                                )}
                                {owners.map((o) => (
                                    <option key={o.username} value={o.username}>
                                        {o.username}
                                    </option>
                                ))}
                            </select>
                        </label>
                    )}
                </div>
                <label className="cc-check">
                    <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
                    <span>Turn on this automation after saving</span>
                </label>
                {error && (
                    <ErrorNotice
                        title="Check the automation details."
                        detail={error}
                        next="Choose what the automation should do and save it again."
                    />
                )}
                <div className="cc-actions">
                    <button type="button" className="cc-btn" disabled={busy} onClick={submit}>
                        {busy ? 'Saving…' : 'Save automation'}
                    </button>
                </div>
            </Panel>
            <Panel
                title="Your automations"
                description="These automations run automatically for matching conversations."
            >
                {rules.length === 0 ? (
                    <div className="cc-empty">
                        <strong>You don't have any automations running yet.</strong>
                        <p>Use an automation template above to handle repetitive tasks.</p>
                    </div>
                ) : (
                    <div className="cc-inbox-list">
                        {rules.map((entry) => (
                            <div className="cc-inbox-row" key={entry.id}>
                                <div className="cc-inbox-main">
                                    <strong>{entry.rule.name}</strong>
                                    <span>{describeRule(entry.rule)}</span>
                                </div>
                                <span className={'cc-pill ' + (entry.rule.enabled ? 'good' : 'wait')}>
                                    {entry.rule.enabled ? 'Active' : 'Paused'}
                                </span>
                                <button
                                    type="button"
                                    className="cc-btn secondary"
                                    disabled={busy}
                                    onClick={() => toggle(entry)}
                                >
                                    {entry.rule.enabled ? 'Pause' : 'Resume'}
                                </button>
                            </div>
                        ))}
                    </div>
                )}
            </Panel>
            <details className="cc-details">
                <summary>Advanced automation settings</summary>
                <p className="cc-hint">
                    For technical administrators. Branching workflows and full automation rules remain available in
                    Advanced Mode.
                </p>
                <button type="button" className="cc-btn secondary" onClick={() => setUiMode('advanced')}>
                    Open Advanced Mode
                </button>
            </details>
        </>
    );
}
