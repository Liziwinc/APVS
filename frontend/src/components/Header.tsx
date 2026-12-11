export default function Header() {
    return (
        <header className="glass-header sticky top-0 z-30">
            <div className="mx-auto flex max-w-7xl items-center justify-between gap-4 px-4 py-3 sm:px-6">
                <div className="flex min-w-0 items-center gap-3">
                    <div className="lift-card grid size-11 shrink-0 place-items-center rounded-xl text-primary">
                        <svg width="25" height="25" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                            <path d="M12 3 2 8l10 5 10-5-10-5Z" /><path d="m2 12 10 5 10-5M2 16l10 5 10-5" />
                        </svg>
                    </div>
                    <div className="min-w-0">
                        <p className="font-mono text-[10px] tracking-[.18em] text-muted">MEDIA_PROCESSING</p>
                        <h1 className="text-lg font-semibold tracking-tight sm:text-xl">Media Processing</h1>
                        <p className="hidden text-xs text-muted sm:block">Распределённая система обработки изображений</p>
                    </div>
                </div>
                <div className="hidden rounded-lg border border-line bg-white/70 px-3 py-2 text-right sm:block">
                    <p className="font-mono text-[10px] tracking-wider text-primary">АПВС / 2026</p>
                    <p className="text-xs font-medium text-ink">Панель управления</p>
                </div>
            </div>
        </header>
    );
}