export type ErrorExplanation = {
    title: string;
    detail: string;
    next: string;
};

export function describeError(message?: string): ErrorExplanation {
    const text = (message ?? '').toLowerCase();
    if (
        text.includes('ai service') ||
        text.includes('api key') ||
        text.includes('401') ||
        text.includes('authentication') ||
        text.includes('unauthorized') ||
        text.includes('access key')
    ) {
        return {
            title: "We couldn't connect to your AI service.",
            detail: 'Your access key may be incorrect or expired, or no AI service has been connected yet.',
            next: 'Check your connection details and test again, or complete the AI service step.',
        };
    }
    if (text.includes('allowlist') || text.includes('test sender') || text.includes('test customer')) {
        return {
            title: 'Add a test customer first.',
            detail: 'At least one approved test customer is needed before turning on a connection.',
            next: 'Add a phone number, account ID or email address under Test customers and save again.',
        };
    }
    if (
        text.includes('paused') ||
        text.includes('verification required') ||
        text.includes('does not provide') ||
        text.includes('cannot be verified')
    ) {
        return {
            title: 'This channel needs a quick check.',
            detail: 'This connection is paused or cannot be checked automatically from ChiChi.',
            next: 'Follow the channel setup guidance and confirm it with a test message from an approved customer.',
        };
    }
    if (text.includes('timeout') || text.includes('timed out') || text.includes('did not respond')) {
        return {
            title: "Your messaging service didn't respond.",
            detail: 'The external service may be offline, still starting, or unreachable from this server.',
            next: 'Check that the service is running, then test the connection again.',
        };
    }
    if (
        text.includes('rejected') ||
        text.includes('username or password') ||
        text.includes('bot token') ||
        text.includes('gowa') ||
        text.includes('gramrift') ||
        text.includes('telegram') ||
        text.includes('messaging service') ||
        text.includes('credentials')
    ) {
        return {
            title: 'Your messaging connection needs attention.',
            detail: 'The messaging service did not accept the connection details.',
            next: 'Check the connection details and test again. If it still fails, ask a technical administrator to check the service.',
        };
    }
    if (text.includes('live messaging') || text.includes('live processing')) {
        return {
            title: 'Live customer messaging is on.',
            detail: 'Connection changes are limited while live customer messaging is active.',
            next: 'Ask a technical administrator to turn off live customer messaging before changing connections.',
        };
    }
    if (text.includes('document')) {
        return {
            title: "The document couldn't be saved.",
            detail: 'Check the document title, file type or pasted text and try again.',
            next: 'Choose a supported file under 8 MB or paste plain text, then try again.',
        };
    }
    if (text.includes('index') || text.includes('chunk') || text.includes('embedding')) {
        return {
            title: "Your document isn't ready yet.",
            detail: "We're still preparing its information for your assistant, or a preparation service is not configured.",
            next: 'Wait for preparation to finish or ask a technical administrator to check the document preparation settings, then try again.',
        };
    }
    if (text.includes('rate limit') || text.includes('429')) {
        return {
            title: 'The service is busy right now.',
            detail: 'Too many requests were sent in a short time.',
            next: 'Wait a moment and try again.',
        };
    }
    if (
        text.includes('revision') ||
        text.includes('stale') ||
        text.includes('409') ||
        text.includes('changed in another')
    ) {
        return {
            title: 'This configuration changed in another window.',
            detail: 'Another person or tab saved a newer version.',
            next: 'Reload the page to see the latest version, then make your change again.',
        };
    }
    if (text.includes('busy')) {
        return {
            title: 'Another operation is in progress.',
            detail: 'A previous save or action is still finishing.',
            next: 'Wait a moment and try again.',
        };
    }
    if (
        text.includes('permission') ||
        text.includes('access denied') ||
        text.includes('forbidden') ||
        text.includes('403')
    ) {
        return {
            title: "You don't have permission to do that.",
            detail: 'Your account role does not allow this action.',
            next: 'Ask a workspace administrator if you need access.',
        };
    }
    if (text.includes('messaging channel') || text.includes('available channel')) {
        return {
            title: 'Choose an available channel.',
            detail: 'The selected messaging channel is not connected for this workspace.',
            next: 'Choose another channel or All channels, then save again.',
        };
    }
    if (text.includes('support employee') || text.includes('enabled support')) {
        return {
            title: 'Choose a support team member.',
            detail: 'The selected employee is not available for conversation assignment.',
            next: 'Add or enable a support employee in Team & Permissions, or choose another action.',
        };
    }
    if (text.includes('available ai assistant')) {
        return {
            title: 'Choose an available assistant.',
            detail: 'The selected assistant is not available for this automation.',
            next: 'Choose another assistant or All channels, then save again.',
        };
    }
    if (text.includes('conversation unavailable')) {
        return {
            title: 'This conversation is no longer available.',
            detail: 'The customer conversation could not be found.',
            next: 'Reload the page and try again.',
        };
    }
    if (text.includes('gateway') || text.includes('webhook') || text.includes('delivery')) {
        return {
            title: 'The messaging connection needs attention.',
            detail: 'The external messaging service did not confirm the request or the configuration is incomplete.',
            next: 'Review the connection details and test the connection again.',
        };
    }
    if (text.includes('not found') || text.includes('404')) {
        return {
            title: "We couldn't find that item.",
            detail: 'It may have been removed or is no longer available.',
            next: 'Reload the page and try again.',
        };
    }
    if (text.includes('invalid') || text.includes('required') || text.includes('422') || text.includes('missing')) {
        return {
            title: 'Some details need attention.',
            detail: 'One or more fields are missing or invalid.',
            next: 'Review the information you entered and try again.',
        };
    }
    return {
        title: 'Something went wrong.',
        detail: 'The operation could not be completed.',
        next: 'Check your settings and try again. If the problem continues, ask a technical administrator to review the logs.',
    };
}

export function friendlyError(message?: string): string {
    const explanation = describeError(message);
    return [explanation.title, explanation.detail, explanation.next].join(' ');
}
