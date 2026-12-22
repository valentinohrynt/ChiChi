import { Head } from '@inertiajs/react';
import { BrandLogo } from '../components/Brand';

export default function Welcome() {
    return (
        <main className="cc-welcome">
            <Head title="ChiChi · Setup" />
            <div className="cc-welcome-card">
                <div className="cc-welcome-brand">
                    <BrandLogo variant="stacked" />
                </div>
                <p className="cc-welcome-tagline">Connect conversations. Simplify workflows.</p>
                <h1>Welcome to ChiChi</h1>
                <p className="cc-welcome-lead">Configure the administrator before opening the workspace.</p>
                <section className="cc-card">
                    <h2>Initial setup</h2>
                    <p className="cc-hint">
                        Edit <code>.env</code> in the same directory as the executable. Set a unique username and
                        password of at least 16 characters, then restart ChiChi.
                    </p>
                    <pre className="cc-codeblock">
                        {'CHICHI_ADMIN_USERNAME=admin\nCHICHI_ADMIN_PASSWORD=YOUR_STRONG_PASSWORD'}
                    </pre>
                    <div className="cc-actions">
                        <a className="cc-btn" href="/admin">
                            Open workspace
                        </a>
                        <a className="cc-btn secondary" href="/up">
                            Health check
                        </a>
                    </div>
                </section>
                <p className="cc-welcome-foot">Self-hosted messaging integration platform · Secure APIs and webhooks</p>
            </div>
        </main>
    );
}
