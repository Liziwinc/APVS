import { useState } from "react";
import type { FormEvent } from "react";
import FileUpload from "./FileUpload";
import FilterSelector from "./FilterSelector";
import { filters } from "../constants/filters";
import type { Filter } from "../types/filter";
import axios from "axios";

import { useUpload } from "../hooks/useUpload";
import { getErrorMessage } from "../utils/getErrorMessage";

import type { UploadFormProps } from "../types/upload";
import type { ApiErrorResponse } from "../types/error";
export default function UploadForm({
    onBatchAccepted,
    disabled = false
}: UploadFormProps) {
    const [files, setFiles] = useState<File[]>([]);
    const [filter, setFilter] = useState<Filter>("grayscale");
    const upload = useUpload();
    const isPartialUpload = axios.isAxiosError<ApiErrorResponse>(upload.error) &&
    upload.error.response?.status === 503 &&
    Boolean(upload.error.response.data?.batch_id);
    const isLocked = disabled || upload.isPending;
    const filterTitle = filters.find(item => item.id === filter)?.title ?? filter;

    function handleSubmit(e: FormEvent<HTMLFormElement>) {
        e.preventDefault();

        if (files.length === 0 || isLocked) return;

        const startedAt = Date.now();

        upload.mutate(
            {
                files,
                filter
            },
            {
                onSuccess: (data) => {
                    onBatchAccepted({
                        batchId: data.batch_id,
                        count: data.count,
                        startedAt
                    });

                    setFiles([]);
                },

                onError: (error) => {
                    if (axios.isAxiosError<ApiErrorResponse>(error)) {
                        const response = error.response;

                        if (
                            response?.status === 503 &&
                            response.data?.batch_id
                        ) {
                            onBatchAccepted({
                                batchId: response.data.batch_id,
                                count: files.length,
                                startedAt
                            });

                            setFiles([]);
                        }
                    }
                }
            }
        );
    }

    return (
        <form onSubmit={handleSubmit} className="panel-3d overflow-hidden">
            <div className="flex items-center gap-3 border-b border-line px-5 py-4 sm:px-6">
                <div className="lift-card grid size-9 shrink-0 place-items-center rounded-lg text-primary" aria-hidden="true">
                    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round"><path d="M3 6h18M3 12h18M3 18h18"/><circle cx="8" cy="6" r="2" fill="white"/><circle cx="16" cy="12" r="2" fill="white"/><circle cx="10" cy="18" r="2" fill="white"/></svg>
                </div>
                <div><p className="font-mono text-[10px] tracking-wider text-muted">CONTROL_PANEL</p><h2 className="text-lg font-semibold">Панель обработки</h2></div>
            </div>
            <div className="grid items-start gap-5 p-5 sm:p-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)]">
                <FileUpload
                    files={files}
                    onChange={setFiles}
                    disabled={isLocked}
                />
                <div className="min-w-0 border-t border-line pt-5 lg:border-l lg:border-t-0 lg:pl-5 lg:pt-0">
                    <FilterSelector
                        value={filter}
                        onChange={setFilter}
                        disabled={isLocked}
                    />
                </div>
            </div>
            {upload.isError && (
                <div
                    role="alert"
                    className={`
                        mx-6 mb-5 rounded-xl border p-4

                        ${isPartialUpload
                            ? "border-warning/20 bg-warning-soft text-warning"
                            : "border-danger/20 bg-danger-soft text-danger"
                        }
                    `}
                >
                    <p className="text-sm font-bold">
                        {isPartialUpload
                            ? "Частичная загрузка"
                            : "Ошибка загрузки"}
                    </p>

                    <p className="mt-1 text-sm">
                        {getErrorMessage(upload.error)}
                    </p>
                </div>
            )}
            <div className="flex flex-col gap-4 border-t border-line bg-surface-muted/75 px-5 pb-6 pt-4 sm:flex-row sm:items-center sm:justify-between sm:px-6">
                <div className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
                    <div><p className="text-xs text-muted">Файлов к обработке</p><p className="mt-1 font-semibold">{files.length}</p></div>
                    <div><p className="text-xs text-muted">Фильтр</p><p className="mt-1 font-semibold">{filterTitle}</p></div>
                </div>
                <button
                    type="submit"
                    disabled={files.length === 0 || isLocked}
                    className="button-3d flex items-center justify-center
                            gap-3 px-7 py-3 text-sm font-semibold"
                >
                    {isLocked && (
                        <span
                            aria-hidden="true"
                            className="size-4 animate-spin rounded-full
                                    border-2 border-white/40
                                    border-t-white"
                        />
                    )}

                    {upload.isPending
                        ? "Загрузка изображений..."
                        : disabled
                            ? "Обработка изображений..."
                            : "Запустить обработку"}
                </button>
            </div>
        </form>
    );
}