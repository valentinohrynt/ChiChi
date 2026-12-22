const icons: Record<string, string> = {
    whatsapp: '/brand/channels/whatsapp.svg',
    gowa: '/brand/channels/whatsapp.svg',
    instagram: '/brand/channels/instagram.svg',
    gramrift: '/brand/channels/instagram.svg',
    telegram: '/brand/channels/telegram.svg',
    email: '/brand/channels/email.svg',
    webchat: '/brand/channels/webchat.svg',
    website: '/brand/channels/webchat.svg',
};

export function channelKind(value?: string) {
    const v = (value ?? '').toLowerCase();
    if (v === 'gowa' || v === 'whatsapp') return 'whatsapp';
    if (v === 'gramrift' || v === 'instagram') return 'instagram';
    if (v === 'telegram') return 'telegram';
    if (v === 'email') return 'email';
    if (v === 'webchat' || v === 'website') return 'webchat';
    return 'generic';
}

const titles: Record<string, string> = {
    whatsapp: 'WhatsApp',
    instagram: 'Instagram',
    telegram: 'Telegram',
    email: 'Email',
    webchat: 'Website chat',
    generic: 'Messaging',
};

export function channelTitle(value?: string): string {
    return titles[channelKind(value)];
}

export default function ChannelLogo({ type, size = 'md' }: { type?: string; size?: 'sm' | 'md' }) {
    const kind = channelKind(type);
    const src = icons[kind] ?? icons.webchat;
    return (
        <span className={'cc-channel-logo' + (size === 'sm' ? ' cc-channel-logo-sm' : '')} aria-hidden="true">
            <img src={src} alt="" width={size === 'sm' ? 36 : 44} height={size === 'sm' ? 36 : 44} />
        </span>
    );
}
