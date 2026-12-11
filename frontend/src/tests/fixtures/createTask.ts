import type { Task } from "../../types/task";

export function createTask(
    overrides: Partial<Task> = {}
): Task {
    return {
        task_id: "task-1",
        batch_id: "batch-1",
        filename: "image.jpg",
        filter: "grayscale",
        status: "pending",
        worker_id: null,
        duration_ms: null,
        error: null,
        created_at: "2026-12-09T10:00:00Z",
        updated_at: "2026-12-09T10:00:00Z",

        ...overrides
    };
}