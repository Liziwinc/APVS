import { filters } from "../constants/filters";
import type { Filter } from "../types/filter";

type FilterSelectorProps = {
    value: Filter;
    onChange: (filter: Filter) => void;
    disabled?: boolean;
};

export default function FilterSelector({ value, onChange, disabled = false }: FilterSelectorProps) {
    return (
        <fieldset disabled={disabled} className="min-w-0 space-y-3">
            <legend className="text-lg font-semibold text-ink">
                <span className="mr-3 font-mono text-sm tracking-wider text-primary">02</span>Выбор фильтра
            </legend>
            <p className="text-sm text-muted">Выберите режим обработки изображений.</p>
            <div className="grid gap-3 sm:grid-cols-3">
                {filters.map(filter => (
                    <label key={filter.id} data-selected={value === filter.id} data-disabled={disabled}
                        className={`lift-card relative block rounded-2xl p-2.5 focus-within:ring-2 focus-within:ring-primary ${disabled ? "cursor-not-allowed opacity-50" : "cursor-pointer"}`}>
                        <input type="radio" name="filter" value={filter.id} checked={value === filter.id} onChange={() => onChange(filter.id)} className="sr-only" />
                        <div className="relative aspect-[4/3] overflow-hidden rounded-xl border border-white bg-surface-muted shadow-inner">
                            <img src={`${import.meta.env.BASE_URL}filter-preview.jpg`} alt="" className={`h-full w-full object-cover ${filter.previewClass}`} />
                            {value === filter.id && (
                                <span aria-hidden="true" className="absolute right-2 top-2 grid size-6 place-items-center rounded-full border border-white/60 bg-primary text-xs text-white shadow-md">✓</span>
                            )}
                        </div>
                        <h3 className="mt-3 text-sm font-semibold">{filter.title}</h3>
                        <p className="mt-1 text-xs leading-5 text-muted">{filter.description}</p>
                    </label>
                ))}
            </div>
        </fieldset>
    );
}
