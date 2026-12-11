import { useState, useRef, useEffect } from "react";

import Header from "./components/Header";
import UploadForm from "./components/UploadForm";
import ProcessorVisual from "./components/ProcessorVisual";
import TasksTable from "./components/TasksTable";
import BatchStats from "./components/BatchStats";
import ImageComparison from "./components/ImageComparison";

import { useTasks } from "./hooks/useTasks";

import { isBatchFinished } from "./utils/isBatchFinished";
import { getErrorMessage } from "./utils/getErrorMessage";

import type { BatchInfo } from "./types/upload";

const limits = [
    {
        label: "Файлов в пакете",
        value: "200",
        code: "BATCH_LIMIT"
    },
    {
        label: "Размер одного файла",
        value: "20 МиБ",
        code: "FILE_LIMIT"
    },
    {
        label: "Режимов обработки",
        value: "03",
        code: "FILTERS"
    }
];

const technologies = ["RabbitMQ", "OpenMP", "Go", "React"];

export default function App() {
    const [batch, setBatch] = useState<BatchInfo | null>(null);

    const [selectedTaskId, setSelectedTaskId] =
        useState<string | null>(null);

    const comparisonRef = useRef<HTMLDivElement>(null);

    const tasksQuery = useTasks(batch);

    const tasks = tasksQuery.data ?? [];

    const isFinished = isBatchFinished(
        tasksQuery.data,
        batch?.count ?? null
    );

    const isProcessing = batch !== null && !isFinished;

    const selectedTask = tasks.find(
        task => task.task_id === selectedTaskId
    );

    const comparisonTaskId =
        selectedTask?.status === "done"
            ? selectedTask.task_id
            : null;

    // Прокрутка к панели сравнения изображений

    useEffect(() => {
        if (comparisonTaskId !== null) {
            const reducedMotion = window.matchMedia(
                "(prefers-reduced-motion: reduce)"
            ).matches;

            comparisonRef.current?.scrollIntoView({
                behavior: reducedMotion ? "auto" : "smooth",
                block: "start"
            });
        }
    }, [comparisonTaskId]);

    // Принятие нового пакета

    function handleBatchAccepted(newBatch: BatchInfo) {
        setSelectedTaskId(null);
        setBatch(newBatch);
    }

    // Прекращение отслеживания пакета

    function handleStopTracking() {
        setBatch(null);
        setSelectedTaskId(null);
    }

    return (
        <div className="min-h-screen text-ink">

            <Header />

            <main className="mx-auto max-w-7xl space-y-5
                             px-4 py-5 sm:px-6">

                {/* Главная секция */}

                <section className="panel-3d relative
                                    isolate overflow-hidden">

                    <div className="absolute inset-0 -z-10
                                    bg-linear-to-br
                                    from-white via-[#e8f0fd]
                                    to-[#c4d8f6]" />

                    <div className="hero-grid absolute
                                    inset-0 -z-10" />

                    <div className="grid items-center gap-2
                                    px-5 py-5 sm:px-7
                                    md:grid-cols-[1.65fr_1fr]
                                    md:py-2">

                        <div className="py-2 md:py-4">

                            <h2 className="mt-4 text-3xl
                                           font-extrabold
                                           tracking-[-0.045em]
                                           lg:text-5xl">
                                Параллельная обработка изображений
                            </h2>


                            <div className="mt-4 flex
                                            flex-wrap gap-2">

                                {technologies.map(tech => (
                                    <span
                                        key={tech}
                                        className="rounded-lg
                                                   border border-white
                                                   bg-white/65
                                                   px-3 py-1
                                                   font-mono text-xs
                                                   text-primary
                                                   shadow-sm"
                                    >
                                        {tech}
                                    </span>
                                ))}

                            </div>
                        </div>

                        <div className="hidden md:block">
                            <ProcessorVisual />
                        </div>

                    </div>
                </section>

                {/* Ограничения загрузки */}

                <section
                    aria-label="Ограничения загрузки"
                    className="grid grid-cols-3 gap-2 sm:gap-4"
                >
                    {limits.map(item => (
                        <div
                            key={item.code}
                            className="panel-3d min-w-0 p-3 sm:p-4"
                        >
                            <p className="font-mono text-[9px]
                                          tracking-wide text-muted
                                          sm:text-[10px]">
                                {item.code}
                            </p>

                            <p className="mt-2 font-mono
                                          text-xl font-medium
                                          tracking-tight text-ink
                                          sm:text-3xl">
                                {item.value}
                            </p>

                            <p className="mt-1 text-xs
                                          text-muted sm:text-sm">
                                {item.label}
                            </p>
                        </div>
                    ))}
                </section>

                {/* Форма загрузки изображений */}

                <UploadForm
                    onBatchAccepted={handleBatchAccepted}
                    disabled={isProcessing}
                />

                {/* Статистика обработки */}

                {batch && (
                    <BatchStats
                        key={batch.batchId}
                        batch={batch}
                        tasks={tasks}
                        isFinished={isFinished}
                        dataUpdatedAt={tasksQuery.dataUpdatedAt}
                        onStopTracking={handleStopTracking}
                    />
                )}

                {/* Первоначальная загрузка задач */}

                {batch && tasksQuery.isLoading && (
                    <div
                        role="status"
                        className="panel-3d flex items-center
                                   justify-center gap-3 p-5"
                    >
                        <span
                            aria-hidden="true"
                            className="size-5 animate-spin
                                       rounded-full border-2
                                       border-primary/20
                                       border-t-primary"
                        />

                        <p className="text-sm text-muted">
                            Получение списка задач...
                        </p>
                    </div>
                )}

                {/* Ошибка получения задач */}

                {batch && tasksQuery.isError && (
                    <div
                        role="alert"
                        className="panel-3d space-y-3 p-5"
                    >
                        <h3 className="text-danger">
                            Ошибка получения задач
                        </h3>

                        <p className="text-sm text-danger">
                            {getErrorMessage(tasksQuery.error)}
                        </p>

                        <div className="flex flex-wrap
                                        items-center gap-4">

                            <button
                                type="button"
                                disabled={tasksQuery.isFetching}
                                onClick={() => tasksQuery.refetch()}
                                className="rounded-xl
                                           border border-primary/25
                                           bg-primary-soft px-4 py-2
                                           text-sm text-primary
                                           hover:border-primary
                                           hover:bg-[#c9dcf9]
                                           disabled:opacity-50"
                            >
                                {tasksQuery.isFetching
                                    ? "Обновление..."
                                    : "Повторить запрос"}
                            </button>

                        </div>

                    </div>
                )}

                {/* Таблица задач */}

                <TasksTable
                    tasks={tasks}
                    selectedTaskId={selectedTaskId}
                    onSelectTask={setSelectedTaskId}
                />

                {/* Сравнение изображений */}

                {selectedTask && selectedTask.status === "done" && (
                    <div
                        ref={comparisonRef}
                        className="scroll-mt-28"
                    >
                        <ImageComparison
                            key={selectedTask.task_id}
                            task={selectedTask}
                            onClose={() => setSelectedTaskId(null)}
                        />
                    </div>
                )}

            </main>

            {/* Подвал страницы */}

            <footer className="mx-auto max-w-7xl
                               px-6 py-5 text-xs text-muted">
                Media Processing · СПбГЭТУ «ЛЭТИ» · 2026
            </footer>

        </div>
    );
}
