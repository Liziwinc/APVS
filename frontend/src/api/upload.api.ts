import { apiClient } from "./client";
import type {
    UploadRequest,
    UploadResponse
} from "../types/upload";

export async function uploadImages(
    data: UploadRequest
): Promise<UploadResponse> {
    const formData = new FormData();
    formData.append("filter", data.filter);
    data.files.forEach((file) => {
        formData.append("files", file);
    })
    const response = await apiClient.post<UploadResponse>("/upload", formData, {
        timeout: 120000,
    })
    return response.data
}