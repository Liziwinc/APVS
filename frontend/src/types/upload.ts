import type { Filter } from "./filter";

export type UploadRequest = {
    files: File[];
    filter: Filter;
}
export type UploadResponse = {
    batch_id: string;
    count: number;
}
export type BatchInfo = {
    batchId: string;
    count: number | null;
    startedAt: number;
};
export type UploadFormProps = {
    onBatchAccepted: (batch: BatchInfo) => void;
    disabled?: boolean;
};