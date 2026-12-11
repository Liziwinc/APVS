import type { Filter } from "./filter";

export type TaskStatus = 'pending' | 'done' | 'failed';

export type Task = {
    task_id: string;
    batch_id: string;
    filename: string;
    filter: Filter;
    status: TaskStatus;
    created_at: string;
    updated_at: string;
    worker_id: string | null;
    duration_ms: number | null;
    error: string | null;
}