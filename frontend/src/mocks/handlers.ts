import { http, HttpResponse } from "msw/http";
import { mockTasks } from "./data";
import { simulateProcessing } from "./processing";
import { mockImages } from "./images";

import type { Task } from "../types/task";
import type { UploadResponse } from "../types/upload";

const API_URL = import.meta.env.VITE_API_URL;

const ALLOWED_TYPES = [
    "image/jpeg",
    "image/png"
];

const MAX_FILE_SIZE = 20 * 1024 * 1024;
const MAX_FILES = 200;
const MAX_BATCH_SIZE = 2 * 1024 * 1024 * 1024;

export const handlers = [

    http.get(`${API_URL}/tasks`, ({ request }) => {
        const url = new URL(request.url);
        const batchId = url.searchParams.get("batch_id");

        if (batchId === null) {
            return HttpResponse.json(mockTasks);
        }

        return HttpResponse.json(
            mockTasks.filter(
                (task) => task.batch_id === batchId
            )
        );
    }),

    http.post(`${API_URL}/upload`, async ({ request }) => {
        const formData = await request.formData();

        const files = formData
            .getAll("files")
            .filter((file) => file instanceof File);

        const filter = formData.get("filter");

        if (
            filter !== "grayscale" &&
            filter !== "blur" &&
            filter !== "invert"
        ) {
            return HttpResponse.json(
                { error: "Invalid filter" },
                { status: 400 }
            );
        }

        if (files.length === 0) {
            return HttpResponse.json(
                { error: "No files provided" },
                { status: 400 }
            );
        }

        const hasOversizedFile = files.some((file) => {
            return file.size > MAX_FILE_SIZE;
        });

        const hasInvalidType = files.some((file) => {
            return !ALLOWED_TYPES.includes(file.type);
        });

        if (hasInvalidType) {
            return HttpResponse.json(
                { error: "Unsupported file format" },
                { status: 400 }
            );
        }

        if (hasOversizedFile) {
            return HttpResponse.json(
                { error: "Uploaded files are too large" },
                { status: 413 }
            );
        }

        if (files.length > MAX_FILES) {
            return HttpResponse.json(
                { error: "Too many files" },
                { status: 413 }
            );
        }

        const totalSize = files.reduce((sum, file) => {
            return sum + file.size;
        }, 0);

        if (totalSize > MAX_BATCH_SIZE) {
            return HttpResponse.json(
                { error: "Batch size exceeded" },
                { status: 413 }
            );
        }

        const now = new Date().toISOString();
        const batchId = crypto.randomUUID();

        const newTasks: Task[] = files.map((file) => {
            const taskId = crypto.randomUUID();

            mockImages.set(taskId, {
                input: file,
                output: null
            });

            return {
                task_id: taskId,
                batch_id: batchId,
                filename: file.name,
                filter: filter,
                status: "pending",
                worker_id: null,
                duration_ms: null,
                error: null,
                created_at: now,
                updated_at: now
            };
        });

        mockTasks.push(...newTasks);

        simulateProcessing(newTasks);

        const response: UploadResponse = {
            batch_id: batchId,
            count: newTasks.length
        };

        return HttpResponse.json(response);
    }),

    http.get(
        `${API_URL}/images/:type/:taskId`,
        async ({ params }) => {
            const { type, taskId } = params;

            const image = mockImages.get(String(taskId));

            if (!image) {
                return HttpResponse.json(
                    { error: "Image not found" },
                    { status: 404 }
                );
            }

            if (type === "input") {
                return HttpResponse.arrayBuffer(
                    await image.input.arrayBuffer(),
                    {
                        headers: {
                            "Content-Type": image.input.type
                        }
                    }
                );
            }

            if (type === "output" && image.output) {
                return HttpResponse.arrayBuffer(
                    await image.output.arrayBuffer(),
                    {
                        headers: {
                            "Content-Type": image.output.type
                        }
                    }
                );
            }

            return HttpResponse.json(
                { error: "Image not found" },
                { status: 404 }
            );
        }
    )
];