import { useQuery } from "@tanstack/react-query";

import { getTasks } from "../api/tasks.api";
import { isBatchFinished } from "../utils/isBatchFinished";

import type { BatchInfo } from "../types/upload";

export function useTasks(batch: BatchInfo | null) {
    return useQuery({
        queryKey: ["tasks", batch?.batchId],

        queryFn: () => {
            if (!batch) {
                throw new Error("Пакет не выбран");
            }

            return getTasks(batch.batchId);
        },

        enabled: batch !== null,

        refetchInterval: (query) => {
            if (!batch) return false;

            const tasks = query.state.data;

            if (isBatchFinished(tasks, batch.count)) {
                return false;
            }

            return 1000;
        },
        refetchOnReconnect: (query) =>
            !isBatchFinished(
                query.state.data,
                batch?.count ?? null
            ),
        refetchIntervalInBackground: true
    });
}