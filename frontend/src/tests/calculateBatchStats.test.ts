import { describe, it, expect } from "vitest";

import { calculateBatchStats } from "../utils/calculateBatchStats";
import { createTask } from "./fixtures/createTask";

describe("calculateBatchStats", () => {

    it("возвращает нулевую статистику для пустого массива", () => {
        const result = calculateBatchStats([], null);

        expect(result).toEqual({
            total: 0,
            done: 0,
            failed: 0,
            pending: 0,
            finished: 0,
            progress: 0,
            averageDuration: null
        });
    });

    it("правильно подсчитывает статусы", () => {
        const tasks = [
            createTask({ status: "done" }),
            createTask({ status: "done" }),
            createTask({ status: "pending" }),
            createTask({ status: "failed" })
        ];

        const result = calculateBatchStats(tasks, 4);

        expect(result.total).toBe(4);
        expect(result.done).toBe(2);
        expect(result.pending).toBe(1);
        expect(result.failed).toBe(1);
        expect(result.finished).toBe(3);
        expect(result.progress).toBe(75);
    });

    it("учитывает ещё не полученные задачи", () => {
        const tasks = [
            createTask({ status: "done" })
        ];

        const result = calculateBatchStats(tasks, 10);

        expect(result.total).toBe(10);
        expect(result.pending).toBe(9);
        expect(result.progress).toBe(10);
    });

    it("рассчитывает среднее время обработки", () => {
        const tasks = [
            createTask({
                status: "done",
                duration_ms: 20
            }),
            createTask({
                status: "done",
                duration_ms: 40
            }),
            createTask({
                status: "done",
                duration_ms: 60
            })
        ];

        const result = calculateBatchStats(tasks, 3);

        expect(result.averageDuration).toBe(40);
    });

    it("не учитывает время неуспешных задач", () => {
        const tasks = [
            createTask({
                status: "done",
                duration_ms: 20
            }),
            createTask({
                status: "failed",
                duration_ms: 100
            })
        ];

        const result = calculateBatchStats(tasks, 2);

        expect(result.averageDuration).toBe(20);
        expect(result.progress).toBe(100);
    });

    it("учитывает нулевое время обработки", () => {
        const tasks = [
            createTask({
                status: "done",
                duration_ms: 0
            }),
            createTask({
                status: "done",
                duration_ms: 20
            })
        ];

        const result = calculateBatchStats(tasks, 2);

        expect(result.averageDuration).toBe(10);
    });

    it("возвращает null при отсутствии измерений", () => {
        const tasks = [
            createTask({ status: "pending" })
        ];

        const result = calculateBatchStats(tasks, 1);

        expect(result.averageDuration).toBeNull();
    });

});