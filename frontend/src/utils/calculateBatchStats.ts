import type { Task } from "../types/task";

export function calculateBatchStats(
    tasks: Task[],
    expectedCount: number | null
) {
    const total = Math.max(expectedCount ?? 0, tasks.length);

    const done = tasks.filter(
        task => task.status === "done"
    ).length;

    const failed = tasks.filter(
        task => task.status === "failed"
    ).length;

    const finished = done + failed;

    const pending = Math.max(0, total - finished);

    const progress = total > 0
        ? finished / total * 100
        : 0;

    const durations = tasks.flatMap(task =>
        task.status === "done" && task.duration_ms !== null
            ? [task.duration_ms]
            : []
    );

    const averageDuration = durations.length > 0
        ? durations.reduce((sum, duration) => sum + duration, 0)
            / durations.length
        : null;

    return {
        total,
        done,
        failed,
        pending,
        finished,
        progress,
        averageDuration
    };
}