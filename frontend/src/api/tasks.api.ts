import { apiClient } from "./client";
import type { Task } from "../types/task";

export async function getTasks(
    batchId?: string,
    limit: number = 1000,
    offset: number = 0
): Promise<Task[]> {
    const response = await apiClient.get<Task[]>("/tasks", {
        params: {
            batch_id: batchId,
            limit,
            offset
        }
    });

    return response.data;
}