import type { Task } from "../types/task";

export function isBatchFinished(
    tasks: Task[] | undefined,
    expectedCount: number | null
): boolean {
    if (!tasks || tasks.length === 0) {
        return false;
    }

    if (
        expectedCount !== null &&
        tasks.length !== expectedCount
    ) {
        return false;
    }

    return tasks.every(
        task =>
            task.status === "done" ||
            task.status === "failed"
    );
}