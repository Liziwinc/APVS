import { useMutation } from "@tanstack/react-query";
import { uploadImages } from "../api/upload.api";

export function useUpload() {
    return useMutation({
        mutationKey: ["upload"],
        mutationFn: uploadImages
    });
}