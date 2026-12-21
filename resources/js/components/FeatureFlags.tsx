import { useForm } from '@inertiajs/react';
import { useEffect } from 'react';
import { Panel } from './Workspace';

export type FeatureFlag = {
    key: string;
    label: string;
    description: string;
    group: string;
    enabled: boolean;
    env_default: boolean;
    overridden: boolean;
    source: string;
    requires?: string[];
    setup?: string;
};

type Props = {
    flags: FeatureFlag[];
    revision: string;
    locked: boolean;
    saved?: string;
    error?: string;
};

const valuesFor = (flags: FeatureFlag[]) => Object.fromEntries(flags.map((f) => [f.key, f.enabled]));

export default function FeatureFlags({ flags, revision, locked, saved, error }: Props) {
    const form = useForm<{ flags: Record<string, boolean>; revision: string }>({
        flags: valuesFor(flags),
        revision,
    });
    useEffect(() => {
        form.setData({ flags: valuesFor(flags), revision });
    }, [flags, revision]);
    if (!flags.length) return null;

    const labels = Object.fromEntries(flags.map((f) => [f.key, f.label]));
    const values = form.data.flags;
    const valueOf = (key: string) => values[key] ?? flags.find((f) => f.key === key)?.enabled ?? false;
    const dirty = flags.some((f) => valueOf(f.key) !== f.enabled);
    const canReset = flags.some((f) => valueOf(f.key) !== f.env_default);
    const hasConflict = flags.some((f) => valueOf(f.key) && (f.requires ?? []).some((key) => !valueOf(key)));
    const groups: { label: string; items: FeatureFlag[] }[] = [];
    for (const flag of flags) {
        let group = groups.find((g) => g.label === flag.group);
        if (!group) {
            group = { label: flag.group, items: [] };
            groups.push(group);
        }
        group.items.push(flag);
    }
    const reset = () => form.setData({ flags: Object.fromEntries(flags.map((f) => [f.key, f.env_default])), revision });

    return (
        <Panel
            title="Feature flags"
            description="Toggle optional modules without editing .env or restarting. Only values that differ from .env defaults are stored as encrypted dashboard overrides."
        >
            {locked && (
                <div className="cc-notice">
                    Feature flags are locked by <code>CHICHI_FEATURE_FLAGS_LOCKED=true</code> in .env. Toggle controls
                    are read-only.
                </div>
            )}
            {saved && saved !== 'ok' && (
                <div role="alert" className="cc-notice error">
                    {error || 'Feature flags could not be saved.'}
                </div>
            )}
            {saved === 'ok' && (
                <div role="status" className="cc-notice">
                    Feature flags saved. Changes apply immediately.
                </div>
            )}
            {hasConflict && (
                <div role="alert" className="cc-notice error">
                    Enable the required flags first; dependent flags cannot be enabled alone.
                </div>
            )}
            <form
                onSubmit={(e) => {
                    e.preventDefault();
                    form.post('/admin/features', { preserveScroll: true });
                }}
            >
                {groups.map((group) => (
                    <div className="cc-flag-group" key={group.label}>
                        <h3>{group.label}</h3>
                        {group.items.map((flag) => {
                            const checked = valueOf(flag.key);
                            const missing = (flag.requires ?? []).filter((key) => !valueOf(key));
                            return (
                                <div className="cc-flag" key={flag.key}>
                                    <div className="cc-flag-main">
                                        <div className="cc-flag-title">
                                            <strong>{flag.label}</strong>
                                            <code>{flag.key}</code>
                                            <span className="cc-pill">
                                                {flag.overridden ? 'Dashboard' : 'ENV default'}
                                            </span>
                                        </div>
                                        <p className="cc-flag-note">{flag.description}</p>
                                        {!!flag.requires?.length && (
                                            <p className="cc-flag-note">
                                                Requires: {flag.requires.map((key) => labels[key] ?? key).join(', ')}
                                            </p>
                                        )}
                                        {flag.setup && <p className="cc-flag-note">{flag.setup}</p>}
                                        {!!missing.length && checked && (
                                            <p className="cc-flag-warn" role="alert">
                                                Enable {missing.map((key) => labels[key] ?? key).join(', ')} first.
                                            </p>
                                        )}
                                    </div>
                                    <input
                                        className="cc-switch"
                                        type="checkbox"
                                        role="switch"
                                        checked={checked}
                                        disabled={locked || form.processing}
                                        onChange={(e) =>
                                            form.setData('flags', { ...values, [flag.key]: e.target.checked })
                                        }
                                        aria-label={flag.label}
                                    />
                                </div>
                            );
                        })}
                    </div>
                ))}
                {!locked && (
                    <div className="cc-flag-actions">
                        <button className="cc-btn" disabled={form.processing || !dirty || hasConflict}>
                            {form.processing ? 'Saving…' : 'Save feature flags'}
                        </button>
                        <button
                            type="button"
                            className="cc-btn secondary"
                            disabled={form.processing || !canReset}
                            onClick={reset}
                        >
                            Reset to .env defaults
                        </button>
                        <span className="cc-hint" style={{ marginBottom: 0 }}>
                            {dirty ? 'Unsaved changes' : 'All values match saved configuration'}
                        </span>
                    </div>
                )}
            </form>
        </Panel>
    );
}
