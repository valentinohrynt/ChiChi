import { useForm } from '@inertiajs/react';
import { useEffect } from 'react';
import ErrorNotice from './ErrorNotice';
import { PageHead, Panel } from './Workspace';

type Profile = { name: string; category: string; description: string; language: string; timezone: string };

export default function SimpleBusinessProfile({
    profile,
    revision,
    error,
}: {
    profile: Profile;
    revision: string;
    error?: string;
}) {
    const form = useForm<Profile & { revision: string }>({
        name: profile.name || '',
        category: profile.category || '',
        description: profile.description || '',
        language: profile.language || 'en',
        timezone: profile.timezone || 'UTC',
        revision,
    });
    useEffect(() => {
        form.setData({
            name: profile.name || '',
            category: profile.category || '',
            description: profile.description || '',
            language: profile.language || 'en',
            timezone: profile.timezone || 'UTC',
            revision,
        });
    }, [profile, revision]);

    return (
        <>
            <PageHead
                title="Business Profile"
                description="Tell your assistant who you are and how to describe your business to customers."
            />
            <Panel
                title="About your business"
                description="This information helps your assistant answer customers accurately. You can update it anytime."
            >
                {error && <ErrorNotice message={error} title="We couldn't save your business profile." />}
                <form
                    onSubmit={(e) => {
                        e.preventDefault();
                        form.post('/admin/business-profile', { preserveScroll: true });
                    }}
                >
                    <div className="cc-grid">
                        <label className="cc-field">
                            Business name
                            <input
                                value={form.data.name}
                                onChange={(e) => form.setData('name', e.target.value)}
                                required
                                maxLength={255}
                            />
                        </label>
                        <label className="cc-field">
                            Business type
                            <input
                                value={form.data.category}
                                onChange={(e) => form.setData('category', e.target.value)}
                                maxLength={120}
                                placeholder="Retail shop, restaurant, clinic, professional services…"
                            />
                        </label>
                    </div>
                    <label className="cc-field">
                        What does your business offer?
                        <textarea
                            rows={4}
                            value={form.data.description}
                            onChange={(e) => form.setData('description', e.target.value)}
                            maxLength={2000}
                            placeholder="Describe your products, services, customers and anything your assistant should know."
                        />
                    </label>
                    <div className="cc-grid">
                        <label className="cc-field">
                            Primary language
                            <select
                                value={form.data.language}
                                onChange={(e) => form.setData('language', e.target.value)}
                            >
                                <option value="en">English</option>
                                <option value="id">Bahasa Indonesia</option>
                                <option value="ms">Bahasa Melayu</option>
                                <option value="es">Español</option>
                                <option value="ar">العربية</option>
                            </select>
                        </label>
                        <label className="cc-field">
                            Business timezone
                            <input
                                value={form.data.timezone}
                                onChange={(e) => form.setData('timezone', e.target.value)}
                                placeholder="UTC, Asia/Jakarta, Asia/Singapore…"
                                maxLength={64}
                            />
                        </label>
                    </div>
                    <div className="cc-actions">
                        <button className="cc-btn" disabled={form.processing}>
                            {form.processing ? 'Saving…' : 'Save business profile'}
                        </button>
                    </div>
                </form>
            </Panel>
        </>
    );
}
