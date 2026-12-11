import { apiClient } from "./client";
import type { ImageType } from "../types/image";

export function getImageUrl(
    type: ImageType,
    taskId: string
): string {
    const url = apiClient.getUri({
        url: `/images/${type}/${encodeURIComponent(taskId)}`
    });
    return url;
}