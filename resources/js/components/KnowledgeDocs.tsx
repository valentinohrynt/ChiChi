import { router } from '@inertiajs/react';
import { useState } from 'react';
import ErrorNotice from './ErrorNotice';

type Doc = { id: string; title: string; chunk_count?: number | null };
type Props = {
    documents: Doc[];
    indexProgress?: Record<string, number>;
    embeddingReady?: boolean;
    returnTo?: 'knowledge' | 'onboarding' | 'agents';
    title?: string;
    description?: string;
};

const categories = [
    'About the business',
    'Products and services',
    'Pricing',
    'Policies',
    'Frequently asked questions',
    'Other',
];

export default function KnowledgeDocs({
    documents,
    indexProgress = {},
    embeddingReady = false,
    returnTo = 'knowledge',
    title = 'Documents',
    description = 'Upload PDF, Word, Markdown or text files. Your assistant can use a document after it has been prepared.',
}: Props) {
    const [category, setCategory] = useState(categories[0]);
    const [docTitle, setDocTitle] = useState('');
    const [body, setBody] = useState('');
    const [file, setFile] = useState<File | null>(null);
    const [error, setError] = useState('');
    const [busy, setBusy] = useState(false);

    function upload() {
        setError('');
        if (!docTitle.trim() || (!file && !body.trim())) {
            setError('Enter a title and choose a file or paste text.');
            return;
        }
        if (file && file.size > 8 * 1024 * 1024) {
            setError('The file is larger than 8 MB. Choose a smaller file.');
            return;
        }
        setBusy(true);
        const finish = () => setBusy(false);
        const post = (data: string) =>
            router.post(
                '/admin/agents/documents',
                {
                    action: 'upload',
                    title: category + ' — ' + docTitle.trim(),
                    text: body,
                    filename: file?.name ?? '',
                    data,
                    return: returnTo === 'agents' ? '' : returnTo,
                },
                {
                    preserveScroll: true,
                    onSuccess: () => {
                        setDocTitle('');
                        setBody('');
                        setFile(null);
                    },
                    onFinish: finish,
                },
            );
        if (!file) {
            post('');
            return;
        }
        file.arrayBuffer()
            .then((buffer) => {
                const bytes = new Uint8Array(buffer);
                let data = '';
                for (let i = 0; i < bytes.length; i += 8192)
                    data += String.fromCharCode(...bytes.subarray(i, i + 8192));
                post(btoa(data));
            })
            .catch(() => {
                setError('Unable to read file.');
                setBusy(false);
            });
    }

    const ready = (doc: Doc) =>
        doc.chunk_count != null && (indexProgress[doc.id] ?? 0) >= doc.chunk_count && doc.chunk_count > 0;
    const canPrepare = (doc: Doc) => doc.chunk_count != null && (indexProgress[doc.id] ?? 0) < doc.chunk_count;
    const progressFor = (doc: Doc) => indexProgress[doc.id] ?? 0;
    const statusFor = (doc: Doc) => {
        if (ready(doc)) return 'Ready for your assistant';
        if (embeddingReady && progressFor(doc) > 0 && doc.chunk_count != null)
            return `Preparing — ${progressFor(doc)} of ${doc.chunk_count} sections`;
        return 'Uploaded — not prepared yet';
    };

    return (
        <section className="cc-card">
            <h2>{title}</h2>
            <p className="cc-hint">{description}</p>
            {!embeddingReady && (
                <div className="cc-notice">
                    Document preparation is not available yet. A technical administrator needs to enable document search
                    in Advanced Mode. You can still upload documents and add business information now.
                </div>
            )}
            <div className="cc-grid">
                <label className="cc-field">
                    Category
                    <select value={category} onChange={(e) => setCategory(e.target.value)}>
                        {categories.map((c) => (
                            <option key={c}>{c}</option>
                        ))}
                    </select>
                </label>
                <label className="cc-field">
                    Document title
                    <input value={docTitle} onChange={(e) => setDocTitle(e.target.value)} maxLength={140} />
                </label>
            </div>
            <div className="cc-grid">
                <label className="cc-field">
                    Upload file (PDF, Word, Markdown, text)
                    <input
                        type="file"
                        accept=".txt,.md,.docx,.pdf"
                        onChange={(e) => setFile(e.target.files?.[0] ?? null)}
                    />
                </label>
                <label className="cc-field">
                    Or paste information
                    <textarea
                        rows={4}
                        value={body}
                        onChange={(e) => setBody(e.target.value)}
                        disabled={!!file}
                        placeholder="Paste business information, policies or FAQs here."
                    />
                </label>
            </div>
            {error && (
                <ErrorNotice
                    title="The document could not be added."
                    detail={error}
                    next="Check the title and file, then try again."
                />
            )}
            <div className="cc-actions">
                <button type="button" className="cc-btn" disabled={busy} onClick={upload}>
                    {busy ? 'Adding…' : 'Add document'}
                </button>
            </div>
            <h3>Uploaded documents</h3>
            {documents.length === 0 ? (
                <div className="cc-empty">
                    <strong>Your assistant doesn't have any business documents yet.</strong>
                    <p>Add information about your business, policies, products and frequently asked questions above.</p>
                </div>
            ) : (
                <div className="cc-inbox-list">
                    {documents.map((doc) => (
                        <div className="cc-inbox-row" key={doc.id}>
                            <div className="cc-inbox-main">
                                <strong>{doc.title}</strong>
                                <span>{statusFor(doc)}</span>
                            </div>
                            <div className="cc-actions" style={{ marginTop: 0 }}>
                                {canPrepare(doc) && (
                                    <button
                                        type="button"
                                        className="cc-btn secondary"
                                        disabled={busy || !embeddingReady}
                                        title={
                                            embeddingReady
                                                ? undefined
                                                : 'A technical administrator must enable document preparation first.'
                                        }
                                        onClick={() => {
                                            setBusy(true);
                                            router.post(
                                                '/admin/agents/documents',
                                                {
                                                    action: 'index',
                                                    id: doc.id,
                                                    return: returnTo === 'agents' ? '' : returnTo,
                                                },
                                                { preserveScroll: true, onFinish: () => setBusy(false) },
                                            );
                                        }}
                                    >
                                        Prepare for assistant
                                    </button>
                                )}
                                {ready(doc) ? (
                                    <span className="cc-pill good">Ready</span>
                                ) : (
                                    <span className="cc-pill wait">
                                        {embeddingReady && progressFor(doc) > 0 ? 'Preparing' : 'Not prepared'}
                                    </span>
                                )}
                            </div>
                        </div>
                    ))}
                </div>
            )}
        </section>
    );
}
