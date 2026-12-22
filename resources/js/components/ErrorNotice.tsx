import type { ReactNode } from 'react';
import { describeError } from '../lib/errors';

export default function ErrorNotice({
    message,
    title,
    detail,
    next,
    action,
}: {
    message?: string;
    title?: string;
    detail?: string;
    next?: string;
    action?: ReactNode;
}) {
    const explanation = describeError(message);
    const shownDetail = detail ?? explanation.detail;
    const shownNext = next ?? explanation.next;
    return (
        <div role="alert" className="cc-notice error cc-error-notice">
            <strong>{title ?? explanation.title}</strong>
            {shownDetail && <p>{shownDetail}</p>}
            {shownNext && (
                <p>
                    <strong>What to do next:</strong> {shownNext}
                </p>
            )}
            {action && <div className="cc-actions">{action}</div>}
        </div>
    );
}
