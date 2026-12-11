type ProgressBarProps = {
    total: number;
    done: number;
    failed: number;
    countUnknown?: boolean;
};

export default function ProgressBar({
    total,
    done,
    failed,
    countUnknown = false
}: ProgressBarProps) {
    const finished = done + failed;

    const donePercent = total > 0
        ? done / total * 100
        : 0;

    const failedPercent = total > 0
        ? failed / total * 100
        : 0;

    const progress = Math.min(
        100,
        donePercent + failedPercent
    );

    return (
        <div className="space-y-3">
            <div className="flex items-center justify-between gap-3">
                <h3 className="text-sm font-bold">
                    Прогресс обработки
                </h3>

                <span className="font-mono text-2xl font-medium text-primary">
                    {Math.floor(progress)}%
                </span>
            </div>

            <div
                className="batch-progress"
                role="progressbar"
                aria-label={countUnknown
                    ? "Прогресс полученных задач"
                    : "Прогресс обработки пакета"}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuenow={progress}
            >
                <div
                    className="batch-progress-done"
                    style={{ width: `${donePercent}%` }}
                />

                <div
                    className="batch-progress-failed"
                    style={{ width: `${failedPercent}%` }}
                />

                <div
                    className="batch-progress-segments"
                    aria-hidden="true"
                />
            </div>

            <div className="flex flex-wrap items-center
                            justify-between gap-3 text-xs text-muted">

                <p>
                    {finished} из {total}
                    {countUnknown
                        ? " полученных задач завершено"
                        : " задач завершено"}
                </p>

                <div className="flex flex-wrap gap-4">
                    <span className="flex items-center gap-1.5">
                        <span className="size-2 rounded-sm bg-primary" />
                        Готово
                    </span>

                    <span className="flex items-center gap-1.5">
                        <span className="size-2 rounded-sm bg-danger" />
                        Ошибки
                    </span>

                    <span className="flex items-center gap-1.5">
                        <span className="size-2 rounded-sm bg-[#dce5f2]" />
                        Ожидание
                    </span>
                </div>
            </div>
        </div>
    );
}