import { filters } from "../constants/filters";
import type { Filter } from "../types/filter";

export function getFilterTitle(filter: Filter): string {
    return filters.find(
        item => item.id === filter
    )?.title ?? filter;
}