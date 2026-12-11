import type { Task } from "../types/task";

import StatusBadge from "./StatusBadge";
import { getFilterTitle } from "../utils/getFilterTitle";

type TasksTableProps = {
    tasks: Task[];
    selectedTaskId: string | null;
    onSelectTask: (taskId: string) => void;
};

const columns = [
    "Файл",
    "Фильтр",
    "Статус",
    "Воркер",
    "Время",
    "Результат"
];

export default function TasksTable({
    tasks,
    selectedTaskId,
    onSelectTask
}: TasksTableProps) {

    return (
        <section className="panel-3d overflow-hidden">

            {/* Заголовок таблицы */}

            <div className="flex items-center justify-between
                            gap-4 border-b border-line px-6 py-4">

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

                            <path d="M3 9h18M3 15h18M9 9v12" />
                        </svg>

                    </div>

                    <div>
                        <p className="font-mono text-[10px]
                                      tracking-wider text-muted">
                            TASK_MONITOR
                        </p>

                        <h2 className="text-lg font-semibold">
                            Очередь задач
                        </h2>
                    </div>
                </div>

                <div className="inset-panel rounded-lg
                                px-3 py-2 text-right">

                    <p className="text-[10px] text-muted">
                        Всего задач
                    </p>

                    <p className="font-mono text-sm
                                  font-medium text-primary">
                        {tasks.length}
                    </p>
                </div>
            </div>

            {/* Пустое состояние */}

            {tasks.length === 0 ? (

                <div className="flex flex-col items-center
                                justify-center px-6 py-12
                                text-center">

                    <div className="lift-card mb-4 grid
                                    size-16 place-items-center
                                    rounded-2xl text-primary">

                        <svg
                            width="28"
                            height="28"
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            strokeWidth="1.5"
                            aria-hidden="true"
                        >
                            <rect
                                x="3"
                                y="3"
                                width="18"
                                height="18"
                                rx="3"
                            />

                            <path d="M7 8h10M7 12h10M7 16h6" />
                        </svg>

                    </div>

                    <p className="font-semibold">
                        Пока нет задач
                    </p>

                    <p className="mt-2 text-sm text-muted">
                        Загрузите изображения,
                        чтобы начать обработку.
                    </p>
                </div>

            ) : (

                <div className="max-h-[520px] overflow-auto">

                    <table className="w-full min-w-[860px]
                                      border-collapse text-left">

                        <thead className="sticky top-0 z-10
                                          bg-surface-muted">

                            <tr>
                                {columns.map(column => (
                                    <th
                                        key={column}
                                        scope="col"
                                        className="border-b border-line
                                                   px-5 py-4
                                                   text-xs font-semibold
                                                   text-muted"
                                    >
                                        {column}
                                    </th>
                                ))}
                            </tr>

                        </thead>

                        <tbody>
                            {tasks.map(task => {

                                const isSelected =
                                    selectedTaskId === task.task_id;

                                return (
                                    <tr
                                        key={task.task_id}
                                        className={`
                                            border-b border-line/70
                                            transition-colors

                                            ${isSelected
                                                ? "bg-primary-soft"
                                                : "hover:bg-surface-muted"
                                            }
                                        `}
                                    >

                                        {/* Название файла */}

                                        <td className="px-5 py-4">

                                            <div className="flex
                                                            items-center gap-3">

                                                <div
                                                    aria-hidden="true"
                                                    className="lift-card grid
                                                               size-9 shrink-0
                                                               place-items-center
                                                               rounded-lg
                                                               text-primary"
                                                >
                                                    <svg
                                                        width="19"
                                                        height="19"
                                                        viewBox="0 0 24 24"
                                                        fill="none"
                                                        stroke="currentColor"
                                                        strokeWidth="1.5"
                                                    >
                                                        <rect
                                                            x="3"
                                                            y="3"
                                                            width="18"
                                                            height="18"
                                                            rx="3"
                                                        />

                                                        <circle
                                                            cx="8"
                                                            cy="8"
                                                            r="1.5"
                                                        />

                                                        <path
                                                            d="m3 17 6-6 4 4 3-3 5 5"
                                                        />
                                                    </svg>
                                                </div>

                                                <span
                                                    title={task.filename}
                                                    className="max-w-[200px]
                                                               truncate
                                                               text-sm
                                                               font-semibold"
                                                >
                                                    {task.filename}
                                                </span>
                                            </div>

                                        </td>

                                        {/* Фильтр */}

                                        <td className="whitespace-nowrap
                                                       px-5 py-4 text-sm">
                                            {getFilterTitle(task.filter)}
                                        </td>

                                        {/* Статус */}

                                        <td className="px-5 py-4">

                                            <StatusBadge
                                                status={task.status}
                                            />

                                            {task.status === "failed" &&
                                             task.error && (
                                                <p
                                                    title={task.error}
                                                    className="mt-1
                                                               max-w-[180px]
                                                               truncate text-xs
                                                               text-danger"
                                                >
                                                    {task.error}
                                                </p>
                                            )}

                                        </td>

                                        {/* Воркер */}

                                        <td className="px-5 py-4">

                                            <span className="font-mono
                                                             text-xs
                                                             text-muted">
                                                {task.worker_id ?? "—"}
                                            </span>

                                        </td>

                                        {/* Время обработки */}

                                        <td className="whitespace-nowrap
                                                       px-5 py-4">

                                            <span className="font-mono
                                                             text-sm
                                                             font-medium">

                                                {task.duration_ms !== null
                                                    ? `${task.duration_ms} мс`
                                                    : "—"}

                                            </span>

                                        </td>

                                        {/* Просмотр результата */}

                                        <td className="px-5 py-4">

                                            <button
                                                type="button"
                                                disabled={task.status !== "done"}
                                                aria-pressed={isSelected}
                                                onClick={() =>
                                                    onSelectTask(task.task_id)
                                                }
                                                className={`
                                                    rounded-lg border
                                                    px-3 py-2 text-xs
                                                    font-semibold

                                                    ${isSelected
                                                        ? "border-primary bg-primary-soft text-primary"
                                                        : "border-line bg-surface text-ink hover:border-primary hover:text-primary"
                                                    }

                                                    disabled:cursor-not-allowed
                                                    disabled:opacity-40
                                                `}
                                            >
                                                {isSelected
                                                    ? "Выбрано"
                                                    : "Посмотреть"}
                                            </button>

                                        </td>

                                    </tr>
                                );
                            })}
                        </tbody>

                    </table>

                </div>
            )}

            <div className="border-t border-line
                            bg-surface-muted/75
                            px-6 py-3">

                <p className="text-xs text-muted">
                    Результаты доступны после завершения
                    обработки изображения.
                </p>

            </div>

        </section>
    );
}