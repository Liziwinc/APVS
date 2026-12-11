import { useState } from "react";

import type { Task } from "../types/task";

import { getImageUrl } from "../api/images.api";
import { getFilterTitle } from "../utils/getFilterTitle";

import StatusBadge from "./StatusBadge";

type ImageComparisonProps = {
    task: Task;
    onClose: () => void;
};

type ComparisonMode = "side" | "slider";

export default function ImageComparison({
    task,
    onClose
}: ImageComparisonProps) {
    const [mode, setMode] =
        useState<ComparisonMode>("side");

    const [position, setPosition] = useState(50);

    const [imageErrors, setImageErrors] = useState({
        input: false,
        output: false
    });

    const [retryCount, setRetryCount] = useState(0);

    const [isDownloading, setIsDownloading] =
        useState(false);

    const [downloadError, setDownloadError] =
        useState<string | null>(null);

    const inputUrl = getImageUrl("input", task.task_id);
    const outputUrl = getImageUrl("output", task.task_id);

    const hasImageError =
        imageErrors.input || imageErrors.output;

    const images = [
        {
            type: "input" as const,
            title: "Оригинальное изображение",
            code: "INPUT",
            url: inputUrl
        },
        {
            type: "output" as const,
            title: "Обработанное изображение",
            code: "OUTPUT",
            url: outputUrl
        }
    ];

    function handleImageError(type: "input" | "output") {
        setImageErrors(prev => ({
            ...prev,
            [type]: true
        }));
    }

    function retryImages() {
        setImageErrors({
            input: false,
            output: false
        });

        setRetryCount(prev => prev + 1);
    }

    async function downloadImage() {
        setIsDownloading(true);
        setDownloadError(null);

        try {
            const response = await fetch(outputUrl);

            if (!response.ok) {
                throw new Error(
                    "Не удалось скачать изображение"
                );
            }

            const blob = await response.blob();
            const url = URL.createObjectURL(blob);

            const link = document.createElement("a");

            link.href = url;

            const filename = task.filename.replace(
                /\.[^.]+$/,
                ""
            );

            link.download = `${filename}-${task.filter}.jpg`;

            document.body.appendChild(link);
            link.click();
            link.remove();

            window.setTimeout(() => {
                URL.revokeObjectURL(url);
            }, 1000);

        } catch {
            setDownloadError(
                "Не удалось скачать изображение. Попробуйте ещё раз."
            );
        } finally {
            setIsDownloading(false);
        }
    }

    return (
        <section className="panel-3d overflow-hidden">

            {/* Заголовок панели */}

            <div className="flex items-center justify-between
                            gap-4 border-b border-line
                            px-5 py-4 sm:px-6">

                <div className="flex items-center gap-3">

                    <div className="lift-card grid size-10
                                    shrink-0 place-items-center
                                    rounded-xl text-primary">

                        <svg
                            width="21"
                            height="21"
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            strokeWidth="1.7"
                            strokeLinecap="round"
                            aria-hidden="true"
                        >
                            <rect
                                x="3"
                                y="3"
                                width="18"
                                height="18"
                                rx="3"
                            />

                            <path d="M12 3v18" />
                            <path d="m8 10-2 2 2 2" />
                            <path d="m16 10 2 2-2 2" />
                        </svg>
                    </div>

                    <div>
                        <p className="font-mono text-[10px]
                                      tracking-wider text-muted">
                            IMAGE_COMPARISON
                        </p>

                        <h2 className="text-lg font-semibold">
                            Результат обработки
                        </h2>
                    </div>
                </div>

                <button
                    type="button"
                    onClick={onClose}
                    aria-label="Закрыть сравнение"
                    className="grid size-9 place-items-center
                               rounded-lg border border-line
                               bg-surface-muted text-xl
                               text-muted hover:text-primary"
                >
                    ×
                </button>

            </div>

            <div className="space-y-5 p-5 sm:p-6">

                {/* Информация о задаче */}

                <div className="flex flex-wrap items-center
                                justify-between gap-4">

                    <div className="min-w-0">
                        <h3 className="break-all text-lg">
                            {task.filename}
                        </h3>

                        <div className="mt-2 flex flex-wrap
                                        gap-x-4 gap-y-2
                                        text-xs text-muted">

                            <span>
                                {getFilterTitle(task.filter)}
                            </span>

                            <span className="font-mono">
                                {task.worker_id ?? "—"}
                            </span>

                            <span className="font-mono">
                                {task.duration_ms !== null
                                    ? `${task.duration_ms} мс`
                                    : "—"}
                            </span>

                        </div>
                    </div>

                    <StatusBadge status={task.status} />

                </div>

                {/* Переключатель режима */}

                <div className="comparison-switch
                                inline-flex flex-wrap gap-1 p-1">

                    <button
                        type="button"
                        aria-pressed={mode === "side"}
                        data-selected={mode === "side"}
                        onClick={() => setMode("side")}
                        className="comparison-tab px-5 py-2 text-sm"
                    >
                        Рядом
                    </button>

                    <button
                        type="button"
                        aria-pressed={mode === "slider"}
                        data-selected={mode === "slider"}
                        onClick={() => setMode("slider")}
                        className="comparison-tab px-5 py-2 text-sm"
                    >
                        До / После
                    </button>

                </div>

                {/* Режим просмотра рядом */}

                {(mode === "side" || hasImageError) && (

                    <div className="grid gap-4 md:grid-cols-2">

                        {images.map(image => (

                            <div
                                key={image.type}
                                className="min-w-0 space-y-3"
                            >
                                <div>
                                    <p className="font-mono
                                                  text-[10px]
                                                  tracking-widest
                                                  text-primary">
                                        {image.code}
                                    </p>

                                    <h3 className="mt-1 text-sm">
                                        {image.title}
                                    </h3>
                                </div>

                                <div className="comparison-frame
                                                grid aspect-[4/3]
                                                place-items-center">

                                    {imageErrors[image.type] ? (

                                        <p className="p-4 text-center
                                                      text-sm text-danger">
                                            Не удалось загрузить
                                            изображение
                                        </p>

                                    ) : (

                                        <img
                                            key={retryCount}
                                            src={image.url}
                                            alt={image.title}
                                            onError={() =>
                                                handleImageError(image.type)
                                            }
                                            className="h-full w-full
                                                       min-h-0 object-contain"
                                        />

                                    )}

                                </div>
                            </div>
                        ))}

                    </div>
                )}

                {/* Интерактивное сравнение */}

                {mode === "slider" && !hasImageError && (

                    <div className="space-y-4">

                        <div className="comparison-frame
                                        relative aspect-[4/3]
                                        max-h-[560px]">

                            <img
                                key={`input-${retryCount}`}
                                src={inputUrl}
                                alt="Оригинал"
                                onError={() =>
                                    handleImageError("input")
                                }
                                className="absolute inset-0
                                           h-full w-full object-contain"
                            />

                            <img
                                key={`output-${retryCount}`}
                                src={outputUrl}
                                alt="Результат обработки"
                                onError={() =>
                                    handleImageError("output")
                                }
                                className="absolute inset-0
                                           h-full w-full object-contain"
                                style={{
                                    clipPath: `inset(0 0 0 ${position}%)`
                                }}
                            />

                            <div
                                aria-hidden="true"
                                className="comparison-divider"
                                style={{ left: `${position}%` }}
                            >
                                <div className="comparison-handle">
                                    ↔
                                </div>
                            </div>

                            <span className="comparison-label left-3">
                                ДО
                            </span>

                            <span className="comparison-label right-3">
                                ПОСЛЕ
                            </span>

                        </div>

                        <input
                            type="range"
                            min={0}
                            max={100}
                            value={position}
                            aria-label="Граница сравнения изображений"
                            onChange={e =>
                                setPosition(Number(e.target.value))
                            }
                            className="comparison-range w-full"
                        />

                        <div className="flex justify-between
                                        font-mono text-xs text-muted">
                            <span>0%</span>
                            <span>{position}%</span>
                            <span>100%</span>
                        </div>

                    </div>
                )}

                {/* Ошибки загрузки */}

                {hasImageError && (
                    <div className="flex flex-wrap items-center
                                    justify-between gap-3
                                    rounded-xl bg-danger-soft p-4">

                        <p role="alert" className="text-sm text-danger">
                            Не удалось загрузить изображения
                            для сравнения.
                        </p>

                        <button
                            type="button"
                            onClick={retryImages}
                            className="rounded-lg border
                                       border-danger/25 bg-white
                                       px-4 py-2 text-xs text-danger"
                        >
                            Повторить
                        </button>

                    </div>
                )}

                {downloadError && (
                    <p
                        role="alert"
                        className="rounded-xl bg-danger-soft
                                   p-3 text-sm text-danger"
                    >
                        {downloadError}
                    </p>
                )}

            </div>

            {/* Нижняя панель */}

            <div className="flex flex-wrap items-center
                            justify-between gap-4 border-t
                            border-line bg-surface-muted/75
                            px-5 py-4 sm:px-6">

                <p className="text-xs text-muted">
                    Результат обработки сохраняется в формате JPEG.
                </p>

                <button
                    type="button"
                    onClick={downloadImage}
                    disabled={isDownloading || imageErrors.output}
                    className="flex items-center gap-2
                               rounded-xl border border-primary/25
                               bg-primary-soft px-5 py-2.5
                               text-sm text-primary
                               hover:border-primary
                               hover:bg-[#c9dcf9]
                               disabled:opacity-50"
                >
                    <svg
                        width="18"
                        height="18"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="1.7"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        aria-hidden="true"
                    >
                        <path d="M12 3v12m-5-5 5 5 5-5" />
                        <path d="M4 16v4h16v-4" />
                    </svg>

                    {isDownloading
                        ? "Скачивание..."
                        : "Скачать результат"}

                </button>

            </div>

        </section>
    );
}