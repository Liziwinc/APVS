import { describe, it, expect } from "vitest";
import { AxiosError, AxiosHeaders } from "axios";

import { getErrorMessage } from "../utils/getErrorMessage";

function createHttpError(
    status: number,
    batchId?: string
) {
    return new AxiosError(
        "Request failed",
        "ERR_BAD_RESPONSE",
        undefined,
        undefined,
        {
            status,
            statusText: "Error",
            data: {
                error: "Server error",
                batch_id: batchId
            },
            headers: {},
            config: {
                headers: new AxiosHeaders()
            }
        }
    );
}

describe("getErrorMessage", () => {

    it("обрабатывает ошибку соединения", () => {
        const error = new AxiosError(
            "Network Error",
            "ERR_NETWORK"
        );

        expect(
            getErrorMessage(error)
        ).toContain("Не удалось подключиться");
    });

    it("обрабатывает timeout", () => {
        const error = new AxiosError(
            "Timeout",
            "ECONNABORTED"
        );

        expect(
            getErrorMessage(error)
        ).toContain("Превышено время");
    });

    it("обрабатывает HTTP 413", () => {
        expect(
            getErrorMessage(createHttpError(413))
        ).toContain("Превышен допустимый размер");
    });

    it("обрабатывает HTTP 503", () => {
        expect(
            getErrorMessage(createHttpError(503))
        ).toContain("временно недоступен");
    });

    it("обрабатывает частичную загрузку", () => {
        expect(
            getErrorMessage(
                createHttpError(503, "batch-123")
            )
        ).toContain("Часть задач");
    });

    it("обрабатывает обычный Error", () => {
        expect(
            getErrorMessage(new Error("Ошибка"))
        ).toBe("Ошибка");
    });

    it("обрабатывает неизвестную ошибку", () => {
        expect(
            getErrorMessage(null)
        ).toBe("Произошла неизвестная ошибка.");
    });

});