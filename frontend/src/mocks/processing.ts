import type { Task } from "../types/task";
import { mockImages } from "./images";
import { applyFilter } from "./filters";

const workers = [
    "worker-1",
    "worker-2",
    "worker-3"
];

const PROCESSING_TIME = 1000;

export function simulateProcessing(tasks: Task[]): void {
    tasks.forEach((task, index) => {
        const workerId = workers[index % workers.length];

        const delay =
            (Math.floor(index / workers.length) + 1)
            * PROCESSING_TIME;

        setTimeout(async () => {
            try {
                const image = mockImages.get(task.task_id);

                if (!image) {
                    throw new Error("Image not found");
                }

                image.output = await applyFilter(
                    image.input,
                    task.filter
                );

                task.status = "done";
                task.error = null;

            } catch (error) {
                task.status = "failed";

                task.error = error instanceof Error
                    ? error.message
                    : "Unknown processing error";

            } finally {
                task.worker_id = workerId;
                task.duration_ms = PROCESSING_TIME;
                task.updated_at = new Date().toISOString();
            }
        }, delay);
    });
}