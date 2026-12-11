import type { Filter } from "../types/filter";

const canvasFilters: Record<Filter, string> = {
    grayscale: "grayscale(100%)",
    blur: "blur(2px)",
    invert: "invert(100%)"
};

export async function applyFilter(
    file: File,
    filter: Filter
): Promise<Blob> {
    const bitmap = await createImageBitmap(file);

    try {
        const canvas = document.createElement("canvas");

        canvas.width = bitmap.width;
        canvas.height = bitmap.height;

        const ctx = canvas.getContext("2d");

        if (!ctx) {
            throw new Error("Canvas context is unavailable");
        }

        ctx.filter = canvasFilters[filter];
        ctx.drawImage(bitmap, 0, 0);

        return await new Promise<Blob>((resolve, reject) => {
            canvas.toBlob((blob) => {
                if (blob) {
                    resolve(blob);
                } else {
                    reject(new Error("Image processing failed"));
                }
            }, "image/jpeg", 0.9);
        });
    } finally {
        bitmap.close();
    }
}