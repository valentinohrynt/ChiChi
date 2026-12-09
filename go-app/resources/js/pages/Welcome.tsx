import { Head } from '@inertiajs/react';

const modules = [
    ['Gateway connections','Signed webhook verification and normalized message contracts'],
    ['Conversation engine','AI routing, memory and typed business tools'],
    ['Unified inbox','Operator workspace and confirmed delivery states'],
    ['Business catalog','Published products, knowledge and vector retrieval'],
    ['Runtime','Durable jobs, database migration and packaging'],
] as const;

export default function Welcome() {
    return (
        <main className="mx-auto max-w-5xl px-6 py-10 md:py-20">
            <Head title="ChiChi — Go migration" />
            <header className="flex items-center justify-between gap-4 border-b border-neutral-200 pb-6">
                <div className="flex items-center gap-3">
                    <img src="/brand/chichi-icon.svg" width={56} height={56} className="rounded-[23%]" alt="ChiChi" />
                    <div><p className="font-semibold tracking-tight">ChiChi</p><p className="text-xs text-neutral-500">Laravel Go development</p></div>
                </div>
                <a className="text-sm underline underline-offset-4" href="/api/version">Engine status</a>
            </header>
            <div className="py-12">
                <p className="text-xs uppercase tracking-widest text-neutral-500">Migration workspace</p>
                <h1 className="mt-4 max-w-3xl text-5xl font-semibold leading-[1.07] tracking-tight md:text-7xl">One engine. Every conversation.</h1>
                <p className="mt-5 max-w-xl text-base leading-relaxed text-neutral-600">A new Laravel Go foundation for the ChiChi social media operator. Live messaging is disabled until feature parity and migration checks are complete.</p>
            </div>
            <div className="rounded-2xl border border-neutral-200 bg-white p-5">
                <h2 className="text-sm font-semibold">Migration modules</h2>
                {modules.map(([name,detail])=>(
                    <div key={name} className="flex flex-wrap items-baseline justify-between gap-2 border-b border-neutral-100 py-4 last:border-b-0">
                        <div><p className="font-medium">{name}</p><p className="text-sm text-neutral-500">{detail}</p></div>
                        <span className="rounded-full bg-neutral-100 px-3 py-1 text-xs text-neutral-600">In migration</span>
                    </div>
                ))}
            </div>
            <footer className="mt-8 text-sm text-neutral-500">PHP edition remains available on main. This preview does not accept live customer messages.</footer>
        </main>
    );
}
