import { useEffect, useState } from "react";

import type { Task } from "../types/task";
import type { BatchInfo } from "../types/upload";

import { calculateBatchStats } from "../utils/calculateBatchStats";
import ProgressBar from "./ProgressBar";

type BatchStatsProps = {
    batch: BatchInfo;
    tasks: Task[];
    isFinished: boolean;
    dataUpdatedAt: number;
    onStopTracking: () => void;
};

export default function BatchStats({
    batch,
    tasks,
    isFinished,
    dataUpdatedAt,
    onStopTracking
}: BatchStatsProps) {
    const [now, setNow] = useState(() => Date.now());
    const [finishedAt, setFinishedAt] = useState<number | null>(null);

    const stats = calculateBatchStats(tasks, batch.count);

    useEffect(() => {
        if (isFinished) return;

        const timer = window.setInterval(() => {
            setNow(Date.now());
        }, 100);

        return () => window.clearInterval(timer);
    }, [isFinished]);

    // Фиксируем первое получение полностью завершённого пакета.
    if (isFinished && finishedAt === null && dataUpdatedAt > 0) {
        setFinishedAt(dataUpdatedAt);
    }

    const endTime = finishedAt ?? (
        isFinished && dataUpdatedAt > 0 ? dataUpdatedAt : now
    );

    const elapsedTime = Math.max(
        0,
        endTime - batch.startedAt
    );

    const elapsedSeconds = elapsedTime / 1000;

    const cards = [
        {
            code: "TOTAL",
            label: batch.count === null
                ? "Получено задач"
                : "Всего задач",
            value: stats.total,
            tone: "default",
            color: "text-ink"
        },
        {
            code: "COMPLETED",
            label: "Успешно обработано",
            value: stats.done,
            tone: "success",
            color: "text-success"
        },
        {
            code: "PENDING",
            label: "Не завершено",
            value: stats.pending,
            tone: "warning",
            color: "text-warning"
        },
        {
            code: "FAILED",
            label: "Ошибки обработки",
            value: stats.failed,
            tone: "danger",
            color: "text-danger"
        }
    ];

    return (
        <section className="panel-3d overflow-hidden">

            {/* Заголовок */}

            <div className="flex flex-wrap items-center
                            justify-between gap-4 border-b
                            border-line px-5 py-4 sm:px-6">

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
                            <path d="M3 3v18h18" />
                            <path d="M8 16v-5M13 16V7M18 16V4" />
                        </svg>
                    </div>

                    <div>
                        <p className="font-mono text-[10px]
                                      tracking-wider text-muted">
                            BATCH_ANALYTICS
                        </p>

                        <h2 className="text-lg font-semibold">
                            Статистика обработки
                        </h2>
                    </div>
                </div>

                <div
                    role="status"
                    className={`
                        flex items-center gap-2 rounded-lg
                        px-3 py-2 text-xs font-semibold
                        ${isFinished
                            ? stats.failed > 0
                                ? "bg-warning-soft text-warning"
                                : "bg-success-soft text-success"
                            : "bg-primary-soft text-primary"}
                    `}
                >
                    <span
                        aria-hidden="true"
                        className={`
                            size-2 rounded-full bg-current
                            ${!isFinished ? "animate-pulse" : ""}
                        `}
                    />

                    {isFinished
                        ? stats.failed > 0
                            ? "Завершено с ошибками"
                            : "Обработка завершена"
                        : "Выполняется"}
                </div>

            </div>

            <div className="space-y-6 p-5 sm:p-6">

                {/* Информация о пакете */}

                <p className="break-all font-mono
                              text-xs text-muted">
                    BATCH_ID: {batch.batchId}
                </p>

                {batch.count === null && (
                    <p className="text-xs text-warning">
                        Полное количество принятых задач неизвестно.
                        Статистика рассчитана по полученным данным.
                    </p>
                )}

                {/* Карточки статистики */}

                <div className="grid grid-cols-2
                                gap-3 lg:grid-cols-4">

                    {cards.map(card => (
                        <div
                            key={card.code}
                            data-tone={card.tone}
                            className="stat-card min-w-0 p-4"
                        >
                            <p className="font-mono text-[10px]
                                          tracking-wider text-muted">
                                {card.code}
                            </p>

                            <p className={`
                                mt-3 font-mono text-3xl
                                font-medium sm:text-4xl
                                ${card.color}
                            `}>
                                {String(card.value).padStart(2, "0")}
                            </p>

                            <p className="mt-2 text-xs
                                          text-muted sm:text-sm">
                                {card.label}
                            </p>
                        </div>
                    ))}

                </div>

                {/* Прогресс */}

                <ProgressBar
                    total={stats.total}
                    done={stats.done}
                    failed={stats.failed}
                    countUnknown={batch.count === null}
                />

                {/* Время выполнения */}

                <div className="grid gap-3 sm:grid-cols-2">

                    <div className="time-card p-4">
                        <div className="flex items-center
                                        justify-between gap-3">

                            <p className="font-mono text-[10px]
                                          tracking-wider text-muted">
                                BATCH_TIME
                            </p>

                            <svg
                                width="20"
                                height="20"
                                viewBox="0 0 24 24"
                                fill="none"
                                stroke="currentColor"
                                strokeWidth="1.5"
                                strokeLinecap="round"
                                className="text-primary"
                                aria-hidden="true"
                            >
                                <circle cx="12" cy="12" r="9" />
                                <path d="M12 7v5l3 2" />
                            </svg>
                        </div>

                        <p className="mt-3 font-mono
                                      text-3xl font-medium">
                            {elapsedSeconds.toFixed(2)}

                            <span className="ml-2 text-sm text-muted">
                                с
                            </span>
                        </p>

                        <p className="mt-2 text-sm text-muted">
                            Общее время обработки пакета
                        </p>
                    </div>

                    <div className="time-card p-4">
                        <div className="flex items-center
                                        justify-between gap-3">

                            <p className="font-mono text-[10px]
                                          tracking-wider text-muted">
                                AVG_DURATION
                            </p>

                            <svg
                                width="20"
                                height="20"
                                viewBox="0 0 24 24"
                                fill="none"
                                stroke="currentColor"
                                strokeWidth="1.5"
                                strokeLinecap="round"
                                strokeLinejoin="round"
                                className="text-primary"
                                aria-hidden="true"
                            >
                                <path d="m13 2-9 12h7l-1 8 10-12h-8z" />
                            </svg>
                        </div>

                        <p className="mt-3 font-mono
                                      text-3xl font-medium">

                            {stats.averageDuration !== null
                                ? stats.averageDuration.toFixed(1)
                                : "—"}

                            <span className="ml-2 text-sm text-muted">
                                мс
                            </span>
                        </p>

                        <p className="mt-2 text-sm text-muted">
                            Среднее время обработки изображения
                        </p>
                    </div>

                </div>
            </div>
            {/* Прекращение отслеживания */}
            {!isFinished && (
                <div className="flex flex-wrap items-center
                                justify-between gap-4 border-t
                                border-line bg-surface-muted/75
                                px-5 py-4 sm:px-6">
                    <p className="max-w-lg text-xs text-muted">
                        Прекращение отслеживания не отменяет
                        обработку изображений на сервере.
                    </p>
                    <button
                        type="button"
                        onClick={onStopTracking}
                        className="rounded-xl border border-danger/25
                                   bg-danger-soft px-4 py-2
                                   text-sm text-danger
                                   hover:border-danger hover:bg-danger/15"
                    >
                        Прекратить отслеживание
                    </button>
                </div>
            )}
        </section>
    );
}
