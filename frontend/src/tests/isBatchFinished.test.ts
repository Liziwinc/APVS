import { describe, it, expect } from "vitest";

import { isBatchFinished } from "../utils/isBatchFinished";
import { createTask } from "./fixtures/createTask";

describe("isBatchFinished", () => {

    it("возвращает false при отсутствии данных", () => {
        expect(
            isBatchFinished(undefined, 5)
        ).toBe(false);
    });

    it("возвращает false для пустого массива", () => {
        expect(
            isBatchFinished([], 5)
        ).toBe(false);
    });

    it("возвращает false при наличии pending", () => {
        const tasks = [
            createTask({ status: "done" }),
            createTask({ status: "pending" })
        ];

        expect(
            isBatchFinished(tasks, 2)
        ).toBe(false);
    });

    it("возвращает true, когда все задачи выполнены", () => {
        const tasks = [
            createTask({ status: "done" }),
            createTask({ status: "done" })
        ];

        expect(
            isBatchFinished(tasks, 2)
        ).toBe(true);
    });

    it("считает failed завершённой задачей", () => {
        const tasks = [
            createTask({ status: "done" }),
            createTask({ status: "failed" })
        ];

        expect(
            isBatchFinished(tasks, 2)
        ).toBe(true);
    });

    it("не завершает пакет раньше времени", () => {
        const tasks = [
            createTask({ status: "done" })
        ];

        expect(
            isBatchFinished(tasks, 2)
        ).toBe(false);
    });

    it("проверяет известные задачи при неизвестном count", () => {
        const tasks = [
            createTask({ status: "done" }),
            createTask({ status: "failed" })
        ];

        expect(
            isBatchFinished(tasks, null)
        ).toBe(true);
    });

});