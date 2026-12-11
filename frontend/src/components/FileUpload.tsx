import { useRef, useState } from "react";
import type { DragEvent } from "react";
import { validateFiles } from "../utils/validateFiles";
import { formatFileSize } from "../utils/formatFileSize";

type FileUploadProps = {
    files: File[];
    onChange: (files: File[]) => void;
    disabled?: boolean;
};

export default function FileUpload({ files, onChange, disabled = false }: FileUploadProps) {
    const inputRef = useRef<HTMLInputElement>(null);
    const dragCounter = useRef(0);
    const [isDragging, setIsDragging] = useState(false);
    const [error, setError] = useState<string | null>(null);

    function addFiles(newFiles: File[]) {
        if (disabled || newFiles.length === 0) return;
        const updatedFiles = [...files, ...newFiles];
        const validationError = validateFiles(updatedFiles);
        if (validationError) { setError(validationError); return; }
        setError(null);
        onChange(updatedFiles);
    }
    function removeFile(index: number) {
        if (disabled) return;
        onChange(files.filter((_, i) => i !== index));
        setError(null);
    }
    function clearFiles() {
        if (disabled) return;
        onChange([]);
        setError(null);
    }
    function handleDragEnter(e: DragEvent<HTMLDivElement>) {
        e.preventDefault();
        if (disabled) return;
        dragCounter.current += 1;
        setIsDragging(true);
    }
    function handleDragLeave(e: DragEvent<HTMLDivElement>) {
        e.preventDefault();
        dragCounter.current = Math.max(0, dragCounter.current - 1);
        if (dragCounter.current === 0) setIsDragging(false);
    }
    function handleDragOver(e: DragEvent<HTMLDivElement>) {
        e.preventDefault();
        e.dataTransfer.dropEffect = disabled ? "none" : "copy";
    }
    function handleDrop(e: DragEvent<HTMLDivElement>) {
        e.preventDefault();
        dragCounter.current = 0;
        setIsDragging(false);
        if (!disabled) addFiles(Array.from(e.dataTransfer.files));
    }
    const totalSize = files.reduce((sum, file) => sum + file.size, 0);

    return (
        <section className="min-w-0 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-lg font-semibold"><span className="mr-3 font-mono text-sm tracking-wider text-primary">01</span>Загрузка изображений</h2>
                <span className="rounded-lg border border-line bg-surface-muted px-2.5 py-1 font-mono text-xs text-muted">{files.length} / 200</span>
            </div>
            <p className="text-sm text-muted">Добавьте файлы для пакетной обработки.</p>
            <div onDragEnter={handleDragEnter} onDragOver={handleDragOver} onDragLeave={handleDragLeave} onDrop={handleDrop}
                data-dragging={isDragging && !disabled}
                className={`inset-panel rounded-2xl px-4 py-5 text-center sm:px-5 ${disabled ? "opacity-50" : ""}`}>
                <input ref={inputRef} type="file" accept=".jpg,.jpeg,.png" multiple hidden disabled={disabled}
                    onChange={e => { addFiles(Array.from(e.target.files ?? [])); e.target.value = ""; }} />
                <div className="mx-auto mb-2 w-24" aria-hidden="true">
                    <svg viewBox="0 0 96 76" width="96" height="76" fill="none">
                        <defs>
                            <linearGradient id="file-back" x1="0" y1="0" x2="1" y2="1"><stop stopColor="#c8e0ff"/><stop offset="1" stopColor="#789be0"/></linearGradient>
                            <linearGradient id="file-front" x1="0" y1="0" x2="1" y2="1"><stop stopColor="#fff"/><stop offset="1" stopColor="#c0d8fb"/></linearGradient>
                        </defs>
                        <ellipse cx="47" cy="66" rx="33" ry="6" fill="#7997c9" opacity=".20" />
                        <rect x="28" y="10" width="53" height="49" rx="9" fill="#6c8fcf" transform="rotate(12 54 34)" />
                        <rect x="28" y="7" width="53" height="49" rx="9" fill="url(#file-back)" stroke="#e9f2ff" transform="rotate(12 54 34)" />
                        <g transform="rotate(-8 40 36)">
                            <rect x="10" y="15" width="58" height="48" rx="9" fill="#9cb8e6" />
                            <rect x="10" y="11" width="58" height="48" rx="9" fill="url(#file-front)" stroke="white" />
                            <rect x="17" y="18" width="44" height="34" rx="5" fill="#eaf3ff" />
                            <circle cx="48" cy="27" r="5" fill="#86b7f4" />
                            <path d="M17 49 30 33l10 11 8-7 13 13v2H17Z" fill="#648fda" />
                            <path d="m25 39 5-6 6 6-6-2Z" fill="#f0f7ff" />
                        </g>
                    </svg>
                </div>
                <p className="font-semibold text-ink">Перетащите изображения сюда</p>
                <p className="mt-1 text-xs text-muted sm:text-sm">JPG, JPEG, PNG · до 20 МиБ на файл</p>
                <button
                    type="button"
                    disabled={disabled}
                    onClick={() => inputRef.current?.click()}
                    className="mt-4 rounded-xl border border-primary/25
                            bg-primary-soft px-6 py-2.5
                            text-sm font-bold text-primary
                            transition-colors duration-200
                            hover:border-primary hover:bg-[#c9dcf9]
                            active:bg-[#b8cef5]
                            disabled:cursor-not-allowed
                            disabled:opacity-50"
                >
                    Выбрать файлы
                </button>
            </div>
            {error && <p role="alert" className="rounded-xl border border-danger/20 bg-danger-soft p-3 text-sm text-danger">{error}</p>}
            {files.length > 0 && (
                <>
                    <ul className="max-h-56 space-y-2 overflow-y-auto">
                        {files.map((file, index) => (
                            <li key={`${file.name}-${index}`} className="flex items-center gap-3 rounded-xl border border-line bg-white p-2.5">
                                <div className="grid size-9 shrink-0 place-items-center rounded-lg border border-line bg-surface-muted text-primary" aria-hidden="true">
                                    <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"><rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="9" cy="9" r="2"/><path d="m21 16-5-5L5 21"/></svg>
                                </div>
                                <div className="min-w-0 flex-1"><p className="truncate text-sm font-medium" title={file.name}>{file.name}</p><p className="text-xs text-muted">{formatFileSize(file.size)}</p></div>
                                <button type="button" disabled={disabled} aria-label={`Удалить ${file.name}`} onClick={() => removeFile(index)} className="rounded-md px-2 py-1 text-lg text-muted hover:bg-danger-soft hover:text-danger disabled:opacity-50">×</button>
                            </li>
                        ))}
                    </ul>
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted">
                        <p>Общий размер: <span className="font-medium text-ink">{formatFileSize(totalSize)}</span></p>
                        <button type="button" disabled={disabled} onClick={clearFiles} className="font-medium text-danger hover:underline disabled:opacity-50">Очистить список</button>
                    </div>
                </>
            )}
        </section>
    );
}