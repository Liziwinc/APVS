import { describe, it, expect } from "vitest";

import { validateFiles } from "../utils/validateFiles";

const MiB = 1024 * 1024;

function createFile(
    name = "image.jpg",
    type = "image/jpeg",
    size = 1024
): File {
    return new File(
        [new Uint8Array(size)],
        name,
        { type }
    );
}

describe("validateFiles", () => {

    it("разрешает JPEG", () => {
        const file = createFile();

        expect(validateFiles([file])).toBeNull();
    });

    it("разрешает PNG", () => {
        const file = createFile(
            "image.png",
            "image/png"
        );

        expect(validateFiles([file])).toBeNull();
    });

    it("отклоняет текстовый файл", () => {
        const file = createFile(
            "document.txt",
            "text/plain"
        );

        expect(validateFiles([file])).not.toBeNull();
    });

    it("разрешает файл размером ровно 20 МиБ", () => {
        const file = createFile(
            "image.jpg",
            "image/jpeg",
            20 * MiB
        );

        expect(validateFiles([file])).toBeNull();
    });

    it("отклоняет файл больше 20 МиБ", () => {
        const file = createFile(
            "image.jpg",
            "image/jpeg",
            20 * MiB + 1
        );

        expect(validateFiles([file])).not.toBeNull();
    });

    it("разрешает 200 файлов", () => {
        const file = createFile();

        const files = Array.from(
            { length: 200 },
            () => file
        );

        expect(validateFiles(files)).toBeNull();
    });

    it("отклоняет 201 файл", () => {
        const file = createFile();

        const files = Array.from(
            { length: 201 },
            () => file
        );

        expect(validateFiles(files)).not.toBeNull();
    });

    it("отклоняет пакет больше 2 ГиБ", () => {
        const file = createFile(
            "image.jpg",
            "image/jpeg",
            20 * MiB
        );

        const files = Array.from(
            { length: 103 },
            () => file
        );

        expect(validateFiles(files)).not.toBeNull();
    });

});