import { useSyncExternalStore } from 'react';

export type UiMode = 'simple' | 'advanced';

const STORAGE_KEY = 'cc-ui-mode';
const listeners = new Set<() => void>();

function readInitial(): UiMode {
    if (typeof window === 'undefined') return 'simple';
    try {
        return window.localStorage.getItem(STORAGE_KEY) === 'advanced' ? 'advanced' : 'simple';
    } catch {
        return 'simple';
    }
}

let current: UiMode = readInitial();

export function getUiMode(): UiMode {
    return current;
}

export function setUiMode(mode: UiMode) {
    current = mode;
    try {
        window.localStorage.setItem(STORAGE_KEY, mode);
    } catch {}
    for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
    listeners.add(listener);
    return () => {
        listeners.delete(listener);
    };
}

// Simple Mode is always the effective mode for non-admin roles. The stored
// preference is a presentation preference, never an authorization mechanism.
export function useUiMode(role: string): UiMode {
    const stored = useSyncExternalStore(subscribe, getUiMode, () => 'simple' as UiMode);
    return role === 'admin' ? stored : 'simple';
}
