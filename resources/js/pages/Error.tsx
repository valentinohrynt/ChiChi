import { BrandLogo } from '../components/Brand';

interface Props {
    error: {
        status: number;
        message: string;
    };
}

export default function Error({ error }: Props) {
    const title =
        error.status === 404 ? 'Page not found' : error.status === 403 ? 'Access denied' : 'Something went wrong';
    return (
        <main className="cc-error-page">
            <div className="cc-error-card">
                <div className="cc-error-brand">
                    <BrandLogo variant="stacked" />
                </div>
                <p className="cc-error-code">{error.status}</p>
                <h1>{title}</h1>
                <p>{error.message}</p>
                <a className="cc-btn secondary" href="/admin">
                    Back to ChiChi
                </a>
            </div>
        </main>
    );
}
