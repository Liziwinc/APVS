import type { Filter } from "../types/filter";

type FilterOption = {
    id: Filter;
    title: string;
    description: string;
    previewClass: string;
};

export const filters: FilterOption[] = [
    { id: "grayscale", title: "Чёрно/белый", description: "Удаление цвета", previewClass: "grayscale" },
    { id: "blur", title: "Размытие", description: "Сглаживание деталей", previewClass: "blur-[2px] scale-105" },
    { id: "invert", title: "Негатив", description: "Инвертирование цвета", previewClass: "invert" }
];