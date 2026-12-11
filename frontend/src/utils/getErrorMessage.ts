import axios from "axios";

import type { ApiErrorResponse } from "../types/error";

export function getErrorMessage(error: unknown): string {
    if (axios.isAxiosError<ApiErrorResponse>(error)) {

        if (
            error.code === "ECONNABORTED" ||
            error.code === "ETIMEDOUT"
        ) {
            return "Превышено время ожидания ответа сервера.";
        }

        if (!error.response) {
            return "Не удалось подключиться к серверу. Проверьте соединение и доступность сервиса.";
        }

        const status = error.response.status;

        const serverMessage = error.response.data?.error;

        switch (status) {
            case 400:
                return "Некорректные данные запроса. Проверьте выбранные файлы и параметры обработки.";

            case 404:
                return "Запрашиваемый ресурс не найден.";

            case 413:
                return "Превышен допустимый размер файла или пакета.";

            case 500:
                return "Внутренняя ошибка сервера.";

            case 503:
                if (error.response.data?.batch_id) {
                    return "Часть задач могла быть принята сервером. Отслеживание доступных задач продолжается.";
                }

                return "Сервис обработки временно недоступен. Попробуйте позже.";

            default:
                return serverMessage ||
                    `Ошибка сервера (${status}).`;
        }
    }

    if (error instanceof Error) {
        return error.message;
    }

    return "Произошла неизвестная ошибка.";
}