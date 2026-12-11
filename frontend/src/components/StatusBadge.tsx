import type { TaskStatus } from "../types/task";

const statusConfig = {
    pending: {
        label: "В очереди",
        className: "bg-warning-soft text-warning",
        dotClass: "bg-warning"
    },
    done: {
        label: "Готово",
        className: "bg-success-soft text-success",
        dotClass: "bg-success"
    },
    failed: {
        label: "Ошибка",
        className: "bg-danger-soft text-danger",
        dotClass: "bg-danger"
    }
} satisfies Record<TaskStatus, {
    label: string;
    className: string;
    dotClass: string;
}>;

type StatusBadgeProps = {
    status: TaskStatus;
};

export default function StatusBadge({
    status
}: StatusBadgeProps) {

    const config = statusConfig[status];

    return (
        <span
            className={`
                inline-flex items-center gap-2
                whitespace-nowrap rounded-lg
                px-3 py-1.5 text-xs font-semibold
                ${config.className}
            `}
        >
            <span
                aria-hidden="true"
                className={`
                    size-2 shrink-0 rounded-full
                    ${config.dotClass}
                    ${status === "pending"
                        ? "animate-pulse"
                        : ""}
                `}
            />

            {config.label}
        </span>
    );
}